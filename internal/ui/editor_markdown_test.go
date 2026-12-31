package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

func TestMarkdownEditorHighlightsSpecializedFences(t *testing.T) {
	const source = "```assembly\nmovq %rax, %rbx # copy\n```\n\n~~~language-bash\ngcc -O1 -S add.c\nprintf '%s\ncontinued'\n~~~\n\nplain text\n"
	st := &editor.State{Buffer: editor.NewBuffer(source)}
	ctrl := newMarkdownURLController(st, nil)
	makeHighlighter, _ := ctrl.language().Tokenizer.(editor.HighlighterFunc)
	snap := st.Buffer.Snapshot()
	h := makeHighlighter(snap, func() {})
	assertToken := func(line int, word string, want editor.TokenKind) {
		t.Helper()
		text := snap.Line(line)
		at := strings.Index(text, word)
		tokens, ready := h.Tokens(line, text, nil)
		if at < 0 || !ready || markdownTokenKindAt(tokens, at) != want {
			t.Errorf("line %d, %q: want %v, got %v (ready=%t)", line+1, word, want, tokens, ready)
		}
	}
	if !h.Highlight(snap.LineCount()-1, time.Second) {
		t.Fatal("initial highlighting did not finish")
	}
	assertToken(1, "movq", editor.TokenKeyword)
	assertToken(1, "%rax", editor.TokenType)
	assertToken(1, "# copy", editor.TokenComment)
	assertToken(5, "gcc", editor.TokenFunction)
	assertToken(5, "-O1", editor.TokenProperty)
	assertToken(7, "continued", editor.TokenString)
	assertToken(10, "plain", editor.TokenText)

	for _, tc := range []struct {
		language string
		want     editor.TokenKind
	}{{"text", editor.TokenCode}, {"asm", editor.TokenType}} {
		old := snap
		end := old.LineEnd(0)
		fence := "```" + tc.language
		st.Buffer.Edit(editor.Edit{Start: 0, End: end, Text: fence})
		snap = st.Buffer.Snapshot()
		h.Edit(old, snap, []editor.Change{{OldEnd: end, NewEnd: len(fence)}})
		if !h.Highlight(snap.LineCount()-1, time.Second) {
			t.Fatal("highlighting after changing the fence did not finish")
		}
		assertToken(1, "%rax", tc.want)
		assertToken(5, "gcc", editor.TokenFunction)
	}
}

func TestMarkdownBoldLinkTokens(t *testing.T) {
	base := editor.LanguageNamed("markdown").Tokenizer
	cases := []struct {
		name string
		line string
		bold []string
	}{
		{"bold in link", "[**加粗链接**](https://example.com)", []string{"加粗链接"}},
		{"underscore bold in link", "[__加粗链接__](https://example.com)", []string{"加粗链接"}},
		{"link in bold", "**[加粗链接](https://example.com)**", []string{"加粗链接"}},
		{"plain link", "[普通链接](https://example.com)", nil},
		{"underscore in word", "[a_b_c](https://example.com)", nil},
		{"bold outside link", "**粗体** [普通链接](https://example.com)", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toks, _ := base.Tokenize(tc.line, 0, nil)
			toks, _ = markdownInlineTokens(toks, tc.line, nil, nil)
			pos := 0
			for _, tok := range toks {
				if tok.End <= pos {
					t.Fatalf("token ends at %d, at or before %d", tok.End, pos)
				}
				pos = tok.End
			}
			if pos != len(tc.line) {
				t.Fatalf("tokens cover %d bytes, want %d", pos, len(tc.line))
			}
			for _, want := range tc.bold {
				at := strings.Index(tc.line, want)
				for i := at; i < at+len(want); i++ {
					if got := markdownTokenKindAt(toks, i); got != editor.TokenBoldLink {
						t.Fatalf("%q byte %d has kind %v, want the bold blue link kind", want, i-at, got)
					}
				}
			}
		})
	}
}

func markdownTokenKindAt(toks []editor.Token, at int) editor.TokenKind {
	for _, tok := range toks {
		if at < tok.End {
			return tok.Kind
		}
	}
	return editor.TokenText
}

func TestMarkdownInlineTokensStackStyles(t *testing.T) {
	base := editor.LanguageNamed("markdown").Tokenizer
	cases := []struct {
		name, line, text string
		want             editor.TokenKind
	}{
		{"bold italic", "***alpha***", "alpha", editor.MarkdownToken(true, true, false, false, false)},
		{"bold code", "**`alpha`**", "`alpha`", editor.MarkdownToken(true, false, true, false, false)},
		{"double backtick code", "``alpha``", "alpha", editor.TokenCode},
		{"double backtick bold code", "**``alpha``**", "``alpha``", editor.MarkdownToken(true, false, true, false, false)},
		{"link code", "[`alpha`](https://example.com)", "`alpha`", editor.MarkdownToken(false, false, true, true, false)},
		{"bold strike", "~~**alpha**~~", "alpha", editor.MarkdownToken(true, false, false, false, true)},
		{"bold italic strike cjk", "前***~~示例~~***后", "示例", editor.MarkdownToken(true, true, false, false, true)},
		{"unclosed bold before letter", "**~~alpha~~**b", "alpha", editor.MarkdownToken(false, false, false, false, true)},
		{"escaped asterisk prose", `前 \*转义\* 后`, "*", editor.TokenText},
		{"escaped asterisk in bold", `**\*粗体\***`, "*", editor.TokenStrong},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			toks, _ := base.Tokenize(tc.line, 0, nil)
			combined, _ := markdownInlineTokens(toks, tc.line, nil, nil)
			at := strings.Index(tc.line, tc.text)
			if got := markdownTokenKindAt(combined, at); got != tc.want {
				t.Fatalf("token kind at %q = %v, want %v", tc.text, got, tc.want)
			}
			if pos := combined[len(combined)-1].End; pos != len(tc.line) {
				t.Fatalf("tokens cover %d bytes, want %d", pos, len(tc.line))
			}
		})
	}
}

func TestMarkdownEmptyLinkTokensStayPlainText(t *testing.T) {
	base := editor.LanguageNamed("markdown").Tokenizer
	for _, line := range []string{"[]()", "[](", "前[]()后", "![]()", "[链接]()", "[ ](  )", "[]", "![]"} {
		toks, _ := base.Tokenize(line, 0, nil)
		combined, _ := markdownInlineTokens(toks, line, nil, nil)
		for i := range len(line) {
			if got := markdownTokenKindAt(combined, i); got != editor.TokenText {
				t.Fatalf("%q byte %d has kind %v, want plain text", line, i, got)
			}
		}
	}
	for _, line := range []string{"[文档](https://example.com)", "[文档][ref]"} {
		toks, _ := base.Tokenize(line, 0, nil)
		combined, _ := markdownInlineTokens(toks, line, nil, nil)
		at := strings.Index(line, "文档")
		if got := markdownTokenKindAt(combined, at); got != editor.TokenLink {
			t.Fatalf("%q link label has kind %v, want link", line, got)
		}
	}
}

func TestMarkdownCombinedTokenThemeKeepsBoldItalic(t *testing.T) {
	th := editorTheme(&ui.Theme{})
	kind := editor.MarkdownToken(true, true, false, false, false)
	if !th.Tokens[kind].Bold || !th.Tokens[kind].Italic {
		t.Fatalf("combined token style = %+v, want bold and italic", th.Tokens[kind])
	}
}

func markdownInlineTokens(toks []editor.Token, text string, styles []markdownInlineStyle, out []editor.Token) ([]editor.Token, []markdownInlineStyle) {
	out, styles, _ = markdownInlineTokensScratch(toks, text, styles, nil, out)
	return out, styles
}

func TestMarkdownLinkRange(t *testing.T) {
	const src = "plain [链接](https://example.com) and [引用][ref] ![图](missing.png)\n\n[ref]: https://example.org\n"
	ctrl := &markdownURLController{ed: &editor.State{Buffer: editor.NewBuffer(src)}}
	check := func(text string, want bool) {
		t.Helper()
		at := strings.Index(src, text)
		start, end, ok := ctrl.linkRange(at + 1)
		if ok != want {
			t.Fatalf("linkRange(%q) ok = %v, want %v", text, ok, want)
		}
		if want {
			if got := src[start:end]; got != text {
				t.Fatalf("linkRange(%q) = %q, want the link label", text, got)
			}
		}
	}
	check("链接", true)
	check("引用", true)
	check("plain", false)
	check("missing.png", false)
	check("图", false)

	at := strings.Index(src, "https://example.com")
	if _, _, ok := ctrl.linkRange(at + 2); ok {
		t.Fatal("link destination should stay with the URL hover controller")
	}
}

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"
)

func TestMarkdownHighlighterDoesNotScanToUnreadyLine(t *testing.T) {
	const url = "[ref](https://example.com)"
	buf := editor.NewBuffer("```\n" + strings.Repeat("text\n", 4000) + url)
	tokenizer := editor.LanguageNamed("markdown").Tokenizer
	calls := 0
	h := markdownEditorHighlighter{
		ctrl: &markdownURLController{},
		base: editor.TokenizerFunc(func(line string, state uint64, dst []editor.Token) ([]editor.Token, uint64) {
			calls++
			return tokenizer.Tokenize(line, state, dst)
		}),
		text:   buf.Snapshot(),
		states: []uint64{0},
		ready:  1,
	}
	last := buf.LineCount() - 1
	if tokens, ready := h.Tokens(last, url, nil); ready || calls != 0 || len(tokens) != 0 {
		t.Fatalf("unconfirmed line returned %v (ready=%v), lexer ran %d times", tokens, ready, calls)
	}
	if !h.Highlight(last, time.Second) {
		t.Fatal("highlighter did not finish")
	}
	if tokens, ready := h.Tokens(last, url, nil); !ready || len(tokens) != 1 || tokens[0].Kind != editor.TokenCode {
		t.Fatalf("expected this URL to stay inside the fence, got %v (ready=%v)", tokens, ready)
	}
}

func TestMarkdownHighlighterReusesUnchangedSuffixAfterEdit(t *testing.T) {
	const url = "[ref](https://example.com)"
	buf := editor.NewBuffer("before\n" + strings.Repeat("text\n", 4000) + url)
	tokenizer := editor.LanguageNamed("markdown").Tokenizer
	calls := 0
	h := markdownEditorHighlighter{
		ctrl: &markdownURLController{},
		base: editor.TokenizerFunc(func(line string, state uint64, dst []editor.Token) ([]editor.Token, uint64) {
			calls++
			return tokenizer.Tokenize(line, state, dst)
		}),
		text:   buf.Snapshot(),
		states: []uint64{0},
		ready:  1,
	}
	last := buf.LineCount() - 1
	if !h.Highlight(last, time.Second) {
		t.Fatal("initial highlight did not finish")
	}
	if calls != 0 {
		t.Errorf("plain lines need no lexer calls to determine the next line's state, got %d", calls)
	}
	for _, replacement := range []string{"after!", "```", "before"} {
		old := buf.Snapshot()
		end := old.LineEnd(0)
		buf.Edit(editor.Edit{Start: 0, End: end, Text: replacement})
		h.Edit(old, buf.Snapshot(), []editor.Change{{OldEnd: end, NewEnd: len(replacement)}})
		calls = 0
		if !h.Highlight(last, time.Second) {
			t.Fatal("highlight after edit did not finish")
		}
		if replacement == "after!" && calls > 2 {
			t.Errorf("unchanged lexer state should reuse the suffix, got %d lexer calls", calls)
		}
		tokens, ready := h.Tokens(last, url, nil)
		highlighted := false
		for _, tok := range tokens {
			highlighted = highlighted || tok.Kind == editor.TokenVariable
		}
		if want := replacement != "```"; !ready || highlighted != want {
			t.Errorf("after replacing first line with %q, URL highlighted=%v (ready=%v), want %v", replacement, highlighted, ready, want)
		}
	}
}

func TestMarkdownHighlighterRealignsPartialCacheAfterMultilineEdit(t *testing.T) {
	buf := editor.NewBuffer("before\n" + strings.Repeat("text\n", 250) + "```\ninside\n```\n" + strings.Repeat("after\n", 250))
	tokenizer := editor.LanguageNamed("markdown").Tokenizer
	h := markdownEditorHighlighter{
		ctrl:   &markdownURLController{},
		base:   tokenizer,
		text:   buf.Snapshot(),
		states: []uint64{0},
		ready:  1,
	}
	if !h.Highlight(buf.LineCount()-1, time.Second) {
		t.Fatal("initial highlight did not finish")
	}
	old := buf.Snapshot()
	buf.Edit(editor.Edit{Start: 0, End: 0, Text: "```\n"})
	h.Edit(old, buf.Snapshot(), []editor.Change{{NewEnd: 4}})
	if h.Highlight(buf.LineCount()-1, 0) {
		t.Fatal("highlight ignored the frame budget after adding the fence")
	}

	old = buf.Snapshot()
	start, end := old.LineStart(100), old.LineStart(102)
	buf.Edit(editor.Edit{Start: 0, End: 4}, editor.Edit{Start: start, End: end, Text: "replacement\n"})
	h.Edit(old, buf.Snapshot(), []editor.Change{
		{OldEnd: 4},
		{OldStart: start, OldEnd: end, NewStart: start - 4, NewEnd: start - 4 + len("replacement\n")},
	})
	next := buf.Snapshot()
	if !h.Highlight(next.LineCount()-1, time.Second) {
		t.Fatal("highlight did not finish after the second edit")
	}
	var want uint64
	for line := range next.LineCount() {
		if got, ready := h.stateOf(line); !ready || got != want {
			t.Fatalf("line %d: state %d (ready=%v), want %d", line, got, ready, want)
		}
		_, want = tokenizer.Tokenize(next.Line(line), want, nil)
	}
}

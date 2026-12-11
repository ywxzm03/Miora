package markdown

import (
	"strings"
	"testing"
)

func TestNormalizePreviewMarkdownBoldInlineCode(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "standard flanking bold code untouched",
			in:   "Normal **`test`** and 中文**`test`**中文.",
			want: "Normal **`test`** and 中文**`test`**中文.",
		},
		{
			name: "adjacent ASCII both sides",
			in:   "foo**`test`**bar",
			want: "foo<strong>`test`</strong>bar",
		},
		{
			name: "adjacent ASCII prefix with CJK suffix",
			in:   "GCC**`gcc -E`**命令",
			want: "GCC<strong>`gcc -E`</strong>命令",
		},
		{
			name: "adjacent ASCII suffix",
			in:   "**`test`**s and **`int`**32",
			want: "<strong>`test`</strong>s and <strong>`int`</strong>32",
		},
		{
			name: "multiple adjacent bold code spans do not mis-pair",
			in:   "foo**`a`**bar**`b`**baz",
			want: "foo<strong>`a`</strong>bar<strong>`b`</strong>baz",
		},
		{
			name: "punctuation inside bold code followed by ASCII",
			in:   "中文**`test`:**foo",
			want: "中文<strong>`test`:</strong>foo",
		},
		{
			name: "double backtick code span",
			in:   "x86**``a`b``**y",
			want: "x86<strong>``a`b``</strong>y",
		},
		{
			name: "inside table cell",
			in:   "| Col |\n|---|\n| foo**`test`**bar |\n",
			want: "| Col |\n|---|\n| foo<strong>`test`</strong>bar |\n",
		},
		{
			name: "inside fenced code block untouched",
			in:   "```md\nfoo**`test`**bar\n```\n",
			want: "```md\nfoo**`test`**bar\n```\n",
		},
		{
			name: "inside inline code span untouched",
			in:   "``foo**`test`**bar`` and `**test**`",
			want: "``foo**`test`**bar`` and `**test**`",
		},
		{
			name: "escaped asterisks untouched",
			in:   `foo\*\*` + "`test`" + `\*\*bar`,
			want: `foo\*\*` + "`test`" + `\*\*bar`,
		},
		{
			name: "preceding normal bold does not hijack bold code span",
			in:   "hello **world** foo**`test`**bar and **ok** **`x`**s",
			want: "hello **world** foo<strong>`test`</strong>bar and **ok** <strong>`x`</strong>s",
		},
		{
			name: "spaces inside bold markers untouched",
			in:   "foo** `test` **bar",
			want: "foo** `test` **bar",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizePreviewMarkdown(tc.in)
			if got != tc.want {
				t.Fatalf("NormalizePreviewMarkdown(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
			if strings.Count(got, "\n") != strings.Count(tc.in, "\n") {
				t.Fatalf("line count changed: got %d, want %d", strings.Count(got, "\n"), strings.Count(tc.in, "\n"))
			}
		})
	}
}

func FuzzNormalizePreviewMarkdown(f *testing.F) {
	for _, src := range []string{
		"> <details>\r\n> <summary>折叠</summary>\r\n>\r\n> 正文\r\n> </details>\r\n",
		"- <details>\n  <summary>summary</summary>\n\n  <details>\n\n  nested\n\n  </details>\n  </details>",
		"| <!-- 注释 --> | §<!-- literal -->§ |\n| --- | --- |\n| x | y |",
		"---\ntitle: <!-- metadata -->\n---\n\n<!-- first\nsecond -->\n\nfoo**§test§**bar",
		"~~~html\n<details>\n\n</details>\n~~~\n\n$\\text{<!-- literal -->}$",
	} {
		f.Add(strings.ReplaceAll(src, "§", "`"))
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 8192 {
			t.Skip()
		}
		out := NormalizePreviewMarkdown(src)
		if strings.Count(out, "\n") != strings.Count(src, "\n") {
			t.Fatalf("changed source line count: %q → %q", src, out)
		}
	})
}

func TestLinkInheritedFootnotesRewritesOnlyResolvedReferences(t *testing.T) {
	src := "正文[^标签]，代码 `[^标签]`，转义 \\[^标签]，未定义[^missing]，本地[^local]。\n\n[^local]: 本地脚注。"
	want := "正文<a href=\"#mdx-fn:%E6%A0%87%E7%AD%BE\">&#91;4&#93;</a>，代码 `[^标签]`，转义 \\[^标签]，未定义[^missing]，本地[^local]。\n\n[^local]: 本地脚注。"
	numbers := map[string]int{"标签": 4, "local": 7}
	if got := LinkInheritedFootnotes(src, func(label string) int { return numbers[label] }); got != want {
		t.Fatalf("inherited reference rewrite = %q, want %q", got, want)
	}
}

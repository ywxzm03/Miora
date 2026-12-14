package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	markdown "mdx/internal/markdownview"
)

func TestCodeBlockLanguagePickerWithoutSourceCallback(t *testing.T) {
	th := markdownTheme()
	tt := ui.NewTester(func() {
		markdown.View("```\n", &markdown.Options{
			Theme: th,
			CodeBlock: func(b *markdown.CodeBlockView) {
				codeBlockView(b, th, nil)
			},
		})
	}, 600, 400)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("切换代码块语言"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("选择语言 go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("go"); !ok {
		t.Fatal("language did not switch locally")
	}
}

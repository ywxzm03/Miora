package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestViewWritesNoSignalsFromBindings(t *testing.T) {
	highlight := ui.NewSignal(false)
	options := &Options{
		Extensions: parser.Default | parser.ExtFrontmatter,
		CodeLink: func(string) (string, bool) {
			if highlight.Get() {
				return "https://example.com", true
			}
			return "", false
		},
		Block: func(*parser.Document, int) bool { return false },
	}
	tt := ui.NewTester(func() {
		View("---\ntitle: lifecycle\n---\n\nUse `code`.\n", options)
	}, 500, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	highlight.Set(true)
	tt.Frame()

	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("view wrote signals from bindings: %q", got)
	}
}

func TestViewReadsFrontmatterDirectionInBinding(t *testing.T) {
	options := &Options{Extensions: parser.Default}
	options.EnableFrontmatter()
	tt := ui.NewTester(func() {
		View("---\ntitle: lifecycle\n---\n", options)
	}, 500, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("view read window values outside bindings: %q", got)
	}
}

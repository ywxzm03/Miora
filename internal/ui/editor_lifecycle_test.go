package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/mdxeditor"

	"mdx/internal/app"
)

func TestPreviewReleasesEditorLanguageBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("# Document\n\nhttps://example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 900, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tab := a.ActiveTab()
	language := editor.LanguageFor(path)
	if tab.Editor.Buffer.Language() == language {
		t.Fatal("editor should install its Markdown URL highlighter when mounted")
	}
	a.ToggleViewMode()
	tt.Frame()
	if tab.Editor.OnInput != nil || tab.Editor.Buffer.Language() != language {
		t.Fatal("entering preview should release the unmounted editor's input and language callbacks")
	}
	a.ToggleViewMode()
	tt.Frame()
	if tab.Editor.OnInput == nil || tab.Editor.Buffer.Language() == language {
		t.Fatal("returning to the editor should restore its URL highlighter")
	}
}

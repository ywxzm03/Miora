package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

func TestCmdYRedoesEditorChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "redo.md")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	tab := a.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: len("original"), Text: "redo"})
	a.SyncTabText(tab)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := tab.Editor.Buffer.Snapshot().String(); got != "original" {
		t.Fatalf("after Cmd+Z text = %q, want original", got)
	}

	tt.Key(ui.Cmd, ui.KeyY)
	tt.Frame()
	if got := tab.Editor.Buffer.Snapshot().String(); got != "redo" {
		t.Fatalf("after Cmd+Y text = %q, want redo", got)
	}
}

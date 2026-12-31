package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/settings"
)

func TestUnsavedDialogCloseDirtyTab(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("# Title\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tab := a.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 7, End: 7, Text: " edited"})
	a.SyncTabText(tab)
	tt.Frame()

	// Cmd+W opens minimalist unsaved dialog; Escape cancels and keeps tab open.
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if !tt.HasText("未保存文件") || !tt.HasText("note.md") {
		t.Fatalf("expected unsaved tab dialog, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.UnsavedPrompt.Peek() != nil || len(a.Tabs.Peek()) != 1 {
		t.Fatalf("Escape should cancel prompt and keep tab open")
	}

	// Clicking "保存" writes changes to disk and closes the tab.
	a.RequestCloseTab(tab.ID)
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click save failed: %v", err)
	}
	waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == 0 && a.UnsavedPrompt.Peek() == nil })
	got, _ := os.ReadFile(path)
	if string(got) != "# Title edited\n" {
		t.Fatalf("saved content = %q, want %q", string(got), "# Title edited\n")
	}

	// Reopen, edit, and click "不保存" to discard and close.
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tab2 := a.ActiveTab()
	tab2.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "discard "})
	a.SyncTabText(tab2)
	tt.Frame()

	a.RequestCloseTab(tab2.ID)
	tt.Frame()
	if err := tt.Click("不保存"); err != nil {
		t.Fatalf("click discard failed: %v", err)
	}
	waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == 0 && a.UnsavedPrompt.Peek() == nil })
	got2, _ := os.ReadFile(path)
	if string(got2) != "# Title edited\n" {
		t.Fatalf("discard must not modify disk, got %q", string(got2))
	}
	assertNoReactiveIssues(t, tt)
}

func TestUnsavedDialogCloseAppMultipleDirtyFiles(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "alpha.md")
	p2 := filepath.Join(dir, "beta.md")
	if err := os.WriteFile(p1, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	a.OpenPaths([]string{p1, p2}, false)
	waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == 2 })
	for _, tab := range a.Tabs.Peek() {
		tab.Editor.Buffer.Edit(editor.Edit{Start: 1, End: 1, Text: "!"})
		a.SyncTabText(tab)
	}
	tt.Frame()

	// Cancel keeps app open and resets closing state so a subsequent close prompts again.
	closed := false
	a.ConfirmCloseWindow(func() { closed = true })
	tt.Frame()
	if !tt.HasText("未保存的文件") || !tt.HasText("alpha.md") || !tt.HasText("beta.md") {
		t.Fatalf("expected multi-file unsaved dialog, texts=%q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel failed: %v", err)
	}
	tt.Frame()
	if closed || a.UnsavedPrompt.Peek() != nil {
		t.Fatalf("cancel must keep app open and dismiss prompt")
	}

	// Save All writes every dirty file and triggers allowClose.
	a.ConfirmCloseWindow(func() { closed = true })
	tt.Frame()
	if err := tt.Click("全部保存"); err != nil {
		t.Fatalf("click save all failed: %v", err)
	}
	waitApp(t, tt, func() bool { return closed && a.UnsavedPrompt.Peek() == nil })
	got1, _ := os.ReadFile(p1)
	got2, _ := os.ReadFile(p2)
	if string(got1) != "a!\n" || string(got2) != "b!\n" {
		t.Fatalf("save all wrote %q and %q, want %q and %q", string(got1), string(got2), "a!\n", "b!\n")
	}
	assertNoReactiveIssues(t, tt)
}

func TestUnsavedDialogCloseAppDiscard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "draft.md")
	if err := os.WriteFile(path, []byte("origin\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tab := a.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "unsaved "})
	a.SyncTabText(tab)
	tt.Frame()

	closed := false
	a.ConfirmCloseWindow(func() { closed = true })
	tt.Frame()
	if err := tt.Click("不保存"); err != nil {
		t.Fatalf("click discard failed: %v", err)
	}
	tt.Frame()
	if !closed || a.UnsavedPrompt.Peek() != nil {
		t.Fatalf("discard must allow close and dismiss prompt")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "origin\n" {
		t.Fatalf("discard must not modify disk, got %q", string(got))
	}
	assertNoReactiveIssues(t, tt)
}

func TestAutoSaveCloseDirtyTabWithoutPrompt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auto.md")
	if err := os.WriteFile(path, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{
		OutlineDebounce:  5 * time.Millisecond,
		AutoSaveDebounce: time.Hour,
	})
	t.Cleanup(a.Shutdown)
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.AutoSave = true })
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tab := a.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 6, End: 6, Text: " auto"})
	a.SyncTabText(tab)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyW)
	waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == 0 })
	if a.UnsavedPrompt.Peek() != nil {
		t.Fatal("auto-save should close dirty tab without unsaved prompt")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "# Note auto\n" {
		t.Fatalf("saved content = %q, want %q", string(got), "# Note auto\n")
	}
	assertNoReactiveIssues(t, tt)
}

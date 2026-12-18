package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/settings"
)

type fakeExportDialogs struct {
	savePath string
}

func (f *fakeExportDialogs) OpenFiles(context.Context) ([]string, error) { return nil, nil }
func (f *fakeExportDialogs) OpenFolder(context.Context) (string, error)  { return "", nil }
func (f *fakeExportDialogs) ConfirmUnsaved(context.Context, []string) (ConfirmChoice, error) {
	return ChoiceCancel, nil
}
func (f *fakeExportDialogs) ConfirmOverwrite(context.Context, string) (ConfirmChoice, error) {
	return ChoiceCancel, nil
}
func (f *fakeExportDialogs) SaveFile(_ context.Context, _ SaveDialogOptions) (string, error) {
	return f.savePath, nil
}

type fakeExporter struct {
	last   export.Request
	called chan export.Request
}

func (f *fakeExporter) Export(_ context.Context, req export.Request) error {
	f.last = req
	if f.called != nil {
		f.called <- req
	}
	return nil
}

func TestAppShortcutEditingAndExport(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "guide.md")
	if err := os.WriteFile(doc, []byte("# Title\n\nBody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	posted := make(chan func(), 32)
	drain := func(cond func() bool) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for !cond() {
			select {
			case fn := <-posted:
				fn()
			case <-deadline:
				t.Fatal("timed out waiting for posted update")
			}
		}
	}

	exp := &fakeExporter{
		called: make(chan export.Request, 1),
	}
	outPath := filepath.Join(dir, "guide.pdf")
	a := New(Config{
		Dialogs:         &fakeExportDialogs{savePath: outPath},
		Settings:        settings.NewFileStore(filepath.Join(dir, "settings.json")),
		Exporter:        exp,
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(a.Shutdown)

	if err := a.SetShortcut(settings.ActionBold, "CmdOrCtrl+I"); err == nil {
		t.Fatal("expected conflict error when binding bold to italic's shortcut")
	}
	if err := a.SetShortcut(settings.ActionBold, "CmdOrCtrl+Shift+B"); err != nil {
		t.Fatalf("SetShortcut failed: %v", err)
	}
	if got := a.Settings.Peek().Shortcut(settings.ActionBold); got != "CmdOrCtrl+Shift+B" {
		t.Fatalf("bold shortcut = %q", got)
	}

	a.OpenFile(doc)
	drain(func() bool { return a.ActiveTab() != nil })

	a.ExportActiveTab(export.FormatPDF)
	select {
	case req := <-exp.called:
		if req.Format != export.FormatPDF || req.OutputPath != outPath || req.PageSize != "A4" {
			t.Fatalf("unexpected export request: %+v", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for export")
	}
	drain(func() bool { return !a.Exporting.Peek() && a.StatusMessage.Peek() == "已导出：guide.pdf" })

	// 验证可直接导出未打开的磁盘 Markdown 文件
	subDir := filepath.Join(dir, "chapters")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(subDir, "part1.md")
	if err := os.WriteFile(nested, []byte("# 第一章\n\n子目录内容\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.ExportFile(nested, export.FormatHTML)
	select {
	case req := <-exp.called:
		if req.Format != export.FormatHTML || req.Title != "part1" || req.Markdown != "# 第一章\n\n子目录内容\n" {
			t.Fatalf("unexpected nested export request: %+v", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for nested export")
	}
	drain(func() bool { return !a.Exporting.Peek() })
}

func TestAppAutoSaveRespectsToggle(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "note.md")
	if err := os.WriteFile(doc, []byte("initial\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	posted := make(chan func(), 32)
	drain := func(cond func() bool) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for !cond() {
			select {
			case fn := <-posted:
				fn()
			case <-deadline:
				t.Fatal("timed out waiting for posted update")
			}
		}
	}

	a := New(Config{
		Settings:         settings.NewFileStore(filepath.Join(dir, "settings.json")),
		Post:             func(fn func()) { posted <- fn },
		OutlineDebounce:  5 * time.Millisecond,
		AutoSaveDebounce: 25 * time.Millisecond,
	})
	t.Cleanup(a.Shutdown)

	if a.Settings.Peek().General.AutoSave {
		t.Fatal("AutoSave should be disabled by default")
	}

	a.OpenFile(doc)
	drain(func() bool { return a.ActiveTab() != nil })
	tab := a.ActiveTab()

	// 默认关闭自动保存时，编辑后保持脏状态且不自动写盘
	tab.Editor.Buffer.Edit(editor.Edit{Start: tab.Editor.Buffer.Len(), End: tab.Editor.Buffer.Len(), Text: "edited\n"})
	a.SyncTabText(tab)
	time.Sleep(60 * time.Millisecond)
	for len(posted) > 0 {
		(<-posted)()
	}
	if !tab.Dirty.Peek() {
		t.Fatal("tab should stay dirty while AutoSave is off")
	}

	// 开启自动保存后，已有的脏改动自动保存并写回磁盘
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.AutoSave = true })
	drain(func() bool { return !tab.Dirty.Peek() })
	got, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "initial\nedited\n" {
		t.Fatalf("disk content after enabling AutoSave = %q", string(got))
	}

	// 自动保存开启状态下继续编辑，自动防抖保存
	tab.Editor.Buffer.Edit(editor.Edit{Start: tab.Editor.Buffer.Len(), End: tab.Editor.Buffer.Len(), Text: "again\n"})
	a.SyncTabText(tab)
	drain(func() bool { return !tab.Dirty.Peek() })
	got, err = os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "initial\nedited\nagain\n" {
		t.Fatalf("disk content after auto-save edit = %q", string(got))
	}
}

func TestTypewriterModePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "settings.json")
	doc := filepath.Join(dir, "note.md")
	if err := os.WriteFile(doc, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	waitSave := func(a *App) {
		t.Helper()
		if a.settingsSaveDone == nil {
			t.Fatal("expected settings save to be scheduled")
		}
		select {
		case <-a.settingsSaveDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for settings save")
		}
	}

	posted := make(chan func(), 16)
	a := New(Config{
		Settings:        settings.NewFileStore(storePath),
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	if a.TypewriterMode.Peek() || a.Settings.Peek().General.TypewriterMode {
		t.Fatal("typewriter mode should default to off")
	}

	a.OpenFile(doc)
	deadline := time.After(2 * time.Second)
	for a.ActiveTab() == nil {
		select {
		case fn := <-posted:
			fn()
		case <-deadline:
			t.Fatal("timed out waiting for document open")
		}
	}

	a.ToggleTypewriterMode()
	waitSave(a)
	a.Shutdown()

	restarted := New(Config{Settings: settings.NewFileStore(storePath)})
	t.Cleanup(restarted.Shutdown)
	if !restarted.TypewriterMode.Peek() || !restarted.Settings.Peek().General.TypewriterMode {
		t.Fatal("restarted app did not restore typewriter mode = true")
	}

	restarted.ToggleTypewriterMode()
	waitSave(restarted)

	restartedOff := New(Config{Settings: settings.NewFileStore(storePath)})
	t.Cleanup(restartedOff.Shutdown)
	if restartedOff.TypewriterMode.Peek() || restartedOff.Settings.Peek().General.TypewriterMode {
		t.Fatal("restarted app did not restore typewriter mode = false")
	}
}

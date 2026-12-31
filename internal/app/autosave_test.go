package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/settings"
)

type countingDialogs struct {
	fakeDialogs
	overwriteCalls atomic.Int32
}

func (d *countingDialogs) ConfirmOverwrite(ctx context.Context, title string) (ConfirmChoice, error) {
	d.overwriteCalls.Add(1)
	return d.fakeDialogs.ConfirmOverwrite(ctx, title)
}

func newAutoSaveHarness(t *testing.T, debounce, maxWait time.Duration, onReveal func()) (*testHarness, *countingDialogs) {
	t.Helper()
	posted := make(chan func(), 128)
	d := &countingDialogs{}
	w := newFakeWatcher()
	a := New(Config{
		Dialogs:          d,
		Watcher:          w,
		Post:             func(fn func()) { posted <- fn },
		OutlineDebounce:  5 * time.Millisecond,
		AutoSaveDebounce: debounce,
		AutoSaveMaxWait:  maxWait,
		OnRevealWindow:   onReveal,
	})
	_ = t.TempDir()
	t.Cleanup(func() { a.Shutdown() })
	return &testHarness{
		t:       t,
		app:     a,
		dialogs: &d.fakeDialogs,
		watcher: w,
		posted:  posted,
	}, d
}

func enableAutoSave(a *App) {
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.AutoSave = true })
}

func TestAutoSaveMaxWaitFlushesContinuousTyping(t *testing.T) {
	h, _ := newAutoSaveHarness(t, 80*time.Millisecond, 160*time.Millisecond, nil)
	enableAutoSave(h.app)

	path := filepath.Join(t.TempDir(), "typing.md")
	if err := os.WriteFile(path, []byte("start"), 0o644); err != nil {
		t.Fatal(err)
	}

	var saves atomic.Int32
	h.app.saveFunc = func(p string, content []byte) (fileio.FileStamp, error) {
		saves.Add(1)
		return fileio.SaveAtomic(p, bytes.NewReader(content))
	}

	h.app.OpenFile(path)
	h.waitUntil("tab opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	// 持续每 30ms 输入一次（远短于 80ms 防抖），超过 160ms maxWait 后必须触发兜底落盘
	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(2 * time.Second)
	for saves.Load() == 0 {
		select {
		case fn := <-h.posted:
			fn()
		case <-ticker.C:
			n := tab.Editor.Buffer.Len()
			tab.Editor.Buffer.Edit(editor.Edit{Start: n, End: n, Text: "a"})
			h.app.SyncTabText(tab)
		case <-deadline:
			t.Fatal("timed out waiting for maxWait auto-save during continuous typing")
		}
	}

	// 停止输入后，剩余改动由防抖落盘清空脏状态
	h.waitUntil("final debounced save", func() bool { return !tab.Dirty.Peek() && !tab.saving })
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != tab.Editor.Buffer.String() {
		t.Fatalf("disk content = %q, want %q", string(got), tab.Editor.Buffer.String())
	}
}

func TestAutoSaveFlushOnBlurAndDeduplicatesInFlightSave(t *testing.T) {
	h, _ := newAutoSaveHarness(t, time.Hour, time.Hour, nil)
	path := filepath.Join(t.TempDir(), "blur.md")
	if err := os.WriteFile(path, []byte("v0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	h.app.saveFunc = func(p string, content []byte) (fileio.FileStamp, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return fileio.SaveAtomic(p, bytes.NewReader(content))
	}

	h.app.OpenFile(path)
	h.waitUntil("tab opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 2, Text: "v1"})
	h.app.SyncTabText(tab)

	// 自动保存关闭时，失焦刷盘不写盘
	h.app.FlushAutoSave()
	if calls.Load() != 0 || tab.saving {
		t.Fatal("FlushAutoSave must be a no-op when AutoSave is disabled")
	}

	// 开启自动保存并模拟窗口失焦：不等防抖立即落盘
	enableAutoSave(h.app)
	h.app.FlushAutoSave()
	<-started
	if tab.autoSaveTimer != nil || tab.autoSaveMaxTimer != nil {
		t.Fatal("FlushAutoSave should cancel scheduled auto-save timers")
	}

	// 写盘期间无新编辑时再次失焦（如 OnBlur + OnDidResignActive 连发），不应触发重复写盘
	h.app.FlushAutoSave()
	if tab.pendingSave {
		t.Fatal("duplicate FlushAutoSave without new edits must not queue pendingSave")
	}

	close(release)
	h.waitUntil("blur flush finished", func() bool { return !tab.saving && !tab.Dirty.Peek() })
	if calls.Load() != 1 {
		t.Fatalf("save calls = %d, want 1", calls.Load())
	}
	got, _ := os.ReadFile(path)
	if string(got) != "v1\n" {
		t.Fatalf("disk content = %q, want %q", string(got), "v1\n")
	}
}

func TestAutoSaveExternalConflictMarksBannerWithoutModal(t *testing.T) {
	h, dialogs := newAutoSaveHarness(t, time.Hour, time.Hour, nil)
	enableAutoSave(h.app)

	path := filepath.Join(t.TempDir(), "conflict.md")
	if err := os.WriteFile(path, []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFile(path)
	h.waitUntil("tab opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	tab.Editor.Buffer.Edit(editor.Edit{Start: 4, End: 4, Text: " local"})
	h.app.SyncTabText(tab)

	// 外部修改磁盘文件（长度变化确保 FileStamp 变更）
	if err := os.WriteFile(path, []byte("external modification on disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 自动保存遇冲突：静默标记 ConflictChanged，不弹 ConfirmOverwrite 模态框
	h.app.FlushAutoSave()
	h.waitUntil("conflict marked", func() bool { return !tab.saving && tab.Conflict.Peek() == ConflictChanged })
	if dialogs.overwriteCalls.Load() != 0 {
		t.Fatalf("auto-save should not open ConfirmOverwrite modal, got %d calls", dialogs.overwriteCalls.Load())
	}
	got, _ := os.ReadFile(path)
	if string(got) != "external modification on disk\n" {
		t.Fatalf("external file was unexpectedly overwritten: %q", string(got))
	}

	// 手动保存遇冲突：正常弹 ConfirmOverwrite 询问用户
	dialogs.overwriteChoice = ChoiceCancel
	h.app.SaveTab(tab)
	h.waitUntil("manual save conflict checked", func() bool { return !tab.saving && dialogs.overwriteCalls.Load() == 1 })
}

func TestAutoSaveCloseTabFlushesAndFallsBack(t *testing.T) {
	h, _ := newAutoSaveHarness(t, time.Hour, time.Hour, nil)
	enableAutoSave(h.app)

	dir := t.TempDir()
	okPath := filepath.Join(dir, "ok.md")
	failPath := filepath.Join(dir, "fail.md")
	roPath := filepath.Join(dir, "readonly.md")
	for _, p := range []string{okPath, failPath, roPath} {
		if err := os.WriteFile(p, []byte("origin\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. 可自动保存的脏标签：关闭时静默落盘并直接关闭，不弹确认框
	h.app.OpenFile(okPath)
	h.waitUntil("ok tab opened", func() bool { return h.app.ActiveTab() != nil })
	okTab := h.app.ActiveTab()
	okTab.Editor.Buffer.Edit(editor.Edit{Start: 6, End: 6, Text: " saved"})
	h.app.SyncTabText(okTab)

	h.app.RequestCloseTab(okTab.ID)
	if h.app.UnsavedPrompt.Peek() != nil {
		t.Fatal("auto-save close tab should not open unsaved prompt immediately")
	}
	h.waitUntil("ok tab auto-saved and closed", func() bool { return len(h.app.Tabs.Peek()) == 0 })
	got, _ := os.ReadFile(okPath)
	if string(got) != "origin saved\n" {
		t.Fatalf("disk content = %q, want %q", string(got), "origin saved\n")
	}

	// 2. 自动保存写盘失败：退回未保存确认弹窗，保留标签不丢改动
	h.app.OpenFile(failPath)
	h.waitUntil("fail tab opened", func() bool { return h.app.ActiveTab() != nil })
	failTab := h.app.ActiveTab()
	failTab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "new "})
	h.app.SyncTabText(failTab)
	h.app.saveFunc = func(string, []byte) (fileio.FileStamp, error) {
		return fileio.FileStamp{}, errors.New("disk full")
	}

	h.app.RequestCloseTab(failTab.ID)
	h.waitUntil("fallback unsaved prompt", func() bool {
		p := h.app.UnsavedPrompt.Peek()
		return p != nil && p.Kind == UnsavedCloseTab && p.tabID == failTab.ID
	})
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatal("tab must remain open when auto-save fails on close")
	}
	h.app.ResolveUnsavedPrompt(ChoiceDiscard)
	h.app.saveFunc = nil

	// 3. 只读脏标签：直接弹出未保存确认弹窗
	h.app.OpenFile(roPath)
	h.waitUntil("ro tab opened", func() bool { return h.app.ActiveTab() != nil })
	roTab := h.app.ActiveTab()
	roTab.readOnly = true
	roTab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "ro "})
	h.app.SyncTabText(roTab)

	h.app.RequestCloseTab(roTab.ID)
	p := h.app.UnsavedPrompt.Peek()
	if p == nil || p.Kind != UnsavedCloseTab || p.tabID != roTab.ID {
		t.Fatalf("expected unsaved prompt for read-only tab, got %+v", p)
	}
	h.app.ResolveUnsavedPrompt(ChoiceDiscard)
}

func TestAutoSaveConfirmCloseWindowFlushesAndFallsBack(t *testing.T) {
	var reveals atomic.Int32
	h, _ := newAutoSaveHarness(t, time.Hour, time.Hour, func() {
		reveals.Add(1)
	})
	enableAutoSave(h.app)

	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.md")
	p2 := filepath.Join(dir, "b.md")
	if err := os.WriteFile(p1, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenPaths([]string{p1, p2}, false)
	h.waitUntil("two tabs opened", func() bool { return len(h.app.Tabs.Peek()) == 2 })
	for _, tab := range h.app.Tabs.Peek() {
		tab.Editor.Buffer.Edit(editor.Edit{Start: 1, End: 1, Text: "!"})
		h.app.SyncTabText(tab)
	}

	// 1. 全部可自动保存：退出前静默刷盘并直接放行，无弹窗
	closed := false
	h.app.ConfirmCloseWindow(func() { closed = true })
	h.waitUntil("window allowed to close after flush", func() bool { return closed })
	if h.app.UnsavedPrompt.Peek() != nil {
		t.Fatal("should not show unsaved prompt when all tabs auto-saved cleanly")
	}
	got1, _ := os.ReadFile(p1)
	got2, _ := os.ReadFile(p2)
	if string(got1) != "a!\n" || string(got2) != "b!\n" {
		t.Fatalf("saved contents = %q and %q", string(got1), string(got2))
	}

	// 2. 混合场景：tab1(a.md) 正常自动保存，tab2(b.md) 外部冲突，仅对 b.md 弹出确认框并唤起窗口
	h.app.closing = false
	canon1, _ := fileio.CanonicalPath(p1)
	canon2, _ := fileio.CanonicalPath(p2)
	tab1 := h.app.TabByID(canon1)
	tab2 := h.app.TabByID(canon2)
	tab1.Editor.Buffer.Edit(editor.Edit{Start: 2, End: 2, Text: "?"})
	h.app.SyncTabText(tab1)
	tab2.Editor.Buffer.Edit(editor.Edit{Start: 2, End: 2, Text: "?"})
	h.app.SyncTabText(tab2)
	if err := os.WriteFile(p2, []byte("changed externally on disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	closed2 := false
	h.app.ConfirmCloseWindow(func() { closed2 = true })
	h.waitUntil("fallback close prompt for conflicted tab", func() bool {
		return h.app.UnsavedPrompt.Peek() != nil
	})
	if closed2 {
		t.Fatal("window must not close while conflicted tab remains unsaved")
	}
	prompt := h.app.UnsavedPrompt.Peek()
	if prompt.Kind != UnsavedCloseApp || len(prompt.Titles) != 1 || prompt.Titles[0] != "b.md" {
		t.Fatalf("expected prompt only for b.md, got %+v", prompt)
	}
	if tab1.Dirty.Peek() {
		t.Fatal("tab1 should already be cleanly saved")
	}
	if reveals.Load() != 1 {
		t.Fatalf("OnRevealWindow calls = %d, want 1", reveals.Load())
	}

	// 取消退出后重置 closing，允许后续再次触发关闭
	h.app.ResolveUnsavedPrompt(ChoiceCancel)
	if h.app.closing {
		t.Fatal("canceling close prompt must reset closing flag")
	}
	h.app.ConfirmCloseWindow(func() { closed2 = true })
	if h.app.UnsavedPrompt.Peek() == nil {
		t.Fatal("second ConfirmCloseWindow should prompt again after cancel")
	}
	h.app.ResolveUnsavedPrompt(ChoiceDiscard)
	if !closed2 {
		t.Fatal("discard should invoke allowClose")
	}
}

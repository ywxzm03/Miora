package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/settings"
)

func waitApp(t *testing.T, tt *ui.Tester, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for UI condition; texts=%q", tt.Texts())
}

func assertNoReactiveIssues(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked signal reads detected: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("owned writes detected: %v", got)
	}
}

func TestSidebarSwitchAndSearchFilter(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "Chapter-01.md")
	p2 := filepath.Join(dir, "Chapter-08.md")
	if err := os.WriteFile(p1, []byte("# 翻译阶段\n\n## 概念\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("# 异常\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("Chapter-01.md") && tt.HasText("Chapter-08.md") })

	if !tt.HasText("文件") {
		t.Fatalf("expected sidebar title 文件, got %q", tt.Texts())
	}
	title, _ := tt.Find("文件")
	for _, sample := range []struct {
		y       float32
		visible bool
	}{{180, false}, {140, true}, {180, false}} {
		tt.MoveTo(ui.Point{X: 120, Y: sample.y})
		for _, label := range []string{"切换侧栏视图", "搜索"} {
			if _, ok := tt.Find(label); ok != sample.visible {
				t.Fatalf("%q visible at y=%g: got %v, want %v", label, sample.y, ok, sample.visible)
			}
		}
		if bounds, _ := tt.Find("文件"); bounds != title {
			t.Fatalf("sidebar title moved from %+v to %+v", title, bounds)
		}
	}

	// Filter files via search button.
	tt.MoveTo(ui.Point{X: 120, Y: 40})
	beforeSearch := tt.Image()
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	tt.Advance(60 * time.Millisecond)
	midSearch := tt.Image()
	y := int(title.Center().Y) + 8
	if midSearch.RGBAAt(36, y) != beforeSearch.RGBAAt(36, y) || midSearch.RGBAAt(200, y) == beforeSearch.RGBAAt(200, y) {
		t.Fatal("search should reveal the right side before reaching the left")
	}
	tt.Advance(workspaceMotion.Duration)
	field, ok := tt.Find("侧栏搜索")
	if !ok || !tt.Focused("侧栏搜索") || math.Abs(float64(field.Center().Y-title.Center().Y)) > 1 {
		t.Fatalf("expected focused search field in the title row, got %+v with title %+v", field, title)
	}
	cancel, ok := tt.Find("取消搜索")
	if !ok || cancel.X < field.X+field.W {
		t.Fatalf("expected cancel button to the right of the search field, got %+v", cancel)
	}
	caretOn := tt.Image()
	tt.Advance(350 * time.Millisecond)
	caretOff := tt.Image()
	blinkPixels := 0
	for y := int(field.Y) + 4; y < int(field.Y+field.H)-4; y++ {
		for x := int(field.X) + 26; x < int(field.X)+36; x++ {
			if caretOn.RGBAAt(x, y) != caretOff.RGBAAt(x, y) {
				blinkPixels++
			}
		}
	}
	if blinkPixels == 0 {
		t.Fatal("focused search caret did not blink")
	}
	a.SetSearchQuery("Chapter-08")
	tt.Frame()
	if !tt.HasText("Chapter-08.md") || tt.HasText("Chapter-01.md") {
		t.Fatalf("search filter mismatch: %q", tt.Texts())
	}
	if err := tt.Click("取消搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(workspaceMotion.Duration)
	if a.SearchOpen.Peek() || a.SearchQuery.Peek() != "" || !tt.HasText("Chapter-01.md") {
		t.Fatal("cancel should close the search and restore the file list")
	}

	// Open Chapter-01 directly and switch sidebar to Outline.
	a.OpenFile(p1)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && len(a.ActiveTab().Outline.Peek().Items) == 2 })

	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatalf("click switch sidebar mode: %v", err)
	}
	tt.Frame()
	if !tt.HasText("大纲") || !tt.HasText("翻译阶段") || !tt.HasText("概念") {
		t.Fatalf("expected outline view items, got %q", tt.Texts())
	}
	assertNoReactiveIssues(t, tt)
}

func TestHeaderControlsAndSidebarCollapse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("# 异常\n\n正文内容\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	// The reader starts with line numbers disabled and no persistent mode labels.
	tab := a.ActiveTab()
	if tab.Editor.LineNumbers != editor.LineNumbersOff {
		t.Fatalf("LineNumbers = %v, want LineNumbersOff", tab.Editor.LineNumbers)
	}
	if tt.HasText("编辑模式") || tt.HasText("预览模式") {
		t.Fatalf("mode text should not be permanently displayed: %q", tt.Texts())
	}
	for _, sample := range []struct {
		point   ui.Point
		visible bool
	}{
		{ui.Point{X: 820, Y: 30}, false},
		{ui.Point{X: 1000, Y: 80}, true},
		{ui.Point{X: 1000, Y: 180}, false},
		{ui.Point{X: 1040, Y: 20}, true},
		{ui.Point{X: 120, Y: 40}, false},
		{ui.Point{X: 1040, Y: 20}, true},
	} {
		tt.MoveTo(sample.point)
		for _, label := range []string{"切换沉浸模式", "切换侧边栏"} {
			if _, ok := tt.Find(label); ok != sample.visible {
				t.Fatalf("%q visible at %+v: got %v, want %v", label, sample.point, ok, sample.visible)
			}
		}
		if _, ok := tt.Find("切换模式"); ok {
			t.Fatalf("mode switch visible at %+v", sample.point)
		}
	}

	// Click sidebar collapse icon -> hides sidebar, then click again -> restores sidebar.
	if err := tt.Click("切换侧边栏"); err != nil {
		t.Fatalf("click sidebar collapse: %v", err)
	}
	tt.Advance(workspaceMotion.Duration)
	if a.SidebarOpen.Peek() || tt.HasText("大纲") || tt.HasText("文件") {
		t.Fatalf("sidebar should be hidden after collapse: open=%v texts=%q", a.SidebarOpen.Peek(), tt.Texts())
	}

	if err := tt.Click("切换侧边栏"); err != nil {
		t.Fatalf("click sidebar expand: %v", err)
	}
	tt.Frame()
	if !a.SidebarOpen.Peek() {
		t.Fatalf("expected SidebarOpen=true")
	}
	assertNoReactiveIssues(t, tt)
}

func TestTabDirtyDotLifecycleAndOutlineSync(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sync.md")
	sibling := filepath.Join(dir, "sibling.md")
	if err := os.WriteFile(path, []byte("# 第一章\n\nline 1\n\n## 第二节\n\nline 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sibling, []byte("# 同级\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 2
	})

	if !tt.HasText("Notes") || !tt.HasText("sibling.md") {
		t.Fatalf("expected parent dir Notes and sibling.md in Files sidebar, got %q", tt.Texts())
	}

	tab := a.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "\n"})
	a.SyncTabText(tab)
	tt.Frame()
	if !tab.Dirty.Peek() {
		t.Fatalf("expected tab.Dirty=true after edit")
	}

	// Save clears dirty and debounced outline reflects the inserted newline.
	a.SaveTab(tab)
	waitApp(t, tt, func() bool {
		return !tab.Dirty.Peek() && tab.Outline.Peek().Version == tab.Editor.Buffer.Version()
	})

	// Switch sidebar to Outline and click second outline item in Edit mode -> jumps cursor & updates ActiveHeading.
	tt.MoveTo(ui.Point{X: 120, Y: 40})
	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatalf("click switch sidebar mode: %v", err)
	}
	tt.Frame()
	if err := tt.Click("第二节"); err != nil {
		t.Fatalf("click outline item: %v", err)
	}
	tt.Frame()
	if tab.ActiveHeading.Peek() != 1 {
		t.Fatalf("ActiveHeading = %d, want 1", tab.ActiveHeading.Peek())
	}
	if tab.Editor.CursorPos().Line != tab.Outline.Peek().Items[1].SourceLine-1 {
		t.Fatalf("editor cursor line = %d, want %d", tab.Editor.CursorPos().Line, tab.Outline.Peek().Items[1].SourceLine-1)
	}

	// Click first outline item again -> updates ActiveHeading and moves the cursor.
	if err := tt.Click("第一章"); err != nil {
		t.Fatalf("click first outline item: %v", err)
	}
	tt.Frame()
	if tab.ActiveHeading.Peek() != 0 {
		t.Fatalf("ActiveHeading = %d, want 0", tab.ActiveHeading.Peek())
	}
	assertNoReactiveIssues(t, tt)
}

func TestEditOutlineClickScrollsSmoothly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outline-edit.md")
	source := "# 第一节\n\n" + strings.Repeat("第一节正文。\n\n", 45) +
		"# 第二节\n\n" + strings.Repeat("第二节正文。\n\n", 45)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 2
	})
	tab := a.ActiveTab()
	ed := tab.Editor
	tt.MoveTo(ui.Point{X: 120, Y: 40})
	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatal(err)
	}
	line := tab.Outline.Peek().Items[1].SourceLine - 1
	if err := tt.Click("第二节"); err != nil {
		t.Fatal(err)
	}
	if got := ed.CursorPos(); got != (editor.Pos{Line: line}) {
		t.Fatalf("editor cursor after outline click = %+v, want start of line %d", got, line)
	}
	start := ed.ScrollY()
	tt.Advance(64 * time.Millisecond)
	middle := ed.ScrollY()
	tt.Advance(400 * time.Millisecond)
	end := ed.ScrollY()
	if start >= middle || middle >= end {
		t.Fatalf("editor scroll positions = %v, %v, %v, want gradual movement", start, middle, end)
	}
	if r, ok := ed.Rect(ed.Cursor()); !ok || r.Y < 0 || float64(r.Y+r.H) > ed.ViewportHeight() {
		t.Fatalf("target caret is outside the editor after scrolling: %+v, found=%t", r, ok)
	}

	if err := tt.Click("第一节"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(64 * time.Millisecond)
	tt.Scroll(ui.Point{X: 540, Y: 400}, 0, 120)
	tt.Advance(400 * time.Millisecond)
	if ed.ScrollY() <= 0 {
		t.Fatal("wheel input did not interrupt the outline scroll back to the top")
	}

	tt.SetReduceMotion(true)
	if err := tt.Click("第一节"); err != nil {
		t.Fatal(err)
	}
	if got := ed.ScrollY(); got != 0 {
		t.Fatalf("editor scrolled to %v with reduced motion, want 0 immediately", got)
	}
	assertNoReactiveIssues(t, tt)
}

func TestTabNavigationShortcuts(t *testing.T) {
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	dir := t.TempDir()
	for i, title := range []string{"B", "A", "C"} {
		path := filepath.Join(dir, title+".md")
		if err := os.WriteFile(path, []byte("# 标题"+title+"\n\n正文"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.OpenFile(path)
		waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == i+1 })
	}

	tt.ClickAt(ui.Point{X: 510, Y: 135})
	if field, ok := tt.AccessByRole(ui.RoleTextField, ""); !ok || !field.Focused {
		t.Fatal("expected editor focus before navigating tabs")
	}
	useShortcut := func(key ui.Key, title string) {
		t.Helper()
		tt.Key(ui.Cmd|ui.Alt, key)
		if got := a.ActiveTab().Title; got != title {
			t.Fatalf("active tab after %v = %q, want %q", key, got, title)
		}
	}
	useShortcut(ui.KeyRight, "C.md")
	useShortcut(ui.KeyLeft, "A.md")
	useShortcut(ui.KeyLeft, "B.md")
	useShortcut(ui.KeyLeft, "B.md")
	useShortcut(ui.KeyRight, "A.md")

	useShortcut(ui.KeyRight, "C.md")
	if got := a.ActiveTab().Editor.Buffer.String(); !strings.Contains(got, "标题C") {
		t.Fatal("active tab did not show the selected document")
	}
	assertNoReactiveIssues(t, tt)
}

func TestTabWidthStableOnBoldToggle(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "Chapter-01.md")
	p2 := filepath.Join(dir, "Chapter-02.md")
	if err := os.WriteFile(p1, []byte("# Ch1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("# Ch2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(p1)
	a.OpenFile(p2)
	waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == 2 })

	r1Inactive, ok1 := tt.Find("标签 Chapter-01.md")
	r2Active, ok2 := tt.Find("标签 Chapter-02.md")
	if !ok1 || !ok2 {
		t.Fatalf("expected both tab rects, got ok1=%v ok2=%v", ok1, ok2)
	}

	if err := tt.Click("标签 Chapter-01.md"); err != nil {
		t.Fatalf("click tab 1: %v", err)
	}
	tt.Frame()

	r1Active, _ := tt.Find("标签 Chapter-01.md")
	r2Inactive, _ := tt.Find("标签 Chapter-02.md")
	if r1Active.W != r1Inactive.W || r2Inactive.W != r2Active.W {
		t.Fatalf("tab width changed on bold toggle: tab1 %.2f->%.2f, tab2 %.2f->%.2f",
			r1Inactive.W, r1Active.W, r2Active.W, r2Inactive.W)
	}
	if r1Active.X != r1Inactive.X || r2Inactive.X != r2Active.X {
		t.Fatalf("tab X shifted on bold toggle: tab1 %.2f->%.2f, tab2 %.2f->%.2f",
			r1Inactive.X, r1Active.X, r2Active.X, r2Inactive.X)
	}
	assertNoReactiveIssues(t, tt)
}

type fakeSplitDialog struct {
	files  []string
	folder string
}

func (d *fakeSplitDialog) OpenFiles(context.Context) ([]string, error) { return d.files, nil }
func (d *fakeSplitDialog) OpenFolder(context.Context) (string, error)  { return d.folder, nil }
func (d *fakeSplitDialog) ConfirmUnsaved(context.Context, []string) (app.ConfirmChoice, error) {
	return app.ChoiceCancel, nil
}
func (d *fakeSplitDialog) ConfirmOverwrite(context.Context, string) (app.ConfirmChoice, error) {
	return app.ChoiceCancel, nil
}

type fakeUnifiedDialog struct {
	fakeSplitDialog
	paths []string
}

func (d *fakeUnifiedDialog) OpenAny(context.Context) ([]string, error) { return d.paths, nil }

func TestWelcomeScreenAndRecentFolders(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "CSAPP")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Chapter-01.md")
	if err := os.WriteFile(file, []byte("# Ch1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dlg := &fakeSplitDialog{files: []string{file}, folder: dir}
	a := app.New(app.Config{Dialogs: dlg, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })
	a.RecentDirs.Set([]string{dir})

	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	// Welcome state hides sidebar chrome and top-right controls; non-unified platforms show split open buttons + recent dirs.
	for _, hidden := range []string{"切换侧栏视图", "搜索", "文件", "大纲", "切换侧边栏", "切换模式"} {
		if _, ok := tt.Find(hidden); ok {
			t.Fatalf("element %q must be hidden during welcome state", hidden)
		}
	}
	if !tt.HasText("打开文件") || !tt.HasText("打开文件夹") || !tt.HasText("最近打开") || !tt.HasText(dir) {
		t.Fatalf("expected split open buttons and recent dir %q, got %q", dir, tt.Texts())
	}

	// Clicking a recent folder dismisses the welcome page and shows the sidebar workspace.
	if err := tt.Click(dir); err != nil {
		t.Fatalf("click recent dir: %v", err)
	}
	waitApp(t, tt, func() bool { return tt.HasText("Chapter-01.md") })
	if tt.HasText("最近打开") || tt.HasText("MDX") {
		t.Fatalf("welcome page should be dismissed once a folder is opened, got %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 120, Y: 40})
	if _, ok := tt.Find("切换侧栏视图"); !ok {
		t.Fatalf("expected sidebar chrome after opening workspace")
	}
	assertNoReactiveIssues(t, tt)

	// Split buttons invoke their respective dialogs.
	aFile := app.New(app.Config{Dialogs: dlg, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { aFile.Shutdown() })
	ttFile := ui.NewTester(NewView(aFile), 1080, 700)
	ttFile.Frame()
	if err := ttFile.Click("打开文件"); err != nil {
		t.Fatalf("click 打开文件: %v", err)
	}
	waitApp(t, ttFile, func() bool { return aFile.ActiveTab() != nil && ttFile.HasText("Chapter-01.md") })
	assertNoReactiveIssues(t, ttFile)

	aDir := app.New(app.Config{Dialogs: dlg, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { aDir.Shutdown() })
	ttDir := ui.NewTester(NewView(aDir), 1080, 700)
	ttDir.Frame()
	if err := ttDir.Click("打开文件夹"); err != nil {
		t.Fatalf("click 打开文件夹: %v", err)
	}
	waitApp(t, ttDir, func() bool { return ttDir.HasText("CSAPP") && ttDir.HasText("Chapter-01.md") })
	assertNoReactiveIssues(t, ttDir)
}

func TestCloseAllTabsAfterOpenFileDoesNotShowWelcomePage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "CSAPP")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(dir, "Chapter-01.md")
	p2 := filepath.Join(dir, "Chapter-02.md")
	if err := os.WriteFile(p1, []byte("# Ch1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("# Ch2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	a.OpenFile(p1)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && tt.HasText("Chapter-02.md") })

	// Collapse sidebar while viewing the file, then close the only open tab:
	// sidebar must re-expand, collapse icon must disappear, and welcome page must NOT reappear.
	a.ToggleSidebarOpen()
	tt.Frame()
	a.RequestCloseTab(a.ActiveTab().ID)
	waitApp(t, tt, func() bool { return a.ActiveTab() == nil && len(a.Tabs.Peek()) == 0 })

	if !a.SidebarOpen.Peek() {
		t.Fatalf("expected sidebar to re-open when all tabs are closed")
	}
	if _, ok := tt.Find("切换侧边栏"); ok {
		t.Fatalf("collapse icon must be hidden when no file is selected")
	}
	if tt.HasText("MDX") || tt.HasText("最近打开") {
		t.Fatalf("welcome page must not reappear after closing all tabs, got %q", tt.Texts())
	}
	if !tt.HasText("CSAPP") || !tt.HasText("Chapter-01.md") || !tt.HasText("Chapter-02.md") {
		t.Fatalf("expected sidebar folder and sibling files to remain visible, got %q", tt.Texts())
	}
	assertNoReactiveIssues(t, tt)
}

func TestEmptyViewDirectUnifiedOpenOnMac(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Intro.md")
	if err := os.WriteFile(file, []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{
		Dialogs:         &fakeUnifiedDialog{paths: []string{dir, file}},
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	if !tt.HasText("打开") || tt.HasText("打开文件") || tt.HasText("打开文件夹") {
		t.Fatalf("unified-dialog platform should show single 打开 button only, got %q", tt.Texts())
	}

	if err := tt.Click("打开"); err != nil {
		t.Fatalf("click 打开: %v", err)
	}
	waitApp(t, tt, func() bool {
		return tt.HasText("Notes") && tt.HasText("Intro.md") && a.ActiveTab() != nil
	})
	assertNoReactiveIssues(t, tt)
}

func TestModeSwitchToastsKeepLightBackground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	if err := os.WriteFile(path, []byte("# 正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) { c.Theme = settings.ThemeLight })
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	light := color.RGBA{R: 244, G: 244, B: 245, A: 255}
	for _, step := range []struct {
		change func()
		title  string
		color  color.RGBA
	}{
		{a.ToggleImmersiveMode, "已进入沉浸状态", light},
		{a.ToggleTypewriterMode, "已开启打字机模式", light},
		{a.ToggleImmersiveMode, "已退出沉浸模式", light},
		{a.ToggleTypewriterMode, "已关闭打字机模式", light},
		{func() { a.NotifyStatus("已保存") }, "已保存", color.RGBA{R: 29, G: 29, B: 31, A: 255}},
	} {
		step.change()
		tt.Frame()
		toast, ok := tt.AccessByRole(ui.RoleStatus, step.title)
		if !ok {
			t.Fatalf("toast %q is missing", step.title)
		}
		if got := tt.Image().RGBAAt(int(toast.Bounds.X)+6, int(toast.Bounds.Center().Y)); got != step.color {
			t.Fatalf("toast %q background = %v, want %v", step.title, got, step.color)
		}
	}
}

func TestImmersiveModeToggleButtonAndShortcut(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	const initialText = "# 沉浸阅读\n\n正文内容\n"
	if err := os.WriteFile(path, []byte(initialText), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	// Click immersive icon -> hides tabs, icons, and sidebar; shows toast reminder.
	tt.MoveTo(ui.Point{X: 1040, Y: 20})
	if err := tt.Click("切换沉浸模式"); err != nil {
		t.Fatalf("click immersive toggle: %v", err)
	}
	tt.Frame()
	if !a.ImmersiveMode.Peek() || a.StatusMessage.Peek() != "已进入沉浸状态" || !tt.HasText("已进入沉浸状态") {
		t.Fatalf("expected immersive mode active with toast, got active=%v texts=%q", a.ImmersiveMode.Peek(), tt.Texts())
	}
	for _, hidden := range []string{"标签 doc.md", "切换模式", "切换侧边栏"} {
		if _, ok := tt.Find(hidden); ok {
			t.Fatalf("expected %q to be hidden in immersive mode", hidden)
		}
	}
	if _, ok := tt.Find("切换沉浸模式"); !ok {
		t.Fatal("exit icon should appear without moving the pointer after entry")
	}
	if !tt.DragRegionAt(ui.Point{X: 540, Y: 16}) {
		t.Fatal("immersive mode should keep a draggable window region at the top")
	}
	drags := tt.WindowDrags()
	tt.ClickAt(ui.Point{X: 540, Y: 16})
	if tt.WindowDrags() != drags+1 {
		t.Fatalf("immersive drag region moved the window %d times, want %d", tt.WindowDrags(), drags+1)
	}
	tt.Advance(workspaceMotion.Duration)
	if tt.HasText("文件") || tt.HasText("大纲") {
		t.Fatalf("sidebar should be hidden in immersive mode: %q", tt.Texts())
	}
	// Check that the immersive header remains white after the transition.
	frame := tt.Image()
	x := frame.Bounds().Dx() / 2
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := 0; y < int(appPalette.TopBarMinHeight); y++ {
		if pixel := frame.RGBAAt(x, y); pixel != white {
			t.Fatalf("immersive header pixel at y=%d = %v, want white", y, pixel)
		}
	}

	// Leaving the top strip hides the icon until the pointer returns.
	tt.MoveTo(ui.Point{X: 540, Y: 350})
	if _, ok := tt.Find("切换沉浸模式"); ok {
		t.Fatal("exit icon should hide while reading")
	}
	tt.MoveTo(ui.Point{X: 1040, Y: 20})
	if err := tt.Click("切换沉浸模式"); err != nil {
		t.Fatalf("click exit immersive: %v", err)
	}
	tt.Frame()
	if a.ImmersiveMode.Peek() || !tt.HasText("已退出沉浸模式") {
		t.Fatalf("expected immersive mode exited with toast, got active=%v texts=%q", a.ImmersiveMode.Peek(), tt.Texts())
	}
	if _, ok := tt.Find("标签 doc.md"); !ok || !tt.HasText("文件") {
		t.Fatalf("expected tab capsule and sidebar restored after exiting immersive mode")
	}

	// Shortcut while editor is focused must NOT insert a newline, and exiting must preserve SidebarOpen=false.
	a.ToggleSidebarOpen()
	tt.Frame()
	tt.MoveTo(ui.Point{X: 540, Y: 350})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if !a.ImmersiveMode.Peek() {
		t.Fatalf("expected Cmd/Ctrl+Shift+Enter to enter immersive mode")
	}
	if got := a.ActiveTab().Editor.Buffer.Snapshot().String(); got != initialText {
		t.Fatalf("shortcut modified document buffer: got %q, want %q", got, initialText)
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if a.ImmersiveMode.Peek() || a.SidebarOpen.Peek() {
		t.Fatalf("expected immersive=false and prior SidebarOpen=false preserved, got imm=%v side=%v",
			a.ImmersiveMode.Peek(), a.SidebarOpen.Peek())
	}

	// Closing the last tab while in immersive mode must automatically exit immersive mode.
	a.ToggleImmersiveMode()
	tt.Frame()
	a.RequestCloseTab(a.ActiveTab().ID)
	waitApp(t, tt, func() bool { return a.ActiveTab() == nil && !a.ImmersiveMode.Peek() })
	assertNoReactiveIssues(t, tt)
}

func makeTestPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func saveScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	assertNoReactiveIssues(t, tt)
	dir := os.Getenv("MDX_SCREENSHOTS")
	if dir == "" {
		return
	}
	tt.Advance(3 * time.Second)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), pngData.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func countAccessRole(tt *ui.Tester, role ui.AccessRole, name string) int {
	count := 0
	for _, node := range tt.AccessAll() {
		if node.Role == role && (name == "" || node.Name == name) {
			count++
		}
	}
	return count
}

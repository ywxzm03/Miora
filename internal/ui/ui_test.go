package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/app"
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

	// Filter files via search button.
	if err := tt.Click("搜索"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	a.SetSearchQuery("Chapter-08")
	tt.Frame()
	if !tt.HasText("Chapter-08.md") || tt.HasText("Chapter-01.md") {
		t.Fatalf("search filter mismatch: %q", tt.Texts())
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

func assertNoReactiveIssues(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked signal reads detected: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("owned writes detected: %v", got)
	}
}

func TestModeToggleToastAndSidebarCollapse(t *testing.T) {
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

	// Default mode is Edit; top bar must not show persistent mode name labels.
	if a.ViewMode.Peek() != app.ModeEdit {
		t.Fatalf("default mode = %v, want ModeEdit", a.ViewMode.Peek())
	}
	if tt.HasText("编辑模式") || tt.HasText("预览模式") {
		t.Fatalf("mode text should not be permanently displayed: %q", tt.Texts())
	}

	// Click mode toggle icon -> Preview + transient toast reminder.
	if err := tt.Click("切换模式"); err != nil {
		t.Fatalf("click mode toggle: %v", err)
	}
	tt.Frame()
	if a.ViewMode.Peek() != app.ModePreview {
		t.Fatalf("expected ModePreview")
	}
	if !tt.HasText("已切换至预览模式") {
		t.Fatalf("expected preview mode toast reminder, got %q", tt.Texts())
	}
	if toastRect, ok := tt.Find("已切换至预览模式"); !ok {
		t.Fatalf("expected toast element rect for preview mode reminder")
	} else {
		bottomGap := 700 - (toastRect.Y + toastRect.H)
		if bottomGap < 27 || bottomGap > 29 {
			t.Fatalf("toast bottom gap = %.1f (rect=%+v), want ~28", bottomGap, toastRect)
		}
		centerX := toastRect.X + toastRect.W/2
		if centerX < 538 || centerX > 542 {
			t.Fatalf("toast centerX = %.1f (rect=%+v), want ~540", centerX, toastRect)
		}
	}

	// Click sidebar collapse icon -> hides sidebar, preserves top-right toggle.
	if err := tt.Click("切换侧边栏"); err != nil {
		t.Fatalf("click sidebar collapse: %v", err)
	}
	tt.Frame()
	if a.SidebarOpen.Peek() {
		t.Fatalf("expected SidebarOpen=false")
	}
	if tt.HasText("大纲") || tt.HasText("文件") {
		t.Fatalf("sidebar should be hidden after collapse: %q", tt.Texts())
	}

	// Click again -> restores sidebar.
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

	// Opening a single file shows its parent folder and sibling Markdown files in the Files panel.
	if !tt.HasText("Notes") || !tt.HasText("sibling.md") {
		t.Fatalf("expected parent dir Notes and sibling.md in Files sidebar, got %q", tt.Texts())
	}

	tab := a.ActiveTab()
	// Edit buffer -> dirty becomes true.
	tab.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "\n"})
	a.SyncTabText(tab)
	tt.Frame()
	if !tab.Dirty.Peek() {
		t.Fatalf("expected tab.Dirty=true after edit")
	}

	// Save -> dirty clears reliably despite MarkSaved not bumping version; also wait for debounced outline to reflect inserted newline.
	a.SaveTab(tab)
	waitApp(t, tt, func() bool {
		return !tab.Saving && !tab.Dirty.Peek() && tab.Outline.Peek().Version == tab.Buffer.Version()
	})

	// Switch sidebar to Outline and click second outline item in Edit mode -> jumps cursor & updates ActiveHeading.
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

	// Switch to Preview mode and click first outline item -> updates ActiveHeading without panic.
	if err := tt.Click("切换模式"); err != nil {
		t.Fatalf("click mode toggle: %v", err)
	}
	tt.Frame()
	if err := tt.Click("第一章"); err != nil {
		t.Fatalf("click outline item in preview: %v", err)
	}
	tt.Frame()
	if tab.ActiveHeading.Peek() != 0 {
		t.Fatalf("ActiveHeading in preview = %d, want 0", tab.ActiveHeading.Peek())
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

	// Chapter-02 is active, Chapter-01 is inactive.
	r1Inactive, ok1 := tt.Find("标签 Chapter-01.md")
	r2Active, ok2 := tt.Find("标签 Chapter-02.md")
	if !ok1 || !ok2 {
		t.Fatalf("expected both tab rects, got ok1=%v ok2=%v", ok1, ok2)
	}

	// Activate Chapter-01 -> bold toggles on both tabs; neither capsule width nor X position may change.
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

func TestSidebarSwitchHeaderAndEmptyNoticeExactOverlap(t *testing.T) {
	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })
	a.WorkspaceRoot.Set(t.TempDir())

	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	fSwitch, _ := tt.Find("切换侧栏视图")
	fTitle, _ := tt.Find("文件")
	fSearch, _ := tt.Find("搜索")
	fEmpty, okF := tt.Find("暂无文件")
	if !okF {
		t.Fatalf("expected 暂无文件 in empty Files view")
	}

	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatalf("click switch: %v", err)
	}
	tt.Frame()

	oSwitch, _ := tt.Find("切换侧栏视图")
	oTitle, _ := tt.Find("大纲")
	oSearch, _ := tt.Find("搜索")
	oEmpty, okO := tt.Find("暂无大纲")
	if !okO {
		t.Fatalf("expected 暂无大纲 in empty Outline view")
	}

	if fSwitch != oSwitch {
		t.Fatalf("switch button rect mismatch: files=%+v outline=%+v", fSwitch, oSwitch)
	}
	if fTitle != oTitle {
		t.Fatalf("header title rect mismatch: files=%+v outline=%+v", fTitle, oTitle)
	}
	if fSearch != oSearch {
		t.Fatalf("search button rect mismatch: files=%+v outline=%+v", fSearch, oSearch)
	}
	if fEmpty != oEmpty {
		t.Fatalf("empty notice rect mismatch: 暂无文件=%+v 暂无大纲=%+v", fEmpty, oEmpty)
	}
	assertNoReactiveIssues(t, tt)
}

func TestWelcomeStateHidesSidebarChromeAndCollapseIcon(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Intro.md")
	if err := os.WriteFile(file, []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	for _, hidden := range []string{"切换侧栏视图", "搜索", "文件", "大纲", "暂无文件", "暂无大纲", "切换侧边栏", "切换模式"} {
		if _, ok := tt.Find(hidden); ok {
			t.Fatalf("element %q must be hidden during welcome state", hidden)
		}
	}

	// Opening a file restores sidebar chrome and top-right collapse button.
	a.OpenFile(file)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && tt.HasText("Intro.md") })
	for _, visible := range []string{"切换侧栏视图", "搜索", "文件", "切换侧边栏", "切换模式"} {
		if _, ok := tt.Find(visible); !ok {
			t.Fatalf("element %q should appear after opening a file", visible)
		}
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

func TestEmptyViewSplitButtonsOnWindowsAndRecentFolders(t *testing.T) {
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

	// Filler prompt removed; non-unified platforms (Windows) show two independent buttons + recent folder paths.
	if tt.HasText("打开 Markdown 文件或文件夹开始阅读与编辑") {
		t.Fatalf("filler prompt should be removed")
	}
	if !tt.HasText("打开文件") || !tt.HasText("打开文件夹") || !tt.HasText("最近打开") || !tt.HasText(dir) {
		t.Fatalf("expected split open buttons and recent dir %q, got %q", dir, tt.Texts())
	}

	// Clicking a recent folder path opens that folder in the workspace sidebar and dismisses the welcome page.
	if err := tt.Click(dir); err != nil {
		t.Fatalf("click recent dir: %v", err)
	}
	waitApp(t, tt, func() bool { return tt.HasText("Chapter-01.md") })
	if tt.HasText("最近打开") || tt.HasText("MDX") {
		t.Fatalf("welcome page should be dismissed once a folder is opened, got %q", tt.Texts())
	}
	assertNoReactiveIssues(t, tt)

	// Verify both independent buttons directly invoke their respective dialogs.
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
	if !tt.HasText("MDX") || !tt.HasText("打开文件") || !tt.HasText("打开文件夹") {
		t.Fatalf("expected initial welcome page before opening any file, got %q", tt.Texts())
	}

	a.OpenFile(p1)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && tt.HasText("Chapter-02.md") })
	if _, ok := tt.Find("切换侧边栏"); !ok {
		t.Fatalf("expected collapse icon while a file is active")
	}

	// Collapse sidebar while viewing the file, then close the only open tab:
	// sidebar must re-expand, collapse icon must disappear, and welcome page MUST NOT reappear.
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
	if tt.HasText("MDX") || tt.HasText("最近打开") || tt.HasText("打开文件") || tt.HasText("打开文件夹") {
		t.Fatalf("welcome page must not reappear after closing all tabs, got %q", tt.Texts())
	}
	if !tt.HasText("CSAPP") || !tt.HasText("Chapter-01.md") || !tt.HasText("Chapter-02.md") {
		t.Fatalf("expected sidebar folder and sibling files to remain visible, got %q", tt.Texts())
	}
	assertNoReactiveIssues(t, tt)
}

type fakeUnifiedDialog struct {
	paths []string
}

func (d *fakeUnifiedDialog) OpenFiles(context.Context) ([]string, error) { return nil, nil }
func (d *fakeUnifiedDialog) OpenFolder(context.Context) (string, error)  { return "", nil }
func (d *fakeUnifiedDialog) ConfirmUnsaved(context.Context, []string) (app.ConfirmChoice, error) {
	return app.ChoiceCancel, nil
}
func (d *fakeUnifiedDialog) ConfirmOverwrite(context.Context, string) (app.ConfirmChoice, error) {
	return app.ChoiceCancel, nil
}
func (d *fakeUnifiedDialog) OpenAny(context.Context) ([]string, error) { return d.paths, nil }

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

	if !tt.HasText("打开") || tt.HasText("打开文件") || tt.HasText("打开文件夹") || tt.HasText("⌘O") {
		t.Fatalf("macOS welcome page should show single clean 打开 button only, got %q", tt.Texts())
	}

	// Click "打开" directly invokes OpenAny without showing a popover menu.
	if err := tt.Click("打开"); err != nil {
		t.Fatalf("click 打开: %v", err)
	}
	waitApp(t, tt, func() bool {
		return tt.HasText("Notes") && tt.HasText("Intro.md") && a.ActiveTab() != nil
	})
	assertNoReactiveIssues(t, tt)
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

	// Default is off; immersive toggle button sits immediately to the left of the mode toggle button.
	if a.ImmersiveMode.Peek() {
		t.Fatalf("expected ImmersiveMode=false by default")
	}
	immRect, okImm := tt.Find("切换沉浸模式")
	modeRect, okMode := tt.Find("切换模式")
	sideRect, okSide := tt.Find("切换侧边栏")
	if !okImm || !okMode || !okSide {
		t.Fatalf("expected top-right buttons, got imm=%v mode=%v side=%v", okImm, okMode, okSide)
	}
	if !(immRect.X < modeRect.X && modeRect.X < sideRect.X) {
		t.Fatalf("expected icon order [immersive, mode, sidebar], got X: %.1f, %.1f, %.1f", immRect.X, modeRect.X, sideRect.X)
	}

	// Click immersive icon -> hides tabs, all icons, and sidebar; shows toast reminder.
	if err := tt.Click("切换沉浸模式"); err != nil {
		t.Fatalf("click immersive toggle: %v", err)
	}
	tt.Frame()
	if !a.ImmersiveMode.Peek() {
		t.Fatalf("expected ImmersiveMode=true after clicking icon")
	}
	if !tt.HasText("已进入沉浸模式") {
		t.Fatalf("expected enter immersive toast, got %q", tt.Texts())
	}
	for _, hidden := range []string{"标签 doc.md", "切换模式", "切换侧边栏", "切换沉浸模式"} {
		if _, ok := tt.Find(hidden); ok {
			t.Fatalf("expected %q to be hidden in immersive mode", hidden)
		}
	}
	if tt.HasText("文件") || tt.HasText("大纲") {
		t.Fatalf("sidebar should be hidden in immersive mode: %q", tt.Texts())
	}

	// Move pointer into the article, then back to the top strip to reveal the exit-immersive icon.
	tt.MoveTo(ui.Point{X: 540, Y: 350})
	tt.Frame()
	tt.MoveTo(ui.Point{X: 540, Y: 20})
	tt.Frame()
	if _, ok := tt.Find("切换沉浸模式"); !ok {
		t.Fatalf("expected exit-immersive icon on top-bar hover")
	}
	if err := tt.Click("切换沉浸模式"); err != nil {
		t.Fatalf("click exit immersive: %v", err)
	}
	tt.Frame()
	if a.ImmersiveMode.Peek() {
		t.Fatalf("expected ImmersiveMode=false after clicking exit icon")
	}
	if !tt.HasText("已退出沉浸模式") {
		t.Fatalf("expected exit immersive toast, got %q", tt.Texts())
	}
	if _, ok := tt.Find("标签 doc.md"); !ok {
		t.Fatalf("expected tab capsule restored after exiting immersive mode")
	}
	if !tt.HasText("文件") {
		t.Fatalf("expected sidebar restored after exiting immersive mode")
	}

	// Collapse sidebar first, then toggle immersive mode via Cmd/Ctrl+Shift+Enter while editor is focused:
	// must NOT insert a newline into the document, and exiting must preserve SidebarOpen=false.
	a.ToggleSidebarOpen()
	tt.Frame()
	tt.MoveTo(ui.Point{X: 540, Y: 350})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if !a.ImmersiveMode.Peek() {
		t.Fatalf("expected Cmd/Ctrl+Shift+Enter to enter immersive mode")
	}
	if got := a.ActiveTab().Buffer.Snapshot().String(); got != initialText {
		t.Fatalf("shortcut modified document buffer: got %q, want %q", got, initialText)
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if a.ImmersiveMode.Peek() {
		t.Fatalf("expected Cmd/Ctrl+Shift+Enter to exit immersive mode")
	}
	if a.SidebarOpen.Peek() {
		t.Fatalf("expected prior SidebarOpen=false to be preserved after exiting immersive mode")
	}

	// Closing the last tab while in immersive mode must automatically exit immersive mode.
	a.ToggleImmersiveMode()
	tt.Frame()
	a.RequestCloseTab(a.ActiveTab().ID)
	waitApp(t, tt, func() bool { return a.ActiveTab() == nil && !a.ImmersiveMode.Peek() })
	assertNoReactiveIssues(t, tt)
}

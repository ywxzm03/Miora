package ui

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/media"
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

	// Live mode starts with line numbers disabled and no persistent mode labels.
	tab := a.ActiveTab()
	if a.ViewMode.Peek() != app.ModeLive {
		t.Fatalf("default mode = %v, want ModeLive", a.ViewMode.Peek())
	}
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
		for _, label := range []string{"切换沉浸模式", "切换模式", "切换侧边栏"} {
			if _, ok := tt.Find(label); ok != sample.visible {
				t.Fatalf("%q visible at %+v: got %v, want %v", label, sample.point, ok, sample.visible)
			}
		}
	}

	// Edit buffer, then click mode toggle icon -> Preview syncs edited text + shows transient toast.
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: len("# 异常"), Text: "# 标题"})
	a.SyncTabText(tab)
	if err := tt.Click("切换模式"); err != nil {
		t.Fatalf("click mode toggle: %v", err)
	}
	tt.Frame()
	if a.ViewMode.Peek() != app.ModePreview {
		t.Fatalf("expected ModePreview")
	}
	if tab.PreviewText.Peek() != "# 标题\n\n正文内容\n" {
		t.Fatalf("PreviewText = %q", tab.PreviewText.Peek())
	}
	if !tt.HasText("已切换至预览模式") {
		t.Fatalf("expected preview mode toast reminder, got %q", tt.Texts())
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

	// Switch to Preview mode and click first outline item -> updates ActiveHeading without panic.
	tt.MoveTo(ui.Point{X: 1040, Y: 20})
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

func TestPreviewScrollTracksOutlineHeading(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "outline.md")
	source := "# 第一节\n\n" +
		strings.Repeat("第一节正文。\n\n", 45) +
		"# 第二节\n\n" +
		strings.Repeat("第二节正文。\n\n", 45) +
		"# 第三节\n\n结束"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 3
	})
	tab := a.ActiveTab()

	tt.MoveTo(ui.Point{X: 120, Y: 40})
	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatal(err)
	}
	a.ToggleViewMode()
	tt.Frame()

	scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
	if !ok {
		t.Fatal("missing preview scroll view")
	}
	for range 40 {
		if heading, found := tt.AccessByRole(ui.RoleHeading, "第二节"); found && heading.Bounds.H > 0 {
			break
		}
		tab.PreviewScroll.ScrollTo(0, tab.PreviewScroll.Y()+120)
		tt.Frame()
	}
	heading, ok := tt.AccessByRole(ui.RoleHeading, "第二节")
	if !ok || heading.Bounds.H == 0 {
		t.Fatal("second heading did not become visible")
	}
	tab.PreviewScroll.ScrollTo(0, tab.PreviewScroll.Y()+heading.Bounds.Y-(scroll.Bounds.Y+20))
	tt.Frame()
	tt.Advance(32 * time.Millisecond)

	if got := tab.ActiveHeading.Peek(); got != 1 {
		t.Fatalf("ActiveHeading after scrolling to the second heading = %d, want 1", got)
	}
	selected, ok := tt.AccessByRole(ui.RoleButton, "第二节")
	if !ok || !selected.Selected {
		t.Fatalf("outline selection = %+v, found=%v, want 第二节 selected", selected, ok)
	}
	assertNoReactiveIssues(t, tt)
}

func TestPreviewOutlineClickScrollsSmoothly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "outline-smooth.md")
	source := "# 第一节\n\n" +
		strings.Repeat("第一节正文。\n\n", 45) +
		"## 第二节\n\n" +
		strings.Repeat("第二节正文。\n\n", 45) +
		"# 第三节\n\n# 第四节\n\n结束"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 4
	})
	tab := a.ActiveTab()

	tt.MoveTo(ui.Point{X: 120, Y: 40})
	if err := tt.Click("切换侧栏视图"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(workspaceMotion.Duration)
	a.ToggleViewMode()
	tt.Frame()

	scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
	if !ok {
		t.Fatal("missing preview scroll view")
	}
	first, ok := tt.AccessByRole(ui.RoleButton, "第一节")
	if !ok || !first.Selected {
		t.Fatal("first outline heading should be selected before clicking the second")
	}
	second, ok := tt.AccessByRole(ui.RoleButton, "第二节")
	if !ok {
		t.Fatal("missing second outline heading")
	}
	if err := tt.Click("第二节"); err != nil {
		t.Fatal(err)
	}
	if !tab.PreviewScroll.Scrolling() {
		t.Fatal("outline click jumped without a scrolling animation")
	}
	gapX := int(first.Bounds.X + first.Bounds.W - 24)
	gapY := int((first.Bounds.Y + first.Bounds.H + second.Bounds.Y) / 2)
	fill := lightPalette.SelectionBg
	pillColor := color.RGBA{R: fill.R, G: fill.G, B: fill.B, A: fill.A}
	pillCrossedGap := false
	for frame := range 30 {
		if selected, ok := tt.AccessByRole(ui.RoleButton, "第二节"); !ok || !selected.Selected {
			t.Fatalf("outline lost its selected destination at scroll offset %v", tab.PreviewScroll.Y())
		}
		if y := tab.PreviewScroll.Y(); frame == 4 && (y <= 0 || y >= tab.PreviewScroll.MaxY()) {
			t.Fatalf("mid-scroll position = %v, want between start and end", y)
		}
		img := tt.Image()
		pillPixels := 0
		for y := int(first.Bounds.Y); y < int(second.Bounds.Y+second.Bounds.H); y++ {
			if img.RGBAAt(gapX, y) == pillColor {
				pillPixels++
			}
		}
		if pillPixels < outlinePillHeight-2 || pillPixels > outlinePillHeight {
			t.Fatalf("frame %d: painted capsule height = %d, want one capsule", frame, pillPixels)
		}
		pillCrossedGap = pillCrossedGap || img.RGBAAt(gapX, gapY) == pillColor
		tt.Frame()
	}
	if !pillCrossedGap {
		t.Fatal("outline selection did not slide across the gap between rows")
	}
	heading, ok := tt.AccessByRole(ui.RoleHeading, "第二节")
	if !ok {
		t.Fatal("second heading missing after outline jump")
	}
	if math.Abs(float64(heading.Bounds.Y-scroll.Bounds.Y)) > 60 {
		t.Fatalf("second heading top = %v, scroll top = %v", heading.Bounds.Y, scroll.Bounds.Y)
	}
	if err := tt.Click("第四节"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if selected, ok := tt.AccessByRole(ui.RoleButton, "第四节"); !ok || !selected.Selected {
		t.Fatal("outline lost its selection after scrolling to the last heading")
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

func TestModeSwitchKeepsSelectedOutlineHeading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode-switch.md")
	paragraphs := strings.Repeat("正文段落。\n\n", 45)
	source := "# 第一节\n\n" + paragraphs + "- # 第二节\n\n" + paragraphs + "# 第三节\n\n# 第四节\n\n结尾"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 4
	})
	tab := a.ActiveTab()
	a.ToggleSidebarMode()
	tt.Advance(workspaceMotion.Duration)

	clickHeading := func(title string) {
		t.Helper()
		if err := tt.Click(title); err != nil {
			t.Fatal(err)
		}
		tt.Advance(outlineScrollMotion.Duration)
	}
	expectPreview := func(title string, ord int) {
		t.Helper()
		for i := 0; i < 3 && a.ViewMode.Peek() != app.ModePreview; i++ {
			a.ToggleViewMode()
		}
		heading, ok := tt.AccessByRole(ui.RoleHeading, title)
		if !ok || heading.Offscreen || tab.PreviewScroll.Scrolling() {
			t.Fatalf("%s should be visible in the first preview frame, got %+v", title, heading.Bounds)
		}
		if got := tab.ActiveHeading.Peek(); got != ord {
			t.Fatalf("preview selected heading = %d, want %d", got, ord)
		}
	}

	clickHeading("第二节")
	expectPreview("第二节", 1)
	clickHeading("第三节")
	a.ToggleViewMode()
	tt.Frame()
	line := tab.Outline.Peek().Items[2].SourceLine - 1
	if got := tab.Editor.CursorPos().Line; got != line {
		t.Fatalf("editor opened at line %d, want selected heading line %d", got, line)
	}
	caret, ok := tab.Editor.Rect(tab.Editor.Cursor())
	if !ok || caret.Y < 0 || float64(caret.Y+caret.H) > tab.Editor.ViewportHeight() {
		t.Fatalf("selected heading is outside the first editor frame: %+v", caret)
	}
	clickHeading("第四节")
	expectPreview("第四节", 3)
	a.ToggleViewMode()
	tt.Frame()
	clickHeading("第二节")
	expectPreview("第二节", 1)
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

	a.ToggleViewMode()
	tt.Frame()
	useShortcut(ui.KeyRight, "C.md")
	if _, ok := tt.AccessByRole(ui.RoleHeading, "标题C"); !ok {
		t.Fatal("preview did not show the selected tab")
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
	for y := 0; y < int(lightPalette.TopBarMinHeight); y++ {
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

func TestCodeBlockHighlightCopyAndDarkOSContrast(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "code.md")
	src := "```language-python\ndef fib(n: int) -> int:\n    return n\n```\n\n```\nplain text block\n```\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 1080, 720)
	// Simulate OS Dark Mode: explicit light CodeColors must keep dark ink visible on light code surface.
	tt.SetDark(true)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	tt.Frame()

	// Normalized language label strips "language-" prefix; unlabeled block shows "纯文本".
	if !tt.HasText("python") || tt.HasText("language-python") || !tt.HasText("纯文本") {
		t.Fatalf("expected normalized language labels, got texts=%q", tt.Texts())
	}

	// Copy icon must be hidden by default AND when hovering the code body (only top-right corner reveals it).
	if _, ok := tt.Find("复制代码"); ok {
		t.Fatalf("copy icon should be hidden before hovering top-right corner")
	}
	r, ok := tt.Find("plain text block")
	if !ok {
		t.Fatalf("plain code block text not found in %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: r.X + 10, Y: r.Y + 4})
	tt.Frame()
	if _, ok := tt.Find("复制代码"); ok {
		t.Fatalf("copy icon should stay hidden when hovering code body")
	}

	// Verify dark ink pixels exist inside the unlabeled code block even under OS Dark Mode.
	img := tt.Image()
	darkPixels := 0
	x0, y0 := max(0, int(r.X)), max(0, int(r.Y))
	x1, y1 := min(img.Bounds().Max.X, int(r.X+r.W)), min(img.Bounds().Max.Y, int(r.Y+r.H))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 120 && c.G < 120 && c.B < 120 {
				darkPixels++
			}
		}
	}
	if darkPixels < 20 {
		t.Fatalf("expected dark readable code text under OS dark mode, got only %d dark pixels in %+v", darkPixels, r)
	}

	// Hover top-right corner of the first code block -> copy icon appears and copies code on click.
	corner, ok := tt.Find("代码块右上角")
	if !ok {
		t.Fatalf("top-right hover zone not found")
	}
	tt.MoveTo(ui.Point{X: corner.X + corner.W/2, Y: corner.Y + corner.H/2})
	tt.Frame()
	if _, ok := tt.Find("复制代码"); !ok {
		t.Fatalf("expected copy icon visible when hovering top-right corner")
	}
	if err := tt.Click("复制代码"); err != nil {
		t.Fatalf("click copy code: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "def fib(n: int) -> int:\n    return n\n" {
		t.Fatalf("clipboard = %q", got)
	}

	// Switch language of the first code block from python -> rust directly in Preview mode.
	if err := tt.Click("切换代码块语言"); err != nil {
		t.Fatalf("click language selector: %v", err)
	}
	tt.Frame()
	if err := tt.Click("选择语言 rust"); err != nil {
		t.Fatalf("select rust language: %v", err)
	}
	tt.Frame()

	tab := a.ActiveTab()
	wantSrc := "```rust\ndef fib(n: int) -> int:\n    return n\n```\n\n```\nplain text block\n```\n"
	if got := tab.Editor.Buffer.Snapshot().String(); got != wantSrc {
		t.Fatalf("source after language switch = %q, want %q", got, wantSrc)
	}
	if !tab.Dirty.Peek() {
		t.Fatalf("expected tab.Dirty=true after switching code block language")
	}
	if !tt.HasText("rust") {
		t.Fatalf("expected updated language label 'rust' in preview, got texts=%q", tt.Texts())
	}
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

func TestMarkdownLocalRemoteAndHTMLImageRendering(t *testing.T) {
	dir := t.TempDir()
	pngBytes := makeTestPNGBytes(t, 160, 80, color.RGBA{96, 165, 250, 255})
	remotePNG := makeTestPNGBytes(t, 140, 70, color.RGBA{52, 211, 153, 255})
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="32"><rect width="100" height="32" rx="6" fill="#3B82F6"/></svg>`)
	webpBytes, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "local.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logo.svg"), svgBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.webp"), webpBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.png"), []byte("corrupt-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "img 1.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	var flakyReady atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/remote.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(remotePNG)
		case "/badge":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(svgBytes)
		case "/flaky.png":
			if !flakyReady.Load() {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(remotePNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	md := fmt.Sprintf(`# Images

![local png](local.png)

![local webp](pic.webp)

![encoded space](sub%%20dir/img%%201.png)

![file url](file://%s)

[![linked badge](logo.svg)](https://example.com)

<img src="local.png" style="zoom:50%%;" alt="zoomed html" />

![remote png](%s/remote.png)

![remote svg](%s/badge)

![flaky remote](%s/flaky.png)

![corrupt local](corrupt.png)
`, filepath.ToSlash(filepath.Join(dir, "local.png")), srv.URL, srv.URL, srv.URL)

	docPath := filepath.Join(dir, "images.md")
	if err := os.WriteFile(docPath, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	loader := media.NewLoader(media.Options{DisableDiskCache: true})
	tt := ui.NewTester(newViewWithMedia(a, loader), 1080, 1400)
	a.OpenFile(docPath)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()

	// Wait for all valid local & remote images to finish loading and corrupt/flaky ones to fail gracefully.
	waitApp(t, tt, func() bool {
		for _, label := range []string{"local png", "local webp", "encoded space", "file url", "zoomed html", "remote png", "remote svg"} {
			if _, ok := tt.Find(label); !ok {
				return false
			}
		}
		return tt.HasText("图片加载失败 · corrupt local") && tt.HasText("图片加载失败 · flaky remote")
	})

	// Typora zoom:50% on 160x80 image must scale to 80x40.
	zr, ok := tt.Find("zoomed html")
	if !ok || zr.W < 78 || zr.W > 82 || zr.H < 38 || zr.H > 42 {
		t.Fatalf("zoomed html bounds = %+v (ok=%v), want ~80x40", zr, ok)
	}

	// Clicking the linked badge opens its target URL.
	if err := tt.Click("linked badge"); err != nil {
		t.Fatalf("click linked badge: %v", err)
	}
	tt.Frame()
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com" {
		t.Fatalf("OpenedURLs = %v, want [https://example.com]", got)
	}

	// Retry failed remote image after server recovers.
	flakyReady.Store(true)
	if err := tt.Click("重试加载图片"); err != nil {
		t.Fatalf("click retry remote image: %v", err)
	}
	waitApp(t, tt, func() bool {
		_, ok := tt.Find("flaky remote")
		return ok && !tt.HasText("图片加载失败 · flaky remote")
	})

	assertNoReactiveIssues(t, tt)
}

func TestMarkdownBoldContrastAndBoldInlineCode(t *testing.T) {
	th := markdownTheme()
	if th.Text == th.Strong {
		t.Fatalf("expected body text color (%v) to differ from strong color (%v)", th.Text, th.Strong)
	}
	if th.StrongWeight < s.Bold {
		t.Fatalf("StrongWeight = %v, want >= Bold (%v)", th.StrongWeight, s.Bold)
	}

	dir := t.TempDir()
	docPath := filepath.Join(dir, "bold.md")
	src := "`test`\n\n**`test`**\n\nfoo**`test`**bar\n\nGCC**`gcc -E`**命令\n"
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 900, 640)
	a.OpenFile(docPath)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	tt.Frame()

	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "**") {
			t.Fatalf("unexpected literal ** in preview text: %q", txt)
		}
	}
	if !tt.HasText("footestbar") || !tt.HasText("GCCgcc -E命令") {
		t.Fatalf("expected adjacent bold inline code text in preview, got %q", tt.Texts())
	}

	plainRect, ok1 := tt.Find("test")
	if !ok1 {
		t.Fatalf("plain code rect not found in %q", tt.Texts())
	}
	img := tt.Image()
	darkIn := func(r ui.Rect) int {
		n := 0
		x0, y0 := max(0, int(r.X)), max(0, int(r.Y))
		x1, y1 := min(img.Bounds().Max.X, int(r.X+r.W)), min(img.Bounds().Max.Y, int(r.Y+r.H))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				if c.R < 140 && c.G < 140 && c.B < 140 {
					n++
				}
			}
		}
		return n
	}

	boldRect := plainRect
	boldRect.Y = plainRect.Y + plainRect.H + 10
	boldRect.H = plainRect.H + 12
	if darkIn(boldRect) <= darkIn(plainRect) {
		t.Fatalf("expected **`test`** (%d dark px) to render heavier than `test` (%d dark px)", darkIn(boldRect), darkIn(plainRect))
	}
	assertNoReactiveIssues(t, tt)
}

func TestMarkdownCustomListBulletsAlignmentAndSpacing(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "lists.md")
	src := "- 预处理\n- 编译阶段\n  - 嵌套二级\n    - 嵌套三级\n\n" +
		"1. 单数项一\n2. 单数项二\n\n" +
		"---\n\n" +
		"1. 第一项\n2. 第二项\n3. 第三项\n4. 第四项\n5. 第五项\n6. 第六项\n7. 第七项\n8. 第八项\n9. 第九项\n10. 第十项\n\n" +
		"---\n\n" +
		"99. 九十九项\n100. 第一百项\n\n" +
		"- 含代码块\n\n  ```python\n  x = 1\n  ```\n"
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 980, 1100)
	a.OpenFile(docPath)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	a.ToggleSidebarOpen()
	tt.Frame()

	// Enlarged vector bullet dot at depth 0 plus nested level markers.
	dot, ok := tt.Find("无序列表圆点")
	if !ok {
		t.Fatalf("unordered bullet dot not found")
	}
	if dot.W < 7 || dot.H < 7 {
		t.Fatalf("expected enlarged bullet >= 7pt, got %.1fx%.1f", dot.W, dot.H)
	}
	if _, ok := tt.Find("无序列表空心圆点"); !ok {
		t.Fatalf("nested hollow bullet dot not found")
	}
	if _, ok := tt.Find("无序列表方块点"); !ok {
		t.Fatalf("deep nested square bullet not found")
	}

	// Slightly tightened spacing between consecutive unordered list items.
	u1, ok1 := tt.Find("预处理")
	u2, ok2 := tt.Find("编译阶段")
	if !ok1 || !ok2 {
		t.Fatalf("unordered list items not found in %q", tt.Texts())
	}
	if gap := u2.Y - (u1.Y + u1.H); gap < 1 || gap > 5 {
		t.Fatalf("unordered list item gap = %.2f, want ~3.3pt (1..5)", gap)
	}

	// Ordered list numbers are left-aligned and shift the entire list's text right
	// by one exact digit width each time the maximum number gains a digit (9 -> 10 -> 100).
	n1, ok1 := tt.Find("1.")
	n10, ok2 := tt.Find("10.")
	oneDigitItem, ok3 := tt.Find("单数项一")
	twoDigitFirst, ok4 := tt.Find("第一项")
	twoDigitTenth, ok5 := tt.Find("第十项")
	threeDigitItem, ok6 := tt.Find("第一百项")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
		t.Fatalf("ordered list markers/items not found in %q", tt.Texts())
	}
	if diff := n1.X - n10.X; diff < -0.5 || diff > 0.5 {
		t.Fatalf("ordered list markers not left-aligned: 1.X=%.2f, 10.X=%.2f", n1.X, n10.X)
	}
	if diff := twoDigitFirst.X - twoDigitTenth.X; diff < -0.5 || diff > 0.5 {
		t.Fatalf("items inside 2-digit list should align vertically: item1.X=%.2f, item10.X=%.2f", twoDigitFirst.X, twoDigitTenth.X)
	}
	shift1to2 := twoDigitFirst.X - oneDigitItem.X
	shift2to3 := threeDigitItem.X - twoDigitFirst.X
	if shift1to2 < 6 || shift1to2 > 13 {
		t.Fatalf("1-digit -> 2-digit text shift = %.2f, want ~1 digit width (6..13)", shift1to2)
	}
	if diff := shift2to3 - shift1to2; diff < -1 || diff > 1 {
		t.Fatalf("expected uniform per-digit shift: 1->2=%.2f, 2->3=%.2f", shift1to2, shift2to3)
	}

	// Code block nested inside a list item still edits the exact source fence line.
	if err := tt.Click("切换代码块语言"); err != nil {
		t.Fatalf("click nested code language selector: %v", err)
	}
	tt.Frame()
	if err := tt.Click("选择语言 go"); err != nil {
		t.Fatalf("select go for nested code block: %v", err)
	}
	tt.Frame()
	gotSrc := a.ActiveTab().Editor.Buffer.Snapshot().String()
	if !strings.Contains(gotSrc, "  ```go\n  x = 1\n  ```") {
		t.Fatalf("nested code block fence not updated in source:\n%s", gotSrc)
	}
	assertNoReactiveIssues(t, tt)
}

func TestEditModeDarkBlueHighlightsAndURLCmdHover(t *testing.T) {
	// Even when the OS theme is dark, editor Markdown highlights must stay explicit dark blue (no light blue).
	darkBase := &ui.Theme{Dark: true}
	th := editorTheme(darkBase)
	for _, k := range []editor.TokenKind{
		editor.TokenHeading, editor.TokenCode, editor.TokenLink, editor.TokenString,
		editor.TokenProperty, editor.TokenConstant, editor.TokenNumber, editor.TokenAttribute, editor.TokenEscape,
	} {
		if th.Tokens[k].Color != editorDarkBlue {
			t.Fatalf("token %v color = %v, want dark blue %v", k, th.Tokens[k].Color, editorDarkBlue)
		}
	}
	if th.Tokens[editor.TokenVariable].Color != editorURLColor || th.Tokens[editor.TokenInvalid].Color != editorURLHoverColor {
		t.Fatalf("unexpected URL token colors: default=%v hover=%v", th.Tokens[editor.TokenVariable].Color, th.Tokens[editor.TokenInvalid].Color)
	}

	dir := t.TempDir()
	docPath := filepath.Join(dir, "edit.md")
	src := "# Heading\n\nLink [site](https://mygo.run/docs) and ![img](https://cdn.example.com/a.png)\n"
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	a.ViewMode.Set(app.ModeEdit)
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 920, 420)
	tt.SetDark(true)
	a.OpenFile(docPath)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleSidebarOpen()
	tt.Frame()

	ed := a.ActiveTab().Editor
	edBox, ok := tt.Find("Code editor")
	if !ok {
		t.Fatalf("editor box not found")
	}
	urlOff := strings.Index(src, "https://mygo.run/docs")
	urlStart, ok1 := ed.Rect(urlOff)
	urlEnd, ok2 := ed.Rect(urlOff + len("https://mygo.run/docs"))
	if !ok1 || !ok2 {
		t.Fatalf("failed to locate URL rect in editor")
	}
	urlBox := ui.Rect{
		X: edBox.X + urlStart.X,
		Y: edBox.Y + urlStart.Y,
		W: urlEnd.X - urlStart.X,
		H: urlStart.H,
	}

	countColor := func(r ui.Rect, match func(c color.RGBA) bool) int {
		img := tt.Image()
		n := 0
		x0, y0 := max(0, int(r.X)), max(0, int(r.Y))
		x1, y1 := min(img.Bounds().Max.X, int(r.X+r.W)), min(img.Bounds().Max.Y, int(r.Y+r.H))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if match(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	isBlack := func(c color.RGBA) bool { return c.R < 40 && c.G < 40 && c.B < 40 }
	isLightBlue := func(c color.RGBA) bool { return c.B > 210 && c.G > 120 && c.R < 110 }

	// Default state: URL has black text and a black underline, with zero light-blue pixels.
	underlineBox := ui.Rect{X: urlBox.X, Y: urlBox.Y + urlBox.H - 4, W: urlBox.W, H: 4}
	if n := countColor(underlineBox, isBlack); n < 40 {
		t.Fatalf("expected black underline under URL, got %d black pixels", n)
	}
	if n := countColor(urlBox, isLightBlue); n != 0 {
		t.Fatalf("expected 0 light-blue pixels on default URL, got %d", n)
	}

	// Cmd + hover turns the URL text and underline to light blue.
	hoverPt := ui.Point{X: urlBox.X + urlBox.W/2, Y: urlBox.Y + urlBox.H/2}
	tt.HoldModifiers(ui.Cmd)
	tt.MoveTo(hoverPt)
	tt.Frame()
	tt.Frame()
	if n := countColor(urlBox, isLightBlue); n < 60 {
		t.Fatalf("expected light-blue pixels on Cmd+hovered URL, got %d", n)
	}
	if n := countColor(underlineBox, isLightBlue); n < 40 {
		t.Fatalf("expected light-blue underline on Cmd+hovered URL, got %d", n)
	}

	// Cmd + click opens the URL cleanly.
	tt.ClickAt(hoverPt)
	tt.Frame()
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://mygo.run/docs" {
		t.Fatalf("OpenedURLs after Cmd+click = %v, want [https://mygo.run/docs]", got)
	}

	// Releasing Cmd restores black text + black underline.
	tt.HoldModifiers(0)
	tt.Frame()
	tt.Frame()
	if n := countColor(urlBox, isLightBlue); n != 0 {
		t.Fatalf("expected light-blue hover to clear after releasing Cmd, got %d px", n)
	}
	if n := countColor(underlineBox, isBlack); n < 40 {
		t.Fatalf("expected black underline restored after releasing Cmd, got %d px", n)
	}
	assertNoReactiveIssues(t, tt)
}

func TestPreviewExtensionsAlertsFrontmatterFootnotesMathMermaidAndHTML(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "extended.md")
	content := strings.Join([]string{
		"---",
		"title: MDX 扩展渲染",
		"author: tester",
		"---",
		"",
		"<!-- top hidden comment -->",
		"",
		"# 扩展能力测试",
		"",
		"> [!NOTE]",
		"> 这是一条 Note 提示框。",
		"",
		"> [!WARNING]",
		"> 这是一条 Warning 警告框。",
		"",
		"正文中包含脚注[^1]、行内公式 $E = mc^2$、<!-- inline hidden -->",
		`<span style="color: #E11D48">红色文字</span> 和 <a href="https://example.com/inline">行内链接</a>。`,
		"",
		"$$",
		`\frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`,
		"$$",
		"",
		"```mermaid",
		"graph LR",
		"  A[输入] --> B{校验}",
		"  B -->|通过| C([完成])",
		"```",
		"",
		"<details>",
		"<summary>点击展开详情</summary>",
		"",
		"隐藏详情中的 **加粗内容**。",
		"",
		"</details>",
		"",
		"<table>",
		"  <thead>",
		`    <tr><th rowspan="2">模块</th><th colspan="2" align="center">指标</th></tr>`,
		"    <tr><th>项A</th><th>项B</th></tr>",
		"  </thead>",
		"  <tbody>",
		`    <tr><td><span style="color: #16A34A">核心</span></td><td>10</td><td>20</td></tr>`,
		"  </tbody>",
		"</table>",
		"",
		"| 列1 | 列2 |",
		"| --- | --- |",
		`| <span style="color: #2563EB">GFM蓝字</span> | <a href="https://example.com/tbl">表内链接</a> |`,
		"",
		"[^1]: 这是第一条脚注内容。",
	}, "\n")
	if err := os.WriteFile(mdPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(newViewWithMedia(a, media.NewLoader(media.Options{DisableDiskCache: true})), 1100, 1500)
	tt.SetDark(true)
	a.OpenFile(mdPath)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleSidebarOpen()
	a.ToggleViewMode()
	tt.Frame()
	tt.Frame()

	// 1. YAML Front Matter: rendered as collapsible group, collapsed by default, expands on click.
	if !tt.HasText("YAML Front Matter") {
		t.Fatalf("expected YAML Front Matter toggle to render")
	}
	if info, ok := tt.AccessByRole(ui.RoleDisclosure, "YAML Front Matter"); !ok || !info.Focusable || info.Expanded {
		t.Fatalf("expected collapsed front matter button, got %+v", info)
	}
	if tt.HasText("title: MDX 扩展渲染") {
		t.Fatalf("front matter body should be collapsed by default")
	}
	if err := tt.Click("YAML Front Matter"); err != nil {
		t.Fatalf("click YAML Front Matter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("title: MDX 扩展渲染") {
		t.Fatalf("expected front matter body after clicking toggle")
	}
	if info, ok := tt.AccessByRole(ui.RoleDisclosure, "YAML Front Matter"); !ok || !info.Expanded {
		t.Fatalf("expected expanded front matter button, got %+v", info)
	}

	// 2. GFM Alerts: Note and Warning titles rendered without literal [!NOTE] marker.
	if !tt.HasText("Note") || !tt.HasText("Warning") {
		t.Fatalf("expected GFM Note and Warning alert titles")
	}
	if tt.HasText("[!NOTE]") {
		t.Fatalf("raw [!NOTE] marker should not remain visible")
	}

	// 3. HTML comments completely hidden.
	if tt.HasText("top hidden comment") || tt.HasText("inline hidden") {
		t.Fatalf("HTML comments should be hidden in preview")
	}

	// 4. Footnote definition rendered and numbered.
	if !tt.HasText("这是第一条脚注内容。") {
		t.Fatalf("expected footnote definition text to render")
	}

	// 5. Display math and Mermaid rendered as visual elements with non-zero bounds.
	if r, ok := tt.Find("数学公式"); !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("expected display math element with non-zero bounds, ok=%v rect=%+v", ok, r)
	}
	if info, ok := tt.AccessByRole(ui.RoleImage, "Mermaid 图表"); !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("expected rendered Mermaid image, got %+v", info)
	}

	// 6. <details> collapsed by default and expands on click to reveal Markdown body.
	if tt.HasText("加粗内容") {
		t.Fatalf("<details> body should be hidden while collapsed")
	}
	if err := tt.Click("点击展开详情"); err != nil {
		t.Fatalf("click details summary: %v", err)
	}
	tt.Frame()
	if !tt.HasText("加粗内容") {
		t.Fatalf("expected <details> body to appear after clicking summary")
	}

	// 7. HTML <table> and GFM table with colored <span> and inline <a> render cleanly.
	for _, want := range []string{"模块", "指标", "项A", "项B", "核心", "10", "20", "GFM蓝字", "表内链接"} {
		if !tt.HasText(want) {
			t.Fatalf("expected table cell %q to render", want)
		}
	}

	// 8. Colored <span> actually draws red pixels (#E11D48) and inline <a> opens its href on click.
	if !tt.HasText("红色文字") {
		t.Fatalf("expected colored span text to render")
	}
	img := tt.Image()
	redPixels := 0
	for y := 0; y < img.Bounds().Max.Y; y++ {
		for x := 0; x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 190 && c.G < 80 && c.B < 110 {
				redPixels++
			}
		}
	}
	if redPixels < 20 {
		t.Fatalf("expected red pixels from colored <span>, got %d", redPixels)
	}

	if err := tt.Click("行内链接"); err != nil {
		t.Fatalf("click inline <a>: %v", err)
	}
	tt.Frame()
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/inline" {
		t.Fatalf("expected clicking inline <a> to open https://example.com/inline, got %v", got)
	}

	assertNoReactiveIssues(t, tt)
}

func TestPreviewFootnoteReferencesInListAndRichTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "footnotes.md")
	src := "+++\ntitle = \"Footnotes\"\n+++\n\n" +
		"- 列表脚注[^list]\n\n" +
		"| 表头 |\n| --- |\n| <span style=\"color: red\">表格脚注</span>[^table] |\n\n" +
		strings.Repeat("用于隔开引用与脚注的段落。\n\n", 30) +
		"[^list]: 列表脚注定义\n[^table]: 表格脚注定义\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1000, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	tt.Frame()

	if !tt.HasText("TOML Front Matter") {
		t.Fatal("expected TOML front matter")
	}
	for _, label := range []string{"[1]", "[2]"} {
		if _, ok := tt.AccessByRole(ui.RoleLink, label); !ok {
			t.Errorf("expected clickable footnote %s, texts=%q", label, tt.Texts()[:min(20, len(tt.Texts()))])
		}
	}
	if t.Failed() {
		return
	}
	if err := tt.Click("[2]"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool {
		return a.ActiveTab().PreviewScroll.Y() > 0
	})
	assertNoReactiveIssues(t, tt)
}

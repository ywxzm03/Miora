package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

func openTestTabs(t *testing.T, a *app.App, tt *ui.Tester, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for i, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.OpenFile(p)
		want := i + 1
		waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == want })
	}
	tt.Advance(300 * time.Millisecond)
}

func tabTitles(a *app.App) []string {
	tabs := a.Tabs.Peek()
	out := make([]string, len(tabs))
	for i, tab := range tabs {
		out[i] = tab.Title
	}
	return out
}

func TestTabDragReordersActivatesAndSettlesWithSpring(t *testing.T) {
	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	openTestTabs(t, a, tt, "a.md", "middle-note.md", "very-long-chapter-name.md")
	// 先激活第一个标签，验证拖起非激活标签时顺带激活它
	if err := tt.Click("标签 a.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ActiveTab().Title != "a.md" {
		t.Fatalf("active tab = %q, want a.md", a.ActiveTab().Title)
	}

	firstRect, ok1 := tt.Find("标签 a.md")
	lastRect, ok3 := tt.Find("标签 very-long-chapter-name.md")
	if !ok1 || !ok3 {
		t.Fatalf("missing tab bounds ok1=%v ok3=%v", ok1, ok3)
	}

	start := lastRect.Center()
	tt.PressButton(start, 0, 1)
	// 微小移动未达死区，不触发拖动也不激活
	tt.MoveTo(ui.Point{X: start.X - 3, Y: start.Y})
	if a.ActiveTab().Title != "a.md" {
		t.Fatalf("sub-threshold move should not activate dragged tab, got %q", a.ActiveTab().Title)
	}

	// 越过死区起拖即激活，且不误触窗口拖动
	tt.MoveTo(ui.Point{X: start.X - 10, Y: start.Y})
	if a.ActiveTab().Title != "very-long-chapter-name.md" {
		t.Fatalf("starting drag should activate tab, got %q", a.ActiveTab().Title)
	}

	// 一路拖到第一个标签左侧位置完成跨多个非等宽标签换位
	dropAt := ui.Point{X: firstRect.X + 8, Y: start.Y + 40}
	tt.MoveTo(dropAt)
	wantOrder := []string{"very-long-chapter-name.md", "a.md", "middle-note.md"}
	if got := tabTitles(a); !slices.Equal(got, wantOrder) {
		t.Fatalf("tab order during drag = %v, want %v", got, wantOrder)
	}
	if tt.WindowDrags() != 0 {
		t.Fatalf("tab drag triggered window drag %d times", tt.WindowDrags())
	}

	// 松手应启动弹性回弹动画，最终平稳落位且顺序保持一致
	tt.ReleaseButton(dropAt, 0)
	if !tt.Animating() {
		t.Fatal("releasing a dragged tab should animate back into its slot with spring")
	}
	tt.Advance(450 * time.Millisecond)
	if got := tabTitles(a); !slices.Equal(got, wantOrder) {
		t.Fatalf("tab order after release = %v, want %v", got, wantOrder)
	}

	// 快捷键切相邻标签按新顺序生效
	tt.Key(ui.Cmd|ui.Alt, ui.KeyRight)
	if a.ActiveTab().Title != "a.md" {
		t.Fatalf("next tab after reorder = %q, want a.md", a.ActiveTab().Title)
	}

	assertNoReactiveIssues(t, tt)
}

func TestTabDragRubberClampAndCloseButtonIsolation(t *testing.T) {
	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)

	openTestTabs(t, a, tt, "first.md", "second.md")

	// 1. 将首标签大幅拉出左边界时，位移被橡皮筋阻尼限制在轨道附近，不会拖出窗口
	firstRect, ok := tt.Find("标签 first.md")
	if !ok {
		t.Fatal("first.md tab not found")
	}
	tt.PressButton(firstRect.Center(), 0, 1)
	tt.MoveTo(ui.Point{X: firstRect.Center().X - 240, Y: firstRect.Center().Y + 80})
	pulledRect, ok := tt.Find("标签 first.md")
	if !ok {
		t.Fatal("first.md tab missing while pulled")
	}
	deltaX := firstRect.X - pulledRect.X
	if deltaX <= 0 || deltaX > tabDragRubberLimit+0.5 {
		t.Fatalf("left boundary rubber offset = %.2f, want in (0, %.1f]", deltaX, tabDragRubberLimit)
	}
	if pulledRect.Y != firstRect.Y {
		t.Fatalf("tab Y moved from %.1f to %.1f; vertical axis must stay locked", firstRect.Y, pulledRect.Y)
	}
	tt.ReleaseButton(ui.Point{X: firstRect.Center().X - 240, Y: firstRect.Center().Y + 80}, 0)
	tt.Advance(450 * time.Millisecond)
	settledRect, _ := tt.Find("标签 first.md")
	if settledRect.X < firstRect.X-0.5 || settledRect.X > firstRect.X+0.5 {
		t.Fatalf("tab did not spring back to origin: got %.2f, want %.2f", settledRect.X, firstRect.X)
	}

	// 2. 在关闭按钮上按下并拖动不应触发标签拖拽
	closeRect, ok := tt.Find("关闭 second.md")
	if !ok {
		t.Fatal("close button not found")
	}
	tt.PressButton(closeRect.Center(), 0, 1)
	tt.MoveTo(ui.Point{X: firstRect.X + 4, Y: closeRect.Center().Y})
	tt.ReleaseButton(ui.Point{X: firstRect.X + 4, Y: closeRect.Center().Y}, 0)
	tt.Advance(300 * time.Millisecond)
	if got := tabTitles(a); !slices.Equal(got, []string{"first.md", "second.md"}) {
		t.Fatalf("dragging from close button reordered tabs: %v", got)
	}

	assertNoReactiveIssues(t, tt)
}

func TestTabStripScrollSeparatedFromDragAndAutoScrollsAtEdge(t *testing.T) {
	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 760, 560)
	t.Cleanup(tt.Close)

	names := []string{
		"chapter-01.md", "chapter-02.md", "chapter-03.md",
		"chapter-04.md", "chapter-05.md", "chapter-06.md", "chapter-07.md",
	}
	openTestTabs(t, a, tt, names...)

	tabListRect, ok := tt.Find("标签 chapter-01.md")
	if !ok {
		t.Fatal("first tab not found")
	}
	stripPoint := ui.Point{X: tabListRect.X + 80, Y: tabListRect.Center().Y}
	beforeX := tabListRect.X

	// 1. 鼠标纯垂直滚轮在标签条上自动转为横向滚动，不改变标签顺序
	tt.Wheel(stripPoint, 0, 120, false, 0)
	tt.Advance(220 * time.Millisecond)
	afterWheelRect, _ := tt.Find("标签 chapter-01.md")
	if afterWheelRect.X >= beforeX {
		t.Fatalf("vertical wheel should scroll tab strip horizontally: X %.1f -> %.1f", beforeX, afterWheelRect.X)
	}
	if !slices.Equal(tabTitles(a), names) {
		t.Fatalf("scrolling changed tab order: %v", tabTitles(a))
	}

	// 2. 触控板双指横向滑动滚回最左端，同样不改变顺序
	tt.Wheel(stripPoint, -240, 0, true, 0)
	tt.Advance(220 * time.Millisecond)
	backRect, _ := tt.Find("标签 chapter-01.md")
	if backRect.X <= afterWheelRect.X {
		t.Fatalf("horizontal touchpad scroll should return strip left: X %.1f -> %.1f", afterWheelRect.X, backRect.X)
	}

	// 3. 左键拖起第 1 个标签贴近标签条右边缘，触发边缘自动滚屏并换到靠后位置
	firstNow, _ := tt.Find("标签 chapter-01.md")
	listNode, ok := tt.AccessByRole(ui.RoleTabList, "")
	if !ok {
		t.Fatal("tab list role not found")
	}
	rightEdge := ui.Point{X: listNode.Bounds.X + listNode.Bounds.W - 8, Y: firstNow.Center().Y}
	tt.PressButton(firstNow.Center(), 0, 1)
	tt.MoveTo(rightEdge)
	for range 25 {
		tt.Advance(20 * time.Millisecond)
	}
	tt.ReleaseButton(rightEdge, 0)
	tt.Advance(450 * time.Millisecond)

	order := tabTitles(a)
	idx := slices.Index(order, "chapter-01.md")
	if idx < 3 {
		t.Fatalf("edge auto-scroll drag moved chapter-01.md only to index %d (order=%v), want >= 3", idx, order)
	}

	assertNoReactiveIssues(t, tt)
}

func TestMacTabTopInset(t *testing.T) {
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(ui.TitleBar{Left: 78, Height: 66, Bottom: 34})
	openTestTabs(t, a, tt, "note.md")
	tab, ok := tt.AccessByRole(ui.RoleTab, "标签 note.md")
	if !ok || tab.Bounds.Y != 32 {
		t.Fatalf("expected tab at 32px, got %+v", tab.Bounds)
	}
}

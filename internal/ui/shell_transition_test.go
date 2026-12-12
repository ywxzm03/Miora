package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestWorkspaceTransitionsKeepReaderMounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transitions.md")
	source := "# 标题\n\n" + strings.Repeat("正文段落\n\n", 65)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 880, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleViewMode()
	tt.Frame()
	tab := a.ActiveTab()
	tab.PreviewScroll.ScrollTo(0, 380)
	tt.Frame()
	scrollY := tab.PreviewScroll.Y()
	if scrollY == 0 {
		t.Fatal("preview did not scroll")
	}

	body := func() ui.Rect {
		t.Helper()
		bounds, ok := tt.Find("正文段落")
		if !ok {
			t.Fatal("missing preview paragraph")
		}
		if got := tab.PreviewScroll.Y(); got != scrollY {
			t.Fatalf("scroll offset after layout change = %g, want %g", got, scrollY)
		}
		return bounds
	}
	before := body().X
	divider := a.SidebarWidth.Peek()
	tt.Drag(ui.Point{X: divider, Y: 340}, ui.Point{X: divider + 50, Y: 340})
	if x := body().X; x != before+50 {
		t.Fatalf("paragraph position after dragging divider = %g, want %g", x, before+50)
	}
	openX := body().X
	closedX := openX - a.SidebarWidth.Peek()
	checkTransition := func(toggle func(), endX float32) {
		t.Helper()
		startX := body().X
		toggle()
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		if x := body().X; x <= min(startX, endX) || x >= max(startX, endX) {
			t.Fatalf("paragraph position during transition = %g, want between %g and %g", x, startX, endX)
		}
		tt.Advance(300 * time.Millisecond)
		if x := body().X; x != endX {
			t.Fatalf("paragraph position after transition = %g, want %g", x, endX)
		}
	}
	checkTransition(a.ToggleSidebarOpen, closedX)
	checkTransition(a.ToggleSidebarOpen, openX)
	checkTransition(a.ToggleImmersiveMode, closedX)
	checkTransition(a.ToggleImmersiveMode, openX)

	a.ToggleSidebarOpen()
	tt.Advance(350 * time.Millisecond)
	normalY := body().Y
	viewportY := func() float32 {
		t.Helper()
		viewport, ok := tt.AccessByRole(ui.RoleScroll, "")
		if !ok {
			t.Fatal("missing preview viewport")
		}
		return viewport.Bounds.Y
	}
	normalViewportY := viewportY()
	a.ToggleImmersiveMode()
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	midViewportY := viewportY()
	tt.Advance(300 * time.Millisecond)
	if endViewportY := viewportY(); !(endViewportY < midViewportY && midViewportY < normalViewportY) {
		t.Fatalf("title bar with sidebar closed: start=%g mid=%g end=%g",
			normalViewportY, midViewportY, endViewportY)
	}

	tt.SetReduceMotion(true)
	a.ToggleImmersiveMode()
	a.ToggleSidebarOpen()
	tt.Frame()
	if bounds := body(); bounds.X != openX || bounds.Y != normalY {
		t.Fatalf("layout with reduced motion = %+v, want X=%g Y=%g", bounds, openX, normalY)
	}
	assertNoReactiveIssues(t, tt)
}

func TestImmersiveModeExpandsReaderLineWidth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "width.md")
	source := "# 标题\n\n" + strings.Repeat("甲", 50) + "[终点](https://example.com)\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	editor, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("missing editor")
	}
	if want := readerHeaderMinHeight + readerTopPadding; editor.Bounds.Y != want {
		t.Fatalf("normal editor top = %g, want %g", editor.Bounds.Y, want)
	}
	normalEditorWidth := editor.Bounds.W

	a.ToggleViewMode()
	tt.Frame()
	heading, ok := tt.AccessByRole(ui.RoleHeading, "标题")
	if !ok {
		t.Fatal("missing preview heading")
	}
	normalLink, ok := tt.AccessByRole(ui.RoleLink, "终点")
	if !ok {
		t.Fatal("missing preview link")
	}
	normalLine := normalLink.Bounds.Y - heading.Bounds.Y

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	heading, ok = tt.AccessByRole(ui.RoleHeading, "标题")
	if !ok {
		t.Fatal("missing immersive preview heading")
	}
	immersiveLink, ok := tt.AccessByRole(ui.RoleLink, "终点")
	if !ok {
		t.Fatal("missing immersive preview link")
	}
	immersiveTop := readerImmersiveTopPaddingForHeight(700)
	if heading.Bounds.Y != immersiveTop {
		t.Fatalf("immersive preview top = %g, want %g", heading.Bounds.Y, immersiveTop)
	}
	immersiveLine := immersiveLink.Bounds.Y - heading.Bounds.Y
	if immersiveLine >= normalLine-8 {
		t.Fatalf("immersive preview should put more text on the first line: normal line=%g immersive line=%g",
			normalLine, immersiveLine)
	}
	if immersiveLink.Bounds.X <= normalLink.Bounds.X+200 {
		t.Fatalf("immersive preview link should move right as the line expands: normal X=%g immersive X=%g",
			normalLink.Bounds.X, immersiveLink.Bounds.X)
	}
	if delta := heading.Bounds.W - readerImmersiveTextMaxWidth; delta < -0.5 || delta > 0.5 {
		t.Fatalf("immersive preview width = %g, want %g", heading.Bounds.W, readerImmersiveTextMaxWidth)
	}
	if center := heading.Bounds.X + heading.Bounds.W/2; center < 539.5 || center > 540.5 {
		t.Fatalf("immersive preview center = %g, want 540", center)
	}

	a.ToggleViewMode()
	tt.Frame()
	editor, ok = tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("missing immersive editor")
	}
	if editor.Bounds.Y != immersiveTop {
		t.Fatalf("immersive editor top = %g, want %g", editor.Bounds.Y, immersiveTop)
	}
	if editor.Bounds.W <= normalEditorWidth+100 {
		t.Fatalf("immersive editor width = %g, want more than %g", editor.Bounds.W, normalEditorWidth+100)
	}
	if delta := editor.Bounds.W - readerImmersiveTextMaxWidth; delta < -0.5 || delta > 0.5 {
		t.Fatalf("immersive editor width = %g, want %g", editor.Bounds.W, readerImmersiveTextMaxWidth)
	}
	if center := editor.Bounds.X + editor.Bounds.W/2; center < 539.5 || center > 540.5 {
		t.Fatalf("immersive editor center = %g, want 540", center)
	}
	assertNoReactiveIssues(t, tt)
}

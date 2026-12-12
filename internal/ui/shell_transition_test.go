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
	a.ToggleImmersiveMode()
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	midY := body().Y
	tt.Advance(300 * time.Millisecond)
	if endY := body().Y; !(endY < midY && midY < normalY) {
		t.Fatalf("title bar with sidebar closed: start=%g mid=%g end=%g", normalY, midY, endY)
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

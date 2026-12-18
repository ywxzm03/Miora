package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/settings"
)

func TestSidebarModeTransition(t *testing.T) {
	const file = "doc.md"
	const heading = "第一节"
	path := filepath.Join(t.TempDir(), file)
	if err := os.WriteFile(path, []byte("# "+heading+"\n\n正文"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 880, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 1
	})
	tt.MoveTo(ui.Point{X: 120, Y: 24})
	toggle := func() {
		t.Helper()
		if err := tt.Click("切换侧栏视图"); err != nil {
			t.Fatal(err)
		}
	}
	row := func(label string) ui.Rect {
		t.Helper()
		item, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || item.Disabled {
			t.Fatalf("missing enabled sidebar row %q", label)
		}
		return item.Bounds
	}
	assertHidden := func(label string) {
		t.Helper()
		if _, found := tt.AccessByRole(ui.RoleButton, label); found {
			t.Fatalf("outgoing sidebar row %q is still accessible", label)
		}
	}
	titleCenter := func(label string) ui.Point {
		t.Helper()
		bounds, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing sidebar title %q", label)
		}
		return bounds.Center()
	}

	files := row(file)
	title := titleCenter("文件")
	toggle()
	tt.Advance(48 * time.Millisecond)
	assertHidden(file)
	if filesTitle, outlineTitle := titleCenter("文件"), titleCenter("大纲"); filesTitle != title || outlineTitle != title {
		t.Fatalf("titles during switch: files=%+v outline=%+v, want both at %+v", filesTitle, outlineTitle, title)
	}
	headingDuring := row(heading)
	during := tt.Image()
	tt.Advance(300 * time.Millisecond)
	outline := row(heading)
	if got := titleCenter("大纲"); got != title {
		t.Fatalf("outline title settled at %+v, want %+v", got, title)
	}
	if headingDuring.X <= outline.X {
		t.Fatalf("heading did not glide in from the right: during=%+v after=%+v", headingDuring, outline)
	}
	x, y := int(outline.X+outline.W-24), int(outline.Center().Y)
	if mid, end := during.RGBAAt(x, y), tt.Image().RGBAAt(x, y); mid.R <= end.R {
		t.Fatalf("heading background did not fade in: during=%v after=%v", mid, end)
	}

	toggle()
	tt.Advance(48 * time.Millisecond)
	assertHidden(heading)
	if x := row(file).X; x >= files.X {
		t.Fatalf("file row did not glide in from the left: during=%g target=%g", x, files.X)
	}
	leaving, ok := tt.Find(heading)
	if !ok {
		t.Fatal("outgoing heading should still be drawn while it fades out")
	}
	toggle()
	assertHidden(file)
	if x := row(heading).X; math.Abs(float64(x-leaving.X)) > 2 {
		t.Fatalf("heading jumped when the transition reversed: before=%g after=%g", leaving.X, x)
	}
	tt.Advance(300 * time.Millisecond)
	if got := row(heading); math.Abs(float64(got.X-outline.X)) > 0.01 {
		t.Fatalf("heading did not settle after reversing the transition: got %+v, want %+v", got, outline)
	}

	tt.SetReduceMotion(true)
	toggle()
	assertHidden(heading)
	if got := row(file); got != files {
		t.Fatalf("reduced-motion switch did not settle immediately: got %+v, want %+v", got, files)
	}
	assertNoReactiveIssues(t, tt)
}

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
	tab := a.ActiveTab()
	tab.Editor.ScrollTo(380)
	tt.Frame()
	scrollY := tab.Editor.ScrollY()
	if scrollY == 0 {
		t.Fatal("reader did not scroll")
	}

	body := func() ui.Rect {
		t.Helper()
		bounds, ok := tt.Find("Code editor")
		if !ok {
			t.Fatal("missing editor")
		}
		if got := tab.Editor.ScrollY(); got != scrollY {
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
	a.ToggleSidebarOpen()
	tt.Advance(420 * time.Millisecond)
	closedX := body().X
	a.ToggleSidebarOpen()
	tt.Advance(420 * time.Millisecond)
	if x := body().X; x != openX {
		t.Fatalf("paragraph position after reopening sidebar = %g, want %g", x, openX)
	}
	checkTransition := func(toggle func(), endX float32) {
		t.Helper()
		startX := body().X
		toggle()
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		if x := body().X; x <= min(startX, endX) || x >= max(startX, endX) {
			t.Fatalf("paragraph position during transition = %g, want between %g and %g", x, startX, endX)
		}
		tt.Advance(420 * time.Millisecond)
		if x := body().X; x != endX {
			t.Fatalf("paragraph position after transition = %g, want %g", x, endX)
		}
	}
	checkTransition(a.ToggleSidebarOpen, closedX)
	checkTransition(a.ToggleSidebarOpen, openX)

	a.ToggleImmersiveMode()
	tt.Advance(420 * time.Millisecond)
	immersiveX := body().X
	a.ToggleImmersiveMode()
	tt.Advance(420 * time.Millisecond)
	if x := body().X; x != openX {
		t.Fatalf("paragraph position after leaving immersive mode = %g, want %g", x, openX)
	}
	checkTransition(a.ToggleImmersiveMode, immersiveX)
	checkTransition(a.ToggleImmersiveMode, openX)

	a.ToggleSidebarOpen()
	tt.Advance(500 * time.Millisecond)
	normalY := body().Y
	viewportY := func() float32 {
		t.Helper()
		viewport, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("missing editor viewport")
		}
		return viewport.Bounds.Y
	}
	normalViewportY := viewportY()
	a.ToggleImmersiveMode()
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	midViewportY := viewportY()
	tt.Advance(300 * time.Millisecond)
	if endViewportY := viewportY(); !(endViewportY > midViewportY && midViewportY > normalViewportY) {
		t.Fatalf("reader top with sidebar closed: start=%g mid=%g end=%g",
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

func TestReaderWidthScalesWithWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "width.md")
	source := "# 标题\n\n" + strings.Repeat("甲", 50) + "[终点](https://example.com)\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), DefaultWindowWidth, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })

	checkEditor := func(wantWidth, wantCenter float32) ui.Rect {
		t.Helper()
		editor, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("missing editor")
		}
		bounds := editor.Bounds
		if abs(bounds.W-wantWidth) > 1 || abs(bounds.Center().X-wantCenter) > 0.5 {
			t.Fatalf("editor bounds = %+v, want width %g and center X %g", bounds, wantWidth, wantCenter)
		}
		return bounds
	}
	if bounds := checkEditor(760, 710); bounds.Y != readerHeaderMinHeight+readerTopPadding {
		t.Fatalf("normal editor top = %g, want %g", bounds.Y, readerHeaderMinHeight+readerTopPadding)
	}

	tt.Resize(700, 700)
	checkEditor(384, 480)

	tt.Resize(1740, 700)
	checkEditor(1140, 1000)

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	immersiveTop := readerImmersiveTopPaddingForHeight(700)
	if bounds := checkEditor(1140, 870); bounds.Y != immersiveTop {
		t.Fatalf("immersive editor top = %g, want %g", bounds.Y, immersiveTop)
	}

	tt.Resize(DefaultWindowWidth, 700)
	checkEditor(760, 580)

	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.ReadingWidth = 820 })
	tt.Frame()
	checkEditor(820, 580)
	tt.Resize(1740, 700)
	checkEditor(1230, 870)
	assertNoReactiveIssues(t, tt)
}

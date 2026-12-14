package ui

import (
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestEditorStopsAtLastLine(t *testing.T) {
	a, tt := openReaderScrollFixture(t)
	ed := a.ActiveTab().Editor
	for _, stage := range []string{"initial", "append", "same line count"} {
		switch stage {
		case "append":
			end := ed.Buffer.Len()
			ed.Select(end, end)
			tt.Type("\n新增结尾")
		case "same line count":
			newline := strings.IndexByte(ed.Buffer.String(), '\n')
			end := ed.Buffer.Len()
			ed.Buffer.Edit(editor.Edit{Start: newline, End: newline + 1}, editor.Edit{Start: end, End: end, Text: "\n新的最后一行"})
			tt.Frame()
		}
		tt.Scroll(ui.Point{X: 540, Y: 400}, 0, 100000)
		tt.Advance(time.Second)
		want := ed.LineTop(ed.Buffer.LineCount()) - ed.ViewportHeight()
		if want <= 0 || math.Abs(ed.ScrollY()-want) > 1 {
			t.Fatalf("%s: editor bottom scroll offset = %g, want %g", stage, ed.ScrollY(), want)
		}
		last, ok := ed.Rect(ed.Buffer.Len())
		lastLine := ed.Buffer.LineCount() - 1
		rowHeight := float32(math.Round(float64(ed.Font.Size * ed.LineHeight)))
		for _, style := range ed.LineStyles() {
			if style.Line == lastLine {
				rowHeight = float32(math.Round(float64(style.Font.Size * style.LineHeight)))
				break
			}
		}
		lastBottom := last.Y + (rowHeight+last.H)/2
		gap := ed.ViewportHeight() - float64(lastBottom)
		if !ok || math.Abs(gap-readerBottomPadding) > 1 {
			t.Fatalf("%s: space below last line = %g, want %d", stage, gap, readerBottomPadding)
		}
	}
}

func openReaderScrollFixture(t *testing.T) (*app.App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "long.md")
	text := "# 滚动开头\n\n" + strings.Repeat("正文段落。\n\n", 80) + "最后一行"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleSidebarOpen()
	tt.Advance(workspaceMotion.Duration)
	return a, tt
}

func TestReaderScrollsWithSidebarOpen(t *testing.T) {
	a, tt := openReaderScrollFixture(t)
	a.ToggleSidebarOpen()
	tt.Advance(workspaceMotion.Duration)
	tab := a.ActiveTab()
	at := ui.Point{X: 620, Y: 380}

	tt.Scroll(at, 0, 240)
	if tab.Editor.ScrollY() <= 0 {
		t.Error("editor did not scroll with the sidebar open")
	}
	a.ToggleViewMode()
	tt.Frame()
	tab.PreviewScroll.ScrollTo(0, 0)
	tt.Frame()
	tt.Scroll(at, 0, 240)
	if tab.PreviewScroll.Y() <= 0 {
		t.Error("preview did not scroll with the sidebar open")
	}
}

func TestReaderBottomEdgeInBothModes(t *testing.T) {
	a, tt := openReaderScrollFixture(t)
	a.ToggleSidebarOpen()
	tt.Advance(workspaceMotion.Duration)
	tab := a.ActiveTab()
	for _, immersive := range []bool{false, true} {
		if immersive {
			a.ToggleImmersiveMode()
			tt.Advance(workspaceMotion.Duration)
		}
		for a.ViewMode.Peek() != app.ModeEdit {
			a.ToggleViewMode()
			tt.Frame()
		}
		editor, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok || editor.Bounds.Y+editor.Bounds.H != 700 {
			t.Errorf("immersive=%v: editor should reach the window bottom, got %+v", immersive, editor.Bounds)
		}
		for _, mode := range []app.ViewMode{app.ModeEdit, app.ModePreview} {
			for a.ViewMode.Peek() != mode {
				a.ToggleViewMode()
				tt.Frame()
			}
			scrollY := func() float64 {
				if mode == app.ModePreview {
					return float64(tab.PreviewScroll.Y())
				}
				return tab.Editor.ScrollY()
			}
			if mode == app.ModePreview {
				tab.PreviewScroll.ScrollTo(0, 0)
			} else {
				tab.Editor.Select(0, 0)
				tab.Editor.ScrollTo(0)
			}
			tt.Frame()
			before := scrollY()
			tt.Scroll(ui.Point{X: 620, Y: 690}, 0, 90)
			tt.Advance(300 * time.Millisecond)
			if scrollY() <= before {
				t.Errorf("immersive=%v mode=%v: wheel at the window bottom did not scroll", immersive, mode)
			}
			lightened, darkened := readerBottomFadePixels(tt)
			if lightened == 0 || darkened != 0 {
				t.Errorf("immersive=%v mode=%v: bottom edge should fade in place, got %d lightened and %d darkened pixels", immersive, mode, lightened, darkened)
			}

			tt.Scroll(ui.Point{X: 620, Y: 690}, 0, 100000)
			tt.Advance(time.Second)
			var lastBottom float32
			if mode == app.ModePreview {
				last, ok := tt.Find("最后一行")
				if !ok {
					t.Fatal("missing last preview line")
				}
				lastBottom = last.Y + last.H
			} else {
				last, ok := tab.Editor.Rect(tab.Editor.Buffer.Len())
				field, fieldOK := tt.AccessByRole(ui.RoleTextField, "")
				if !ok || !fieldOK {
					t.Fatal("missing last editor line")
				}
				lastBottom = field.Bounds.Y + last.Y + last.H
			}
			if want := 700 - readerBottomPadding; math.Abs(float64(lastBottom)-float64(want)) > 1 {
				t.Errorf("immersive=%v mode=%v: last line ends at %g, want %d", immersive, mode, lastBottom, want)
			}
			end := scrollY()
			tt.Scroll(ui.Point{X: 620, Y: 620}, 0, -readerBottomPadding/2)
			tt.Advance(300 * time.Millisecond)
			if distance := end - scrollY(); distance <= 0 || distance >= readerBottomPadding {
				t.Fatalf("immersive=%v mode=%v: expected to scroll back within the end padding, distance=%g", immersive, mode, distance)
			}
			if lightened, darkened := readerBottomFadePixels(tt); lightened != 0 || darkened != 0 {
				t.Errorf("immersive=%v mode=%v: text near the end should stay sharp, got %d lightened and %d darkened pixels", immersive, mode, lightened, darkened)
			}
		}
	}
}

func readerBottomFadePixels(tt *ui.Tester) (lightened, darkened int) {
	faded := tt.Image()
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	sharp := tt.Image()
	tt.SetPreferences(ui.Preferences{})
	bounds := faded.Bounds()
	for y := bounds.Max.Y - readerBottomFadeHeight; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			delta := int(faded.RGBAAt(x, y).R) - int(sharp.RGBAAt(x, y).R)
			if delta > 2 {
				lightened++
			} else if delta < -2 {
				darkened++
			}
		}
	}
	return
}

func TestImmersiveTopEdgeStaysSharpAtDocumentStart(t *testing.T) {
	for _, mode := range []app.ViewMode{app.ModeEdit, app.ModePreview} {
		name := "edit"
		if mode == app.ModePreview {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openReaderScrollFixture(t)
			if mode == app.ModePreview {
				a.ToggleViewMode()
				tt.Frame()
			}
			a.ToggleImmersiveMode()
			tt.Advance(workspaceMotion.Duration)
			assertReaderTopFade(t, tt, false)
		})
	}
}

func TestImmersiveTopEdgeFadesAfterScrolling(t *testing.T) {
	for _, mode := range []app.ViewMode{app.ModeEdit, app.ModePreview} {
		name := "edit"
		if mode == app.ModePreview {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openReaderScrollFixture(t)
			if mode == app.ModePreview {
				a.ToggleViewMode()
				tt.Frame()
			}
			a.ToggleImmersiveMode()
			tt.Advance(workspaceMotion.Duration)
			tt.Scroll(ui.Point{X: 620, Y: 120}, 0, 240)
			tt.Advance(100 * time.Millisecond)
			tab := a.ActiveTab()
			scrollY := float32(tab.Editor.ScrollY())
			if mode == app.ModePreview {
				scrollY = tab.PreviewScroll.Y()
			}
			if top := readerImmersiveTopPaddingForHeight(700); scrollY <= top {
				t.Fatalf("scroll offset = %g, want past immersive top padding %g", scrollY, top)
			}
			assertReaderTopFade(t, tt, true)
		})
	}
}

func TestImmersiveTopPaddingFollowsWindowHeight(t *testing.T) {
	for _, mode := range []app.ViewMode{app.ModeEdit, app.ModePreview} {
		name := "edit"
		if mode == app.ModePreview {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openReaderScrollFixture(t)
			if mode == app.ModePreview {
				a.ToggleViewMode()
				tt.Frame()
			}
			a.ToggleImmersiveMode()
			tt.Advance(workspaceMotion.Duration)
			tab := a.ActiveTab()

			for _, height := range []float32{560, 700, 900} {
				tt.Resize(1080, height)
				tt.Advance(workspaceMotion.Duration)
				got := float32(0)
				if mode == app.ModePreview {
					tab.PreviewScroll.ScrollTo(0, 0)
					tt.Frame()
					heading, ok := tt.AccessByRole(ui.RoleHeading, "滚动开头")
					if !ok {
						t.Fatalf("height %g: missing preview heading", height)
					}
					got = heading.Bounds.Y
				} else {
					editor, ok := tt.AccessByRole(ui.RoleTextField, "")
					if !ok {
						t.Fatalf("height %g: missing editor", height)
					}
					got = editor.Bounds.Y
				}
				want := readerImmersiveTopPaddingForHeight(height)
				if got != want {
					t.Fatalf("height %g: top padding = %g, want %g", height, got, want)
				}
			}
		})
	}
}

func assertReaderTopFade(t *testing.T, tt *ui.Tester, want bool) {
	t.Helper()
	faded := tt.Image()
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	sharp := tt.Image()
	tt.SetPreferences(ui.Preferences{})

	lightened, darkened := 0, 0
	for y := 0; y < int(readerTopFadeHeightFor(1, 700)); y++ {
		for x := 0; x < 1080; x++ {
			base, tint := sharp.RGBAAt(x, y), faded.RGBAAt(x, y)
			if int(tint.R) > int(base.R)+2 {
				lightened++
			}
			if int(tint.R)+2 < int(base.R) {
				darkened++
			}
		}
	}
	if want && lightened == 0 || !want && lightened != 0 {
		t.Fatalf("top fade = %d lightened, %d darkened, want visible=%v", lightened, darkened, want)
	}
}

func TestReaderElasticEdges(t *testing.T) {
	for _, mode := range []app.ViewMode{app.ModeEdit, app.ModePreview} {
		name := "edit"
		if mode == app.ModePreview {
			name = "preview"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := openReaderScrollFixture(t)
			if mode == app.ModePreview {
				a.ToggleViewMode()
				tt.Frame()
				a.ActiveTab().PreviewScroll.ScrollTo(0, 0)
				tt.Frame()
			}
			tab := a.ActiveTab()
			scrollY := func() float64 {
				if mode == app.ModePreview {
					return float64(tab.PreviewScroll.Y())
				}
				return tab.Editor.ScrollY()
			}
			contentY := func() float32 {
				t.Helper()
				if mode == app.ModePreview {
					r, ok := tt.Find("滚动开头")
					if !ok {
						t.Fatal("missing preview heading")
					}
					return r.Y
				}
				info, ok := tt.AccessByRole(ui.RoleTextField, "")
				if !ok {
					t.Fatal("missing editor")
				}
				return info.Bounds.Y
			}

			p := ui.Point{X: 500, Y: 340}
			if _, ok := tt.AccessByRole(ui.RoleProgress, "阅读进度"); ok {
				t.Fatal("reader still has a progress bar")
			}
			frame := tt.Image()
			if pixel := frame.RGBAAt(frame.Bounds().Dx()/2, int(lightPalette.TopBarMinHeight)-1); pixel != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
				t.Fatalf("header bottom pixel = %v, want white", pixel)
			}
			top := contentY()
			tt.Scroll(p, 0, -100)
			pull := contentY() - top
			want := 55 / (1 + 55/(700-float64(lightPalette.TopBarMinHeight)))
			if math.Abs(float64(pull)-want) > 1 || scrollY() != 0 {
				t.Fatalf("top pull = %.2f, want %.2f, scroll offset = %g", pull, want, scrollY())
			}
			tt.Advance(110 * time.Millisecond)
			// 两次呈现共增加 32 ms，阻尼曲线在 20 ms 停留后开始衰减
			if remaining := float64((contentY() - top) / pull); math.Abs(remaining-math.Exp(-12.5*0.122)) > 0.03 {
				t.Fatalf("unexpected rebound at 110 ms: remaining=%g", remaining)
			}
			tt.Advance(700 * time.Millisecond)
			if math.Abs(float64(contentY()-top)) > 0.5 {
				t.Fatal("top rebound did not settle")
			}
			tt.Scroll(p, 0, -250)
			if stronger := contentY() - top; stronger <= pull {
				t.Fatalf("stronger input pulled %.2f, want more than %.2f", stronger, pull)
			}
			tt.Advance(900 * time.Millisecond)

			tt.Scroll(p, 0, 250)
			waitApp(t, tt, func() bool { return scrollY() > 0 })
			middleY := scrollY()
			tt.Scroll(p, 0, 100000)
			tt.Advance(time.Second)
			bottomY := scrollY()
			if bottomY <= middleY {
				t.Fatalf("bottom scroll offset = %g, want greater than %g", bottomY, middleY)
			}
			bottom := contentY()
			tt.Scroll(p, 0, 100)
			if contentY() >= bottom-1 || scrollY() != bottomY {
				t.Fatal("bottom rebound did not move the page or changed the scroll offset")
			}
			tt.Advance(900 * time.Millisecond)
			if math.Abs(float64(contentY()-bottom)) > 0.5 {
				t.Fatal("bottom rebound did not settle")
			}
			if mode == app.ModeEdit {
				tt.Key(0, ui.KeyPageDown)
				waitApp(t, tt, func() bool { return scrollY() > 0 && scrollY() < bottomY })
			}
			assertNoReactiveIssues(t, tt)
		})
	}
}

func TestReaderEdgeCarriesVelocityFromTouchpadMomentum(t *testing.T) {
	var edge readerEdge
	start := time.Unix(100, 0)
	m := readerScrollMetrics{y: 10, maxY: 880, height: 600}
	if y, took := edge.accept(ui.ScrollEvent{DY: -40}, start, m); !took || y != 0 {
		t.Fatalf("top edge did not consume overshoot: y=%g handled=%v", y, took)
	}
	m.y = 0
	release := start.Add(8 * time.Millisecond)
	if _, took := edge.accept(ui.ScrollEvent{DY: -40, Momentum: true}, release, m); !took {
		t.Fatal("first momentum event should release the rebound")
	}
	if _, took := edge.accept(ui.ScrollEvent{DY: -25, Momentum: true}, release.Add(10*time.Millisecond), m); took {
		t.Fatal("a momentum stream should only rebound once")
	}
	initial := 16.5 / (1 + 16.5/600)
	want := (initial + 5000*0.31*0.05) * math.Exp(-12.5*0.05)
	if got := edge.offset(release.Add(50*time.Millisecond), m, false); math.Abs(float64(got)-want) > 0.01 {
		t.Fatalf("momentum rebound offset = %.2f, want %.2f", got, want)
	}
	if got := edge.offset(release.Add(51*time.Millisecond), m, true); got != 0 {
		t.Fatalf("reduce motion should settle immediately, got %g", got)
	}
}

func TestClosingLeftTabSlidesRemainingCapsule(t *testing.T) {
	dir := t.TempDir()
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	for i, name := range []string{"left.md", "right.md"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("# "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		a.OpenFile(path)
		waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == i+1 })
	}
	before, _ := tt.Find("标签 right.md")
	if err := tt.Click("关闭 left.md"); err != nil {
		t.Fatal(err)
	}
	moving, ok := tt.Find("标签 right.md")
	if !ok {
		t.Fatal("remaining capsule disappeared")
	}
	tt.Advance(300 * time.Millisecond)
	settled, _ := tt.Find("标签 right.md")
	if !(moving.X > settled.X+1 && moving.X <= before.X+1 && settled.X < before.X-1) {
		t.Fatalf("capsule did not slide: before=%g moving=%g settled=%g", before.X, moving.X, settled.X)
	}
}

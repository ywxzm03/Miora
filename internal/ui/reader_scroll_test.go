package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestEditorStopsAtLastLine(t *testing.T) {
	a, tt := openReaderScrollFixture(t)
	tt.Scroll(ui.Point{X: 540, Y: 400}, 0, 100000)
	ed := a.ActiveTab().Editor
	want := ed.LineTop(ed.Buffer.LineCount()) - ed.ViewportHeight()
	if want <= 0 || ed.ScrollY() < want-1 || ed.ScrollY() > want+1 {
		t.Fatalf("editor bottom scroll offset = %g, want %g", ed.ScrollY(), want)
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
	tt.Frame()
	return a, tt
}

func TestReaderProgressAndElasticEdges(t *testing.T) {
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
			progress := func() ui.AccessInfo {
				t.Helper()
				info, ok := tt.AccessByRole(ui.RoleProgress, "阅读进度")
				if !ok {
					t.Fatal("missing reader progress at the top")
				}
				return info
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
			start := progress()
			if start.Now != 0 || start.Bounds.Y > 60 {
				t.Fatalf("bad initial reading progress: %+v", start)
			}
			top := contentY()
			tt.Scroll(p, 0, -100)
			pull := contentY() - top
			want := 55 / (1 + 55/(700-float64(start.Bounds.Y+start.Bounds.H)))
			if math.Abs(float64(pull)-want) > 1 || progress().Now != 0 {
				t.Fatalf("top pull = %.2f, Rill curve %.2f, progress = %g", pull, want, progress().Now)
			}
			tt.Advance(110 * time.Millisecond)
			// 两次呈现共增加 32 ms，Rill 曲线在 20 ms 停留后开始衰减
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
			waitApp(t, tt, func() bool { return progress().Now > 0 && progress().Now < 1 })
			tt.Frame()
			if bar := progress(); math.Abs(float64(bar.Bounds.W)/1080-bar.Now) > 0.006 || bar.Bounds.H != 2 {
				t.Fatalf("toolbar indicator width and progress disagree: %+v", bar)
			}
			previewScreenshot(t, tt, "reader-progress-"+name)
			tt.Scroll(p, 0, 100000)
			tt.Advance(time.Second)
			if got := progress().Now; got != 1 {
				t.Fatalf("progress at the end = %g, want 1", got)
			}
			bottom := contentY()
			tt.Scroll(p, 0, 100)
			if contentY() >= bottom-1 || progress().Now != 1 {
				t.Fatal("bottom rebound did not move the page or changed logical progress")
			}
			tt.Advance(900 * time.Millisecond)
			if math.Abs(float64(contentY()-bottom)) > 0.5 {
				t.Fatal("bottom rebound did not settle")
			}
			if mode == app.ModeEdit {
				tt.Key(0, ui.KeyPageDown)
				waitApp(t, tt, func() bool { return progress().Now > 0 && progress().Now < 1 })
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

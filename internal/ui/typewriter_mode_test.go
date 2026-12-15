package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

func TestTypewriterModeShortcutAndLiveState(t *testing.T) {
	a, tt := openLiveReader(t, strings.Repeat("正文段落\n\n", 80))
	tab := a.ActiveTab()
	st := tab.Editor
	initial := st.Buffer.String()

	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if !a.TypewriterMode.Peek() || st.Typewriter {
		t.Fatal("typewriter shortcut should remember the choice without applying it")
	}
	if got := st.Buffer.String(); got != initial {
		t.Fatal("typewriter shortcut modified the document")
	}

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if !a.TypewriterMode.Peek() || !st.Typewriter {
		t.Fatal("immersive mode did not activate the remembered typewriter mode")
	}

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if !a.TypewriterMode.Peek() || st.Typewriter {
		t.Fatal("leaving immersive mode should pause typewriter mode without forgetting it")
	}
	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if !a.TypewriterMode.Peek() || !st.Typewriter {
		t.Fatal("returning to immersive mode should restore typewriter mode")
	}

	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if a.TypewriterMode.Peek() || st.Typewriter {
		t.Fatal("typewriter shortcut did not turn off typewriter mode")
	}
}

func TestTypewriterModeCentersCaretScreenshots(t *testing.T) {
	a, tt := openLiveReader(t, strings.Repeat("正文段落，用于观察光标位置。\n\n", 80))
	tab := a.ActiveTab()
	st := tab.Editor
	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)

	snap := st.Buffer.Snapshot()
	at := snap.LineStart(6)
	st.Select(at, at)
	tt.Advance(workspaceMotion.Duration)
	typewriterScreenshot(t, tt, "01-typewriter-off")
	before := tt.Image()

	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Advance(240 * time.Millisecond)
	if !st.Typewriter {
		t.Fatal("typewriter shortcut did not turn on typewriter mode")
	}
	typewriterCenterError(t, st)
	if sameImageRegion(before, tt.Image(), 140, 50, 400, 250) {
		t.Fatal("typewriter scroll did not repaint the text")
	}
	typewriterScreenshot(t, tt, "02-typewriter-on")

	line := st.CursorPos().Line
	tt.Key(0, ui.KeyEnter)
	tt.Advance(240 * time.Millisecond)
	if got := st.CursorPos().Line; got != line+1 {
		t.Fatalf("Enter moved the caret to line %d, want %d", got, line+1)
	}
	typewriterCenterError(t, st)
	typewriterScreenshot(t, tt, "03-typewriter-after-enter")

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if st.Typewriter {
		t.Fatal("leaving immersive mode should pause typewriter mode")
	}
	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if !a.TypewriterMode.Peek() || !st.Typewriter {
		t.Fatal("returning to immersive mode forgot typewriter mode")
	}
	typewriterCenterError(t, st)
	typewriterScreenshot(t, tt, "04-typewriter-return-live")
}

func TestTypewriterModeToggleButton(t *testing.T) {
	a, tt := openLiveReader(t, strings.Repeat("正文段落\n\n", 80))
	tt.MoveTo(ui.Point{X: 1040, Y: 20})
	tt.Frame()

	typewriter, ok := tt.Find("切换打字机模式")
	if !ok {
		t.Fatal("typewriter toggle is missing from the header")
	}
	immersive, ok := tt.Find("切换沉浸模式")
	if !ok {
		t.Fatal("immersive toggle is missing from the header")
	}
	if typewriter.X >= immersive.X {
		t.Fatalf("typewriter toggle X = %g, want left of immersive toggle X = %g", typewriter.X, immersive.X)
	}
	typewriterScreenshot(t, tt, "05-header-typewriter-off")

	if err := tt.Click("切换打字机模式"); err != nil {
		t.Fatalf("click typewriter toggle: %v", err)
	}
	tt.Frame()
	if !a.TypewriterMode.Peek() || a.ActiveTab().Editor.Typewriter {
		t.Fatal("typewriter toggle should be remembered without applying outside immersive mode")
	}

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration)
	if !a.ActiveTab().Editor.Typewriter {
		t.Fatal("immersive mode did not activate the remembered typewriter mode")
	}
	tt.MoveTo(ui.Point{X: 540, Y: 350})
	tt.Frame()
	if _, ok := tt.Find("切换打字机模式"); ok {
		t.Fatal("typewriter toggle should hide while reading in immersive mode")
	}
	tt.MoveTo(ui.Point{X: 1040, Y: 20})
	tt.Frame()

	typewriter, ok = tt.Find("切换打字机模式")
	if !ok {
		t.Fatal("typewriter toggle is missing from the immersive overlay")
	}
	immersive, ok = tt.Find("切换沉浸模式")
	if !ok {
		t.Fatal("immersive exit is missing from the immersive overlay")
	}
	if typewriter.X >= immersive.X {
		t.Fatalf("immersive typewriter toggle X = %g, want left of exit toggle X = %g", typewriter.X, immersive.X)
	}
	typewriterScreenshot(t, tt, "06-immersive-typewriter-on")

	if err := tt.Click("切换打字机模式"); err != nil {
		t.Fatalf("click immersive typewriter toggle again: %v", err)
	}
	tt.Frame()
	if a.TypewriterMode.Peek() || a.ActiveTab().Editor.Typewriter {
		t.Fatal("typewriter toggle did not disable typewriter mode")
	}
	typewriterScreenshot(t, tt, "07-immersive-typewriter-off")

	if err := tt.Click("切换打字机模式"); err != nil {
		t.Fatalf("click immersive typewriter toggle: %v", err)
	}
	tt.Advance(240 * time.Millisecond)
	if !a.TypewriterMode.Peek() || !a.ActiveTab().Editor.Typewriter {
		t.Fatal("typewriter toggle did not re-enable typewriter mode")
	}
}

func typewriterCenterError(t *testing.T, st *editor.State) {
	t.Helper()
	r, ok := st.Rect(st.Cursor())
	if !ok {
		t.Fatal("caret is outside the editor")
	}
	err := float64(r.Y) + float64(r.H)/2 - st.ViewportHeight()/2
	if math.Abs(err) > 1 {
		t.Fatalf("caret center is %.1f DIP off the viewport center", err)
	}
}

func typewriterScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("MDX_TYPEWRITER_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, tt.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sameImageRegion(a, b *image.RGBA, x0, y0, x1, y1 int) bool {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

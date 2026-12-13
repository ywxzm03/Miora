package editor

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCursorMotionEasesBetweenCaretPositions(t *testing.T) {
	st, tt := cursorMotionEditor(t, &ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.Linear,
	})
	start := cursorX(t, tt.Image())
	target, ok := st.Rect(3)
	if !ok {
		t.Fatal("target caret is outside the editor")
	}

	tt.Key(0, ui.KeyRight)
	if got := cursorX(t, tt.Image()); got != start {
		t.Fatalf("caret jumped to %d on the first frame, want it to start at %d", got, start)
	}
	if !tt.FrameRequested() {
		t.Fatal("cursor motion did not request the next animation frame")
	}

	tt.Advance(48 * time.Millisecond)
	mid := cursorX(t, tt.Image())
	if mid <= start || mid >= int(target.X) {
		t.Fatalf("caret x = %d, want a position between %d and %v", mid, start, target.X)
	}

	tt.Advance(180 * time.Millisecond)
	end := cursorX(t, tt.Image())
	if delta := float32(end) - target.X; delta < -2 || delta > 2 {
		t.Fatalf("caret rested at x = %d, want about %v", end, target.X)
	}
}

func TestCursorMotionJumpsWithReduceMotion(t *testing.T) {
	st, tt := cursorMotionEditor(t, &ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.Linear,
	})
	tt.SetReduceMotion(true)
	target, ok := st.Rect(3)
	if !ok {
		t.Fatal("target caret is outside the editor")
	}

	tt.Key(0, ui.KeyRight)
	if got := cursorX(t, tt.Image()); float32(got)-target.X < -2 || float32(got)-target.X > 2 {
		t.Fatalf("caret x = %d with reduce motion, want %v immediately", got, target.X)
	}
}

func cursorMotionEditor(t *testing.T, motion *ui.Animation) (*State, *ui.Tester) {
	t.Helper()
	st := &State{
		Buffer:       NewBuffer("abcd"),
		CursorShape:  CursorBar,
		CursorMotion: motion,
		Theme:        DefaultTheme(ui.LightTheme()),
	}
	st.Theme.Cursor = style.Hex("#ff0000")
	st.Select(2, 2)
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
	}, 160, 80)
	t.Cleanup(tt.Close)
	return st, tt
}

func cursorX(t *testing.T, img *image.RGBA) int {
	t.Helper()
	minX, maxX := img.Bounds().Max.X, -1
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R >= 220 && c.G < 64 && c.B < 64 {
				minX = min(minX, x)
				maxX = max(maxX, x)
			}
		}
	}
	if maxX < 0 {
		t.Fatal("caret is not painted")
	}
	return (minX + maxX) / 2
}

func TestDisablingCursorMotionSettlesImmediately(t *testing.T) {
	st, tt := cursorMotionEditor(t, &ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.Linear,
	})
	tt.Key(0, ui.KeyRight)
	tt.Advance(32 * time.Millisecond)
	st.CursorMotion = nil
	st.Refresh()
	tt.Frame()

	target, ok := st.Rect(3)
	if !ok {
		t.Fatal("target caret is outside the editor")
	}
	if delta := float32(cursorX(t, tt.Image())) - target.X; delta < -2 || delta > 2 {
		t.Fatalf("disabled motion left caret %v DIP away from the target", delta)
	}
	tt.Key(0, ui.KeyRight)
	target, ok = st.Rect(4)
	if !ok {
		t.Fatal("target caret is outside the editor")
	}
	if delta := float32(cursorX(t, tt.Image())) - target.X; delta < -2 || delta > 2 {
		t.Fatalf("movement with motion disabled left caret %v DIP away from the target", delta)
	}
}

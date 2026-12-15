package editor

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTypewriterCentersCaretAfterNewline(t *testing.T) {
	text := strings.Repeat("a line of text\n", 30)
	st := &State{
		Buffer:       NewBuffer(text),
		CursorShape:  CursorBar,
		CursorMotion: &ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		Typewriter:   true,
		Theme:        DefaultTheme(ui.LightTheme()),
	}
	st.Theme.Cursor = style.Hex("#ff0000")
	lineStart := len("a line of text\n") * 12
	st.Select(lineStart+2, lineStart+2)
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
	}, 400, 500)
	t.Cleanup(tt.Close)
	tt.Advance(240 * time.Millisecond)

	centerError := func() float64 {
		r, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("caret is outside the editor")
		}
		return float64(r.Y) + float64(r.H)/2 - st.ViewportHeight()/2
	}
	if err := centerError(); math.Abs(err) > 1 {
		t.Fatalf("caret center is %.1f DIP off", err)
	}

	before := st.ScrollY()
	tt.Key(0, ui.KeyEnter)
	if st.CursorPos().Line != 13 {
		t.Fatalf("after Enter caret is on line %d, want 13", st.CursorPos().Line)
	}
	tt.Advance(48 * time.Millisecond)
	if err := paintedCenterError(tt.Image()); math.Abs(err) > 1 {
		t.Fatalf("caret center is %.1f DIP off mid-scroll", err)
	}
	mid := st.ScrollY()
	tt.Advance(220 * time.Millisecond)
	after := st.ScrollY()
	if after <= before || mid <= before || mid >= after {
		t.Fatalf("scroll offsets before=%g mid=%g after=%g, want a smooth move", before, mid, after)
	}
	if err := paintedCenterError(tt.Image()); math.Abs(err) > 1 {
		t.Fatalf("caret center is %.1f DIP off after scroll", err)
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatalf("settled typewriter view still requests frames: typewriter=%v",
			st.ed.typewriterScroll.active)
	}
}

func paintedCenterError(img *image.RGBA) float64 {
	minY, maxY := img.Bounds().Max.Y, -1
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R >= 220 && c.G < 64 && c.B < 64 {
				minY = min(minY, y)
				maxY = max(maxY, y)
			}
		}
	}
	if maxY < 0 {
		return math.Inf(1)
	}
	return float64(minY+maxY+1)/2 - (float64(img.Bounds().Min.Y)+float64(img.Bounds().Max.Y))/2
}

func TestTypewriterCentersFirstAndLastLines(t *testing.T) {
	st := &State{
		Buffer:      NewBuffer("first\nsecond\nthird"),
		CursorShape: CursorBar,
		Typewriter:  true,
		Theme:       DefaultTheme(ui.LightTheme()),
	}
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
	}, 400, 500)
	t.Cleanup(tt.Close)
	tt.Advance(240 * time.Millisecond)
	check := func(off int) {
		t.Helper()
		st.Select(off, off)
		tt.Advance(240 * time.Millisecond)
		r, ok := st.Rect(off)
		if !ok {
			t.Fatalf("caret at %d is outside the editor", off)
		}
		err := float64(r.Y) + float64(r.H)/2 - st.ViewportHeight()/2
		if math.Abs(err) > 1 {
			t.Fatalf("caret at %d is %.1f DIP off center", off, err)
		}
	}
	check(0)
	check(st.Buffer.Len())
}

func TestTypewriterSlowsFirstRecenteringAfterManualScroll(t *testing.T) {
	text := strings.Repeat("a line of text\n", 30)
	st := &State{
		Buffer:       NewBuffer(text),
		CursorShape:  CursorBar,
		CursorMotion: &ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		Typewriter:   true,
		Theme:        DefaultTheme(ui.LightTheme()),
	}
	st.Select(len("a line of text\n")*12+2, len("a line of text\n")*12+2)
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
	}, 400, 500)
	t.Cleanup(tt.Close)
	tt.Advance(240 * time.Millisecond)

	center := st.ScrollY()
	st.SetScrollY(center + 90)
	tt.Frame()
	tt.Type("x")
	if !st.ed.typewriterScroll.active {
		t.Fatal("typing after a manual scroll did not start recentering")
	}
	base := 160 * time.Millisecond
	if d := st.ed.typewriterScroll.duration; d != 500*time.Millisecond {
		t.Fatalf("first recentering duration = %v, want %v", d, 500*time.Millisecond)
	}
	tt.Advance(240 * time.Millisecond)
	if !st.ed.typewriterScroll.active {
		t.Fatal("first recentering finished as fast as a normal caret move")
	}
	tt.Advance(280 * time.Millisecond)
	if st.ed.typewriterScroll.active {
		t.Fatal("first recentering did not settle")
	}
	r, ok := st.Rect(st.Cursor())
	if !ok {
		t.Fatal("caret is outside the editor")
	}
	if err := float64(r.Y) + float64(r.H)/2 - st.ViewportHeight()/2; math.Abs(err) > 1 {
		t.Fatalf("caret center is %.1f DIP off after recentering", err)
	}

	tt.Key(0, ui.KeyEnter)
	if d := st.ed.typewriterScroll.duration; d != base {
		t.Fatalf("later caret moves use %v, want %v", d, base)
	}
}

func TestTypewriterKeepsHorizontalCursorMotion(t *testing.T) {
	st, tt := cursorMotionEditor(t, &ui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     ui.Linear,
	})
	st.Typewriter = true
	st.Refresh()
	tt.Advance(240 * time.Millisecond)
	start := cursorX(t, tt.Image())
	target, ok := st.Rect(3)
	if !ok {
		t.Fatal("target caret is outside the editor")
	}
	tt.Key(0, ui.KeyRight)
	if got := cursorX(t, tt.Image()); got != start {
		t.Fatalf("caret jumped to %d on the first frame, want %d", got, start)
	}
	tt.Advance(48 * time.Millisecond)
	mid := cursorX(t, tt.Image())
	if mid <= start || mid >= int(target.X) {
		t.Fatalf("caret x = %d, want a position between %d and %v", mid, start, target.X)
	}
	tt.Advance(180 * time.Millisecond)
	if delta := float32(cursorX(t, tt.Image())) - target.X; delta < -2 || delta > 2 {
		t.Fatalf("caret rested %v DIP from %v", delta, target.X)
	}
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

func TestReaderEditorEnablesCursorMotion(t *testing.T) {
	st := &editor.State{}
	configureEditor(st, ui.LightTheme())
	if st.CursorMotion == nil || st.CursorMotion.Duration <= 0 {
		t.Fatal("reader editor did not enable cursor motion")
	}
	if st.CursorMotion.Duration > 180*time.Millisecond {
		t.Fatal("cursor motion is too slow for repeated input")
	}
}

func TestReaderCursorMotionReachesTargetWithoutAnotherInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caret.md")
	const line = "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 0123456789\n"
	if err := os.WriteFile(path, []byte(strings.Repeat(line, 30)), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	st := a.ActiveTab().Editor
	theme := *st.Theme
	theme.Cursor = style.Hex("#ff0000")
	st.Theme = &theme
	st.Refresh()
	tt.Advance(220 * time.Millisecond)

	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("reader editor is missing")
	}
	first, _ := st.Rect(4)
	last, _ := st.Rect(42)
	click := func(r ui.Rect) {
		tt.ClickAt(ui.Point{X: field.Bounds.X + r.X, Y: field.Bounds.Y + r.Y + r.H/2})
	}
	click(first)
	tt.Advance(220 * time.Millisecond)
	click(last)
	if got := st.Cursor(); got != 42 {
		t.Fatalf("clicked position = %d, want 42", got)
	}

	x0, x1 := int(field.Bounds.X+first.X), int(field.Bounds.X+last.X)
	y := int(field.Bounds.Y + last.Y + last.H/2)
	cursorAt := func() int {
		img := tt.Image()
		for x := x0 - 2; x <= x1+2; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 220 && c.G < 64 && c.B < 64 {
				return x
			}
		}
		return -1
	}
	previous := cursorAt()
	for i := range 4 {
		tt.Frame()
		x := cursorAt()
		if x <= previous || x >= x1-2 {
			t.Fatalf("frame %d: cursor x = %d after %d, want movement toward %d", i+1, x, previous, x1)
		}
		previous = x
	}
	tt.Advance(160 * time.Millisecond)
	if got := cursorAt(); got < x1-2 || got > x1+2 {
		t.Fatalf("cursor settled at x = %d, want %d", got, x1)
	}
	if tt.FrameRequested() {
		t.Fatal("the settled reader still requests animation frames")
	}
}

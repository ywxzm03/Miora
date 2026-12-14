package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func logCaret(t *testing.T, st interface {
	Cursor() int
	CursorPos() struct{ Line, Col int }
	Rect(int) (ui.Rect, bool)
	ScrollY() float64
	LineTop(int) float64
	VisibleLines() (int, int)
	Buffer() interface{ String() string }
}, label string) {
}

func TestZZCursorBelowImage(t *testing.T) {
	a, tt, _ := openLiveImageFixtureSize(t, false, 160, 400)
	st := a.ActiveTab().Editor
	text := st.Buffer.String()
	pos := strings.Index(text, "后续正文")
	at := pos + len("后续正文")
	st.Select(at, at)
	tt.Frame()
	r, _ := st.Rect(at)
	first, last := st.VisibleLines()
	t.Logf("before: cursor=%d pos=%+v rect=%+v scrollY=%v lineTop4=%v visible=%d..%d", st.Cursor(), st.CursorPos(), r, st.ScrollY(), st.LineTop(4), first, last)
	for _, ch := range []string{"a", "b", " ", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p"} {
		tt.Type(ch)
		tt.Frame()
		r, ok := st.Rect(st.Cursor())
		t.Logf("type %q: cursor=%d pos=%+v rect=%+v ok=%v scrollY=%v line=%d top=%v", ch, st.Cursor(), st.CursorPos(), r, ok, st.ScrollY(), st.CursorPos().Line, st.LineTop(st.CursorPos().Line))
	}
}

func TestZZCursorBelowImageNewline(t *testing.T) {
	a, tt, _ := openLiveImageFixtureSize(t, false, 160, 400)
	st := a.ActiveTab().Editor
	text := st.Buffer.String()
	pos := strings.Index(text, "后续正文") + len("后续正文")
	st.Select(pos, pos)
	tt.Frame()
	for i := 0; i < 3; i++ {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		r, _ := st.Rect(st.Cursor())
		t.Logf("enter %d: cursor=%d pos=%+v rect=%+v scrollY=%v text=%q", i, st.Cursor(), st.CursorPos(), r, st.ScrollY(), st.Buffer.String())
	}
}

func TestZZCursorBelowImageStart(t *testing.T) {
	a, tt, _ := openLiveImageFixtureSize(t, false, 160, 400)
	st := a.ActiveTab().Editor
	text := st.Buffer.String()
	pos := strings.Index(text, "后续正文")
	st.Select(pos, pos)
	tt.Frame()
	tt.Type("前")
	tt.Frame()
	r, _ := st.Rect(st.Cursor())
	t.Logf("start: cursor=%d pos=%+v rect=%+v scrollY=%v text=%q", st.Cursor(), st.CursorPos(), r, st.ScrollY(), st.Buffer.String())
}

func TestZZCursorBelowImageNoBlank(t *testing.T) {
	src := "# 图片验收\n\n![测试图片](fixture.png)\n后续正文\n"
	// write fixture image using helper? skip for now
	_ = src
}

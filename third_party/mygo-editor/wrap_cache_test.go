package editor

import (
	"strings"
	"testing"
	"time"
)

func TestMeasureWrapsSkipsKnownLines(t *testing.T) {
	v := testWrapView(4000)
	if !v.measureWraps(2000, time.Hour) {
		t.Fatal("initial measurement did not finish")
	}

	const edited = 2000
	v.heights.wraps.forget(edited, edited)
	v.wrapAt = 0
	if !v.measureWraps(edited, -1) {
		t.Fatal("known cached lines blocked the only unknown line")
	}
	if got := v.heights.wraps.extra[edited]; got == wrapUnknown {
		t.Fatal("edited line was not measured")
	}
}

func TestMeasureWrapsStillHonorsBudget(t *testing.T) {
	v := testWrapView(4000)
	if v.measureWraps(0, -1) {
		t.Fatal("measured all lines without respecting the frame budget")
	}
	for calls := 2; !v.measureWraps(0, -1); calls++ {
		if calls > v.text.LineCount() {
			t.Fatalf("lines not measured after %d calls", calls)
		}
	}
}

func testWrapView(lines int) *view {
	text := NewBuffer(strings.Repeat("x\n", lines)).Snapshot()
	v := &view{
		text:      text.t,
		wrap:      true,
		wrapWidth: 100,
	}
	v.widths.mono = 1
	v.heights.setLines(text.LineCount())
	v.heights.wraps.reset(text.LineCount(), true)
	return v
}

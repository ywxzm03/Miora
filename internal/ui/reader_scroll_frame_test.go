package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestEditorScrollRequestsEditorAndContainerRelayout(t *testing.T) {
	a, _ := openReaderScrollFixture(t)
	tab := a.ActiveTab()
	scroll := ui.NewSignal(float32(0))
	editorRelayouts, containerRelayouts := 0, 0

	scrollEditorTo(
		tab.Editor,
		scroll,
		func() { editorRelayouts++ },
		func() { containerRelayouts++ },
		240,
	)

	if tab.Editor.ScrollY() <= 0 {
		t.Fatal("editor did not scroll")
	}
	if editorRelayouts != 1 {
		t.Fatalf("scroll requested %d editor relayouts, want 1", editorRelayouts)
	}
	if containerRelayouts != 1 {
		t.Fatalf("scroll requested %d container relayouts, want 1", containerRelayouts)
	}
	if scroll.Peek() != 240 {
		t.Fatalf("scroll signal = %g, want 240", scroll.Peek())
	}
}

func TestReaderWheelGlideAdvancesAcrossFrames(t *testing.T) {
	now := time.Unix(100, 0)
	var glide readerWheelGlide
	glide.add(now, 0, 120)

	next, active := glide.step(now, 0)
	if next != 0 || !active {
		t.Fatalf("wheel moved at once to %g, active=%v", next, active)
	}
	glide.settle(next, active)

	next, active = glide.step(now.Add(readerWheelDuration/3), next)
	if next <= 0 || next >= 120 || !active {
		t.Fatalf("wheel mid-glide moved to %g, active=%v", next, active)
	}
	glide.settle(next, active)

	next, active = glide.step(now.Add(readerWheelDuration), next)
	if next != 120 || active {
		t.Fatalf("wheel finished at %g, active=%v, want 120 and inactive", next, active)
	}
}

func TestReaderWheelGlideAccumulatesAndReverses(t *testing.T) {
	now := time.Unix(100, 0)
	var glide readerWheelGlide
	glide.add(now, 0, 120)
	glide.add(now.Add(time.Millisecond), 0, 120)

	next, active := glide.step(now.Add(readerWheelDuration+time.Millisecond), 0)
	if next != 240 || active {
		t.Fatalf("accumulated wheel ended at %g, active=%v, want 240 and inactive", next, active)
	}
	glide.settle(next, active)

	glide.add(now, 0, 120)
	next, active = glide.step(now.Add(readerWheelDuration/3), 0)
	if next <= 0 || next >= 120 || !active {
		t.Fatalf("wheel before reversal moved to %g, active=%v", next, active)
	}
	glide.settle(next, active)

	reversedAt := now.Add(readerWheelDuration / 2)
	glide.add(reversedAt, next, -120)
	reversed, active := glide.step(reversedAt, next)
	if reversed != next || !active {
		t.Fatalf("reversed wheel moved at once to %g from %g, active=%v", reversed, next, active)
	}
}

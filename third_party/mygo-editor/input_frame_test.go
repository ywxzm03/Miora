package editor

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestReplacementContentStaysMountedWhenEditedAbove(t *testing.T) {
	st, tt := inputFrameEditor(t, CursorNone)
	st.Buffer.Set("prose\ncell")
	st.Select(len("prose"), len("prose"))
	mounts := 0
	st.SetReplacements([]Replacement{{
		Start: len("prose\n"), End: len("prose\ncell"),
		KeepContentOnMove: true,
		Content:           func(_ ui.Element, _ Replacement) { mounts++ },
	}})
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if mounts != 1 {
		t.Fatalf("editing above the cell mounted it %d times, want 1", mounts)
	}
	st.Buffer.Edit(Edit{Start: len("pro\n"), End: len("pro\nc"), Text: "C"})
	tt.Frame()
	if mounts != 2 {
		t.Fatalf("editing the replaced range mounted it %d times, want 2", mounts)
	}
}

func TestContentKeyKeepsBlocksAndReplacementsMountedAcrossReset(t *testing.T) {
	st, tt := inputFrameEditor(t, CursorNone)
	st.Buffer.Set("prose\nwidget\nblock")
	st.Select(len("prose"), len("prose"))
	replMounts, blockMounts := 0, 0
	var lastRepl Replacement
	apply := func(key string) {
		snap := st.Buffer.Snapshot()
		line1Start, line1End := snap.LineStart(1), snap.LineEnd(1)
		st.SetReplacements([]Replacement{{
			Start: line1Start, End: line1End,
			Width:      40,
			ContentKey: key,
			Content: func(_ ui.Element, r Replacement) {
				replMounts++
				lastRepl = r
			},
		}})
		st.SetBlocks([]Block{{
			Line:       2,
			Height:     30,
			ContentKey: key,
			Content:    func(_ ui.Element, _ Block) { blockMounts++ },
		}})
	}
	apply("v1")
	tt.Frame()
	if replMounts != 1 || blockMounts != 1 {
		t.Fatalf("initial mounts = (%d, %d), want (1, 1)", replMounts, blockMounts)
	}
	// Editing above and resetting with the same ContentKey keeps elements mounted.
	tt.Type("XYZ")
	apply("v1")
	tt.Frame()
	if replMounts != 1 || blockMounts != 1 {
		t.Fatalf("same-key reset mounted (%d, %d) times, want (1, 1)", replMounts, blockMounts)
	}
	if start, _, ok := lastRepl.Current(); !ok || start != len("proseXYZ\n") {
		t.Fatalf("Current() = (%d, %t), want %d", start, ok, len("proseXYZ\n"))
	}
	// Changing ContentKey remounts cleanly.
	apply("v2")
	tt.Frame()
	if replMounts != 2 || blockMounts != 2 {
		t.Fatalf("changed-key reset mounted (%d, %d) times, want (2, 2)", replMounts, blockMounts)
	}
}

func TestEditMenuCommandPaintsOnNextFrame(t *testing.T) {
	for _, command := range []string{"undo", "redo", "selectAll"} {
		t.Run(command, func(t *testing.T) {
			st, tt := inputFrameEditor(t, CursorNone)
			tt.Type("edit")
			if command == "redo" {
				tt.Key(ui.Cmd, ui.KeyZ)
			}
			before := tt.Image()
			if !st.ed.Command(command, true) {
				t.Fatalf("edit menu command %s was declined", command)
			}
			tt.Frame()
			if bytes.Equal(before.Pix, tt.Image().Pix) {
				t.Fatalf("%s left the previous frame on screen", command)
			}
		})
	}
}

func TestNavigationShowsCaretAfterBlink(t *testing.T) {
	for _, action := range []struct {
		name string
		run  func(*State, *ui.Tester)
	}{
		{"arrow", func(_ *State, tt *ui.Tester) { tt.Key(0, ui.KeyLeft) }},
		{"undo", func(_ *State, tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyZ) }},
		{"redo", func(_ *State, tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyY) }},
		{"text-selection", func(st *State, tt *ui.Tester) {
			st.ed.SetTextSelection(ui.TextInputRange{Start: 1, End: 1})
			tt.Frame()
		}},
	} {
		t.Run(action.name, func(t *testing.T) {
			st, tt := inputFrameEditor(t, CursorBar)
			tt.Type("edit")
			if action.name == "redo" {
				tt.Key(ui.Cmd, ui.KeyZ)
			}
			tt.Advance(500 * time.Millisecond)
			if st.ed.caretsOn {
				t.Fatal("caret must be in the hidden phase before input")
			}
			before := tt.Image()
			action.run(st, tt)
			if !st.ed.caretsOn || bytes.Equal(before.Pix, tt.Image().Pix) {
				t.Fatal("the next frame did not show the caret")
			}
		})
	}
}

func TestPointerShowsCaretAfterBlink(t *testing.T) {
	for _, action := range []struct {
		name string
		run  func(*ui.Tester, ui.Point)
	}{
		{"click", (*ui.Tester).ClickAt},
		{"press", func(tt *ui.Tester, p ui.Point) { tt.PressButton(p, 0, 1) }},
	} {
		t.Run(action.name, func(t *testing.T) {
			st, tt := inputFrameEditor(t, CursorBar)
			const offset = 6
			caret, ok := st.Rect(offset)
			if !ok {
				t.Fatal("target caret is outside the editor")
			}
			p := ui.Point{X: caret.X, Y: caret.Y + caret.H/2}
			tt.MoveTo(p)
			tt.Advance(blinkInterval)
			if st.ed.caretsOn {
				t.Fatal("caret must be in the hidden phase before input")
			}
			x, y := int(p.X), int(p.Y)
			before := tt.Image().RGBAAt(x, y)
			action.run(tt, p)
			if got := st.Cursor(); got != offset {
				t.Fatalf("pointer placed cursor at %d, want %d", got, offset)
			}
			if tt.Image().RGBAAt(x, y) == before {
				t.Fatal("pointer moved the caret but the next frame did not draw it")
			}
		})
	}
}

func inputFrameEditor(t *testing.T, cursor CursorShape) (*State, *ui.Tester) {
	t.Helper()
	st := &State{Buffer: NewBuffer("plain text"), CursorShape: cursor,
		Bindings: []Binding{{Mods: ui.Cmd, Key: ui.KeyY, Command: Redo}},
	}
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
	}, 320, 100)
	t.Cleanup(tt.Close)
	return st, tt
}

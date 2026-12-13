package editor

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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

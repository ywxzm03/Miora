package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLiveReaderTableCompactsSkippedBlankLinesAbove(t *testing.T) {
	const prose = "后续正文"
	const table = "| 表头 | 表头 |\n| --- | --- |\n|  |  |\n"
	gap := func(blankLines int) float32 {
		t.Helper()
		before := prose + strings.Repeat("\n", blankLines+1)
		source := before + table
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(0, 0)
		tt.Frame()
		field, fieldOK := tt.AccessByRole(ui.RoleTextField, "")
		text, textOK := st.Rect(0)
		cells := liveTableCells(tt)
		if !fieldOK || !textOK || len(cells) != 4 {
			t.Fatal("prose or table geometry is missing")
		}
		spacing := cells[0].Bounds.Y - (field.Bounds.Y + text.Y + text.H)
		tt.Key(0, ui.KeyDown)
		if snap := st.Buffer.Snapshot(); snap.LineOf(st.Cursor()) != blankLines+1 || snap.String() != source {
			t.Fatalf("Down did not move directly to the header: caret %d, source %q", st.Cursor(), snap.String())
		}
		return spacing
	}
	if single, multiple := gap(1), gap(3); abs(single-multiple) > 2 {
		t.Fatalf("space above table with three skipped blanks = %g, want compact gap %g", multiple, single)
	}
}

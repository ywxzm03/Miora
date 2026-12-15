package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLiveReaderEnterLeavesLastTableRow(t *testing.T) {
	const header = "| A | B |\n| --- | --- |"
	table := header + "\n|  | " + strings.Repeat("正文", 60) + " |"
	for _, test := range []struct {
		name, table, suffix, after string
		column                     int
	}{
		{name: "empty cell before prose", table: table, suffix: "\n\n后文", after: "后文"},
		{name: "wrapped cell before prose", table: table, suffix: "\n\n后文", after: "后文", column: 1},
		{name: "empty cell at end of file", table: table},
		{name: "filled cell with one trailing newline", table: table, suffix: "\n", column: 1},
		{name: "reuse existing blank line", table: table, suffix: "\n\n", column: 1},
		{name: "header only", table: header, column: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt := openLiveReader(t, test.table+test.suffix)
			st := a.ActiveTab().Editor
			cells := liveTableCells(tt)
			if len(cells) < 2 {
				t.Fatal("table is missing")
			}
			tt.ClickAt(cells[len(cells)-2+test.column].Bounds.Center())
			tt.Key(0, ui.KeyEnter)

			prefix := test.table + "\n\n"
			if got := st.Buffer.String(); got != prefix+test.after || st.Cursor() != len(prefix) {
				t.Fatalf("Enter produced %q at %d, want %q at %d", got, st.Cursor(), prefix+test.after, len(prefix))
			}
			tt.Type("新正文")
			if got, want := st.Buffer.String(), prefix+"新正文"+test.after; got != want {
				t.Fatalf("typing after Enter produced %q, want %q", got, want)
			}
			if got := len(liveTableCells(tt)); got != len(cells) {
				t.Fatalf("typing prose changed cell count from %d to %d", len(cells), got)
			}
		})
	}
}

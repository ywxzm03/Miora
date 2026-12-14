package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLiveReaderTableContextMenu(t *testing.T) {
	const before = "前文\n\n"
	const header = "| A | B |\n| :--- | ---: |\n"
	const first = "| **甲** | 乙 |\n"
	const second = "| 丙 | 丁\\|戊 |\n"
	const after = "\n后文"
	const table = header + first + second
	const empty = "| | |\n"
	const source = before + table + after

	for _, test := range []struct {
		label string
		cell  int
		item  string
		want  string
	}{
		{label: "向上增加一行", cell: 3, want: before + header + empty + first + second + after},
		{label: "向上增加一行", cell: 1, want: before + empty + "| :--- | ---: |\n| A | B |\n" + first + second + after},
		{label: "向下增加一行", cell: 3, want: before + header + first + empty + second + after},
		{label: "向左增加一列", cell: 3, want: before + "| A | | B |\n| :--- | --- | ---: |\n| **甲** | | 乙 |\n| 丙 | | 丁\\|戊 |\n" + after},
		{label: "向右增加一列", cell: 3, want: before + "| A | B | |\n| :--- | ---: | --- |\n| **甲** | 乙 | |\n| 丙 | 丁\\|戊 | |\n" + after},
		{label: "删除当前行", cell: 3, want: before + header + second + after},
		{label: "删除当前列", cell: 2, want: before + "| B |\n| ---: |\n| 乙 |\n| 丁\\|戊 |\n" + after},
		{label: "删除表格", cell: 3, want: before + strings.TrimPrefix(after, "\n")},
		{label: "列对齐方式", cell: 3, item: "居中对齐", want: before + strings.Replace(table, "---:", ":---:", 1) + after},
	} {
		t.Run(test.label, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("live editor is missing")
			}
			prose, ok := st.Rect(0)
			if !ok {
				t.Fatal("preceding prose has no layout")
			}
			tt.ClickAt(ui.Point{X: field.Bounds.X + prose.X, Y: field.Bounds.Y + prose.Y + prose.H/2})
			cells := liveTableCells(tt)
			if len(cells) != 6 {
				t.Fatalf("table has %d visible cells, want 6", len(cells))
			}
			tt.RightClickAt(cells[test.cell].Bounds.Center())
			tt.Advance(250 * time.Millisecond)
			assertDrawnMenu(t, tt, []string{
				"向上增加一行", "向下增加一行", "向左增加一列", "向右增加一列",
				"列对齐方式", "删除当前行", "删除当前列", "删除表格",
			})
			item := test.label
			if test.item != "" {
				if err := tt.Hover(test.label); err != nil {
					t.Fatal(err)
				}
				tt.Advance(500 * time.Millisecond)
				item = test.item
			}
			if err := tt.Click(item); err != nil {
				t.Fatal(err)
			}
			if got := st.Buffer.String(); got != test.want {
				t.Fatalf("source after %s = %q, want %q", item, got, test.want)
			}
			if _, ok := tt.AccessByRole(ui.RoleMenu, ""); ok {
				t.Fatal("menu stayed open after applying an action")
			}
			if test.label != "删除表格" && (st.Cursor() < len(before) || st.Cursor() >= len(test.want)-len(after)) {
				t.Fatalf("caret outside table after %s: %d", item, st.Cursor())
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("one undo after %s restored %q, want %q", item, got, source)
			}
		})
	}
}

func TestLiveReaderTableMenuWithOneColumn(t *testing.T) {
	const source = "前文\n\n| 表头 |\n| --- |\n| 正文 |"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	cells := liveTableCells(tt)
	if len(cells) != 2 {
		t.Fatalf("table has %d visible cells, want 2", len(cells))
	}
	tt.ClickAt(cells[1].Bounds.Center())
	tt.RightClickAt(cells[1].Bounds.Center())
	tt.Advance(250 * time.Millisecond)
	column, ok := tt.AccessByRole(ui.RoleMenuItem, "删除当前列")
	if !ok || !column.Disabled {
		t.Fatal("deleting the only column should be disabled")
	}
	tt.Key(0, ui.KeyEscape)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("dismissing the menu changed the document to %q", got)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Type("文")
	if got, want := st.Buffer.String(), strings.Replace(source, "正文", "正文文", 1); got != want {
		t.Fatalf("typing after menu dismissal = %q, want %q", got, want)
	}

	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	prose, shown := st.Rect(0)
	if !ok || !shown {
		t.Fatal("preceding prose has no layout")
	}
	tt.RightClickAt(ui.Point{X: field.Bounds.X + prose.X, Y: field.Bounds.Y + prose.Y + prose.H/2})
	if tt.SystemMenu() == nil {
		t.Fatal("right-clicking prose should open the standard editor menu")
	}
}

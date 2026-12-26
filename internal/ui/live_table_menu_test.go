package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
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
				"列对齐方式", "复制表格", "删除当前行", "删除当前列", "删除表格",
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

func TestLiveReaderTableCopyAndPaste(t *testing.T) {
	const table = "| 字段 | 长度 | 说明 |\n| :--- | :---: | ---: |\n| **协议版本** | 1 字节 | 当前为 0 |\n| 地址 | 不定 | 目标地址 |"
	const source = "前文\n\n" + table + "\n\n后文\n"

	t.Run("context_menu_copy_table_and_paste_in_miora", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		cells := liveTableCells(tt)
		if len(cells) != 9 {
			t.Fatalf("table has %d cells, want 9", len(cells))
		}
		tt.RightClickAt(cells[4].Bounds.Center())
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click("复制表格"); err != nil {
			t.Fatal(err)
		}
		if got := tt.Clipboard(); got != table {
			t.Fatalf("context menu copied %q, want %q", got, table)
		}
		if got := st.Buffer.String(); got != source {
			t.Fatalf("copying table modified buffer: %q", got)
		}

		// Paste at the end of a non-empty paragraph line: must separate cleanly and render as a second table.
		afterPos := strings.Index(source, "后文") + len("后文")
		st.Select(afterPos, afterPos)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Frame()
		want := "前文\n\n" + table + "\n\n后文\n\n" + table + "\n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("pasting table at paragraph end =\n%q\nwant:\n%q", got, want)
		}
		if got := len(liveTableCells(tt)); got != 18 {
			t.Fatalf("rendered cells after pasting second table = %d, want 18", got)
		}

		// One undo removes the entire pasted table cleanly.
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		if got := st.Buffer.String(); got != source {
			t.Fatalf("undo after pasting table = %q, want %q", got, source)
		}
	})

	t.Run("drag_select_whole_table_and_cmd_c", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		cells := liveTableCells(tt)
		if len(cells) != 9 {
			t.Fatalf("table has %d cells, want 9", len(cells))
		}
		first := cells[0].Bounds
		last := cells[len(cells)-1].Bounds
		tt.Drag(
			ui.Point{X: first.X + 2, Y: first.Center().Y},
			ui.Point{X: last.X + last.W - 2, Y: last.Center().Y},
		)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); got != table {
			t.Fatalf("drag-select Cmd+C copied %q, want %q", got, table)
		}

		// Paste into an empty document and verify full rendering.
		st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: ""})
		st.Select(0, 0)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Frame()
		if got := st.Buffer.String(); got != table {
			t.Fatalf("pasting copied table into empty doc = %q, want %q", got, table)
		}
		if got := len(liveTableCells(tt)); got != 9 {
			t.Fatalf("pasted table rendered %d cells, want 9", got)
		}
	})

	t.Run("header_only_and_quoted_table_selection_copy", func(t *testing.T) {
		const headerOnly = "| A | B |\n| --- | --- |\n"
		a, tt := openLiveReader(t, headerOnly)
		st := a.ActiveTab().Editor
		st.Select(strings.Index(headerOnly, "A"), strings.Index(headerOnly, "B")+1)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyC)
		if got, want := tt.Clipboard(), strings.TrimSuffix(headerOnly, "\n"); got != want {
			t.Fatalf("header-only selection copy = %q, want %q", got, want)
		}

		const quoted = "> | A | B |\n> | --- | --- |\n> | 1 | 2 |\n"
		a2, tt2 := openLiveReader(t, quoted)
		st2 := a2.ActiveTab().Editor
		st2.Select(strings.Index(quoted, "A"), strings.Index(quoted, "2")+1)
		tt2.Frame()
		tt2.Key(ui.Cmd, ui.KeyC)
		const wantPlain = "| A | B |\n| --- | --- |\n| 1 | 2 |"
		if got := tt2.Clipboard(); got != wantPlain {
			t.Fatalf("quoted table selection copy = %q, want %q", got, wantPlain)
		}
	})

	t.Run("blue_selected_table_cmd_c", func(t *testing.T) {
		a, tt := openLiveReader(t, table+"\n")
		st := a.ActiveTab().Editor
		st.Select(len(table)+1, len(table)+1)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if !tableHasBlueOutline(tt) {
			t.Fatal("Backspace below table did not select table")
		}
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); got != table {
			t.Fatalf("Cmd+C on blue-selected table copied %q, want %q", got, table)
		}
		if !tableHasBlueOutline(tt) {
			t.Fatal("Cmd+C cleared blue table selection")
		}
	})

	t.Run("paste_table_between_paragraphs_and_into_code_block", func(t *testing.T) {
		const between = "前文\n\n后文\n"
		a, tt := openLiveReader(t, between)
		st := a.ActiveTab().Editor
		tt.SetClipboard(table)
		at := len("前文\n")
		st.Select(at, at)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Frame()
		want := "前文\n\n" + table + "\n\n后文\n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("pasting between paragraphs =\n%q\nwant:\n%q", got, want)
		}
		if got := len(liveTableCells(tt)); got != 9 {
			t.Fatalf("pasted table between paragraphs rendered %d cells, want 9", got)
		}

		// Inside a fenced code block, pasting raw table text stays verbatim without extra blank lines.
		const fenced = "```md\n\n```\n"
		a2, tt2 := openLiveReader(t, fenced)
		st2 := a2.ActiveTab().Editor
		tt2.SetClipboard(table)
		codeAt := len("```md\n")
		st2.Select(codeAt, codeAt)
		tt2.Frame()
		tt2.Key(ui.Cmd, ui.KeyV)
		if got, wantCode := st2.Buffer.String(), "```md\n"+table+"\n```\n"; got != wantCode {
			t.Fatalf("pasting table inside code block = %q, want %q", got, wantCode)
		}
	})

	t.Run("html_table_context_menu_and_paste", func(t *testing.T) {
		const htmlTable = "<table>\n<tr><th>甲</th><th>乙</th></tr>\n<tr><td>1</td><td>2</td></tr>\n</table>"
		a, tt := openLiveReader(t, htmlTable+"\n\n后文\n")
		st := a.ActiveTab().Editor
		tbl, ok := tt.AccessByRole(ui.RoleTable, "")
		if !ok {
			t.Fatal("HTML table is not rendered")
		}
		tt.RightClickAt(tbl.Bounds.Center())
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click("复制表格"); err != nil {
			t.Fatal(err)
		}
		if got := tt.Clipboard(); got != htmlTable {
			t.Fatalf("HTML table copy = %q, want %q", got, htmlTable)
		}
		end := st.Buffer.Len()
		st.Select(end, end)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Frame()
		if got := strings.Count(st.Buffer.String(), "<table>"); got != 2 {
			t.Fatalf("pasted HTML table count = %d, source=%q", got, st.Buffer.String())
		}
	})
}

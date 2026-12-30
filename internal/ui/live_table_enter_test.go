package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

func TestLiveReaderEnterLeavesLastTableRow(t *testing.T) {
	const header = "| A | B |\n| --- | --- |"
	table := header + "\n|  | " + strings.Repeat("正文", 60) + " |"
	for _, test := range []struct {
		name, table, suffix, after string
		column                     int
	}{
		{name: "empty cell before prose", table: table, suffix: "\n\n后文", after: "\n后文"},
		{name: "wrapped cell before prose", table: table, suffix: "\n\n后文", after: "\n后文", column: 1},
		{name: "empty cell at end of file", table: table},
		{name: "filled cell with one trailing newline", table: table, suffix: "\n", column: 1},
		{name: "reuse existing blank line", table: table, suffix: "\n\n", column: 1},
		{name: "reuse a writable blank before prose", table: table, suffix: "\n\n\n后文", after: "\n后文"},
		{name: "before a heading without a separator", table: table, suffix: "\n# 后文", after: "\n# 后文"},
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
			row, visible := st.Rect(st.Cursor())
			field, found := tt.AccessByRole(ui.RoleTextField, "")
			afterEnter := liveTableCells(tt)
			if !visible || !found || len(afterEnter) != len(cells) {
				t.Fatal("caret or table geometry is missing after Enter")
			}
			last := afterEnter[len(afterEnter)-1].Bounds
			gap := field.Bounds.Y + row.Y - (last.Y + last.H)
			if gap < 0 || gap >= row.H {
				t.Fatalf("caret row is not immediately below the table: gap %g, row %+v, cell %+v", gap, row, last)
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

func TestLiveReaderDeleteOnBlankLineAfterTableRemovesTable(t *testing.T) {
	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	} {
		t.Run(key.name, func(t *testing.T) {
			const table = "| A | B |\n| --- | --- |\n|  |  |\n"
			a, tt := openLiveReader(t, table+"\n")
			st := a.ActiveTab().Editor
			st.Select(len(table), len(table))
			tt.Frame()
			if tableHasBlueOutline(tt) {
				t.Fatal("table was selected before Delete")
			}
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != table+"\n" {
				t.Fatalf("first delete below table = %q, want %q", got, table+"\n")
			}
			if got := len(liveTableCells(tt)); got != 4 {
				t.Fatalf("table has %d cells after first delete, want 4", got)
			}
			tt.Frame()
			if !tableHasBlueOutline(tt) {
				t.Fatal("first delete did not select the table with a blue outline")
			}
			tt.Advance(time.Second)
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != "" || st.Cursor() != 0 {
				t.Fatalf("delete below table = %q at %d, want empty at 0", got, st.Cursor())
			}
		})
	}

	t.Run("header only before prose", func(t *testing.T) {
		const header = "| A | B |\n| --- | --- |\n"
		const source = header + "\nAfter\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(len(header), len(header))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("first delete below header-only table = %q, want %q", got, source)
		}
		if got := len(liveTableCells(tt)); got != 2 {
			t.Fatalf("header-only table has %d cells after first delete, want 2", got)
		}
		tt.Advance(time.Second)
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != "After\n" {
			t.Fatalf("delete below header-only table = %q, want %q", got, "After\n")
		}
	})

	t.Run("moves caret to the line where the table was", func(t *testing.T) {
		const before = "前文\n\n"
		const table = "| A | B |\n| --- | --- |\n|  |  |\n"
		const source = before + table + "\n后文\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		tableTop := float32(st.LineTop(2)) + liveTableMargin
		proseCaret, _ := st.Rect(0)
		textInset := proseCaret.Y - float32(st.LineTop(0)-st.ScrollY())
		st.Select(len(before+table), len(before+table))
		tt.Frame()
		tt.Key(0, ui.KeyDelete)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("first delete below table = %q, want %q", got, source)
		}
		tt.Advance(time.Second)
		tt.Key(0, ui.KeyDelete)
		want := len("前文\n")
		if got := st.Cursor(); got != want {
			t.Fatalf("caret after deleting table = %d, want %d at the start of the blank line", got, want)
		}
		tt.Advance(500 * time.Millisecond)
		r, ok := st.Rect(st.Cursor())
		if !ok || abs(r.X-proseCaret.X) > 1 || abs(r.Y+float32(st.ScrollY())-textInset-tableTop) > 1 {
			t.Fatalf("caret after deleting table = %v, want an editable line at the original top-left", r)
		}
	})

	t.Run("enter restores editing below selected table", func(t *testing.T) {
		const table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
		for _, tc := range []struct{ name, source string }{
			{"trailing newline", table + "\n"}, {"before prose", table + "\n\n后续正文"}, {"after prose", "前文\n\n" + table + "\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				source := tc.source
				a, tt := openLiveReader(t, source)
				st := a.ActiveTab().Editor
				at := len(source)
				if tail := strings.Index(source, "\n后续正文"); tail >= 0 {
					at = tail
				}
				st.Select(at, at)
				tt.Frame()
				tt.Key(0, ui.KeyBackspace)
				tt.Frame()
				if !tableHasBlueOutline(tt) {
					t.Fatal("first delete did not select table")
				}
				if st.CursorShape != editor.CursorNone {
					t.Fatal("caret is visible on selected table")
				}
				tt.Key(0, ui.KeyEnter)
				if tableHasBlueOutline(tt) || st.CursorShape == editor.CursorNone || st.Cursor() != at || st.Buffer.String() != source {
					t.Fatalf("Enter left source %q and caret %d, want unchanged source and a visible caret at %d", st.Buffer.String(), st.Cursor(), at)
				}
				tt.Type("新")
				if got := st.Buffer.String(); !strings.HasPrefix(got, source[:at]) || !strings.Contains(got[at:], "新") {
					t.Fatalf("Enter did not restore editing below selected table: %q", got)
				}
				if got := len(liveTableCells(tt)); got != 4 {
					t.Fatalf("typing below table expanded cell count to %d, want 4: %q", got, st.Buffer.String())
				}
			})
		}
	})
}

func TestLiveReaderTypingDirectlyBelowTableStaysProse(t *testing.T) {
	const table = "| 字段 | 长度 | 说明 |\n| --- | --- | --- |\n| 地址 | 不定 | 目标地址 |"
	for _, tc := range []struct {
		name   string
		source string
		at     int
		want   string
	}{
		{
			name:   "eof_single_newline",
			source: table + "\n",
			at:     len(table) + 1,
			want:   table + "\n\n发",
		},
		{
			name:   "blank_separator_before_prose",
			source: table + "\n\n后文",
			at:     len(table) + 1,
			want:   table + "\n\n发\n后文",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(tc.at, tc.at)
			tt.Frame()
			tt.Compose("fa", len("fa"))
			tt.Type("发")
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("typing below table = %q, want %q", got, tc.want)
			}
			if got := len(liveTableCells(tt)); got != 6 {
				t.Fatalf("table cell count after typing prose = %d, want 6", got)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != tc.source {
				t.Fatalf("undo = %q, want %q", got, tc.source)
			}
		})
	}
}

func TestLiveReaderDeleteBelowExtraBlankLinesKeepsTable(t *testing.T) {
	const table = "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, table)
	st := a.ActiveTab().Editor
	cells := liveTableCells(tt)
	tt.ClickAt(cells[len(cells)-1].Bounds.Center())
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	if got, want := st.Buffer.String(), table+"\n\n"; got != want {
		t.Fatalf("source after Enter twice = %q, want %q", got, want)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != table {
		t.Fatalf("source after deleting two blank lines = %q, want %q", got, table)
	}
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells after deleting blank lines, want 4", got)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != table {
		t.Fatalf("first delete below table = %q, want %q", got, table)
	}
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells after first delete, want 4", got)
	}
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != "" {
		t.Fatalf("source after deleting table = %q, want empty", got)
	}
	if got := len(liveTableCells(tt)); got != 0 {
		t.Fatalf("table still has %d cells after deleting it", got)
	}
}

func tableHasBlueOutline(tt *ui.Tester) bool {
	img := tt.Image()
	bounds := img.Bounds()
	blue := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := img.RGBAAt(x, y)
			// 区分真实表格蓝色高亮边框（#2563EB）与 Windows ClearType 子像素边缘青色伪影
			if pixel.B > 190 && int(pixel.B)-int(pixel.R) > 130 && int(pixel.B)-int(pixel.G) > 90 {
				blue++
				if blue >= 40 {
					return true
				}
			}
		}
	}
	return false
}

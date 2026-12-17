package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

func TestLiveReaderTableHeaderFillsToTopBorder(t *testing.T) {
	const source = "前文\n\n| | |\n| --- | --- |\n| | |\n"
	a, tt := openLiveReader(t, source)
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	st := a.ActiveTab().Editor
	top := int(field.Bounds.Y + float32(st.LineTop(2)-st.ScrollY()))
	x := int(field.Bounds.X + st.TextX() + 40)
	frame := tt.Image()
	paper := frame.RGBAAt(x, top-1)
	beforeHeader := frame.RGBAAt(x, top+2)
	header := frame.RGBAAt(x, top+20)
	if paper == header || beforeHeader != paper {
		t.Fatalf("expected paper above table: paper=%v before header=%v header=%v", paper, beforeHeader, header)
	}
	if got := frame.RGBAAt(x, top+10); got != header {
		t.Fatalf("fill immediately below table border = %v, want header gray %v", got, header)
	}
}

func TestLiveReaderWideTableScrollsWithoutMovingProse(t *testing.T) {
	var headings, divider, cells []string
	for column := range 16 {
		headings = append(headings, fmt.Sprintf("列 %02d", column))
		divider = append(divider, "---")
		cells = append(cells, strings.Repeat("纵向换行", 6)+fmt.Sprintf("内容%02d", column))
	}
	table := strings.Join(headings, " | ") + "\n" + strings.Join(divider, " | ") + "\n" + strings.Join(cells, " | ")
	source := "上方正文\n\n" + table + "\n\n下方正文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	header := strings.Index(source, headings[0])
	tail := strings.Index(source, "内容15")
	first, _ := st.Rect(header)
	proseBefore, _ := st.Rect(0)
	style, ok := liveLineStyle(st, 2)
	if !ok || style.ClipWidth <= 0 {
		t.Fatalf("wide table has no horizontal viewport: %+v", style)
	}
	body, ok := liveLineStyle(st, 4)
	if !ok || body.LineHeight < 2*st.LineHeight {
		t.Fatalf("body did not wrap within its columns: %+v", body)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	tt.Scroll(ui.Point{X: field.Bounds.X + first.X + 25, Y: field.Bounds.Y + first.Y + first.H/2}, 4000, 0)
	tt.Frame()
	scrolled, _ := st.Rect(header)
	proseAfter, _ := st.Rect(0)
	if scrolled.X >= first.X || proseAfter != proseBefore {
		t.Fatalf("scroll moved table by %.1f and prose by %.1f", scrolled.X-first.X, proseAfter.X-proseBefore.X)
	}
	st.Select(tail, tail)
	tt.Frame()
	last, _ := st.Rect(tail)
	if last.X < first.X || last.X >= first.X+style.ClipWidth {
		t.Fatalf("last column caret at %.1f is outside table viewport", last.X)
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + last.X, Y: field.Bounds.Y + last.Y + last.H/2})
	tt.Type("新")
	if got := st.Buffer.String(); !strings.Contains(got, "新内容15") {
		t.Fatalf("editing the scrolled cell produced %q", got)
	}
}

func TestLiveReaderRendersImageAndCompactEmptyCellInTable(t *testing.T) {
	a, tt, image := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const header = "图片 | 空白 | 右栏\n--- | --- | ---\n"
	source := header + "|" + image + "||右侧内容|"
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: source})
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "测试图片")
		return ok
	})
	cells := liveTableCells(tt)
	if len(cells) != 6 || cells[2].Bounds.X != cells[5].Bounds.X {
		t.Fatalf("empty cell displaced the right column: %+v", cells)
	}
	st.Select(len(header)+1, len(header)+1)
	tt.Frame()
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "测试图片")
		return ok
	})
	tt.ClickAt(cells[4].Bounds.Center())
	tt.Type("新")
	if got := st.Buffer.String(); !strings.HasSuffix(got, "|新|右侧内容|") {
		t.Fatalf("editing an empty cell left %q", got)
	}
}

func TestLiveReaderHTMLTableSpansAndBlockKeys(t *testing.T) {
	const table = "<table>\n<thead><tr><th>原生 HTML 表格</th><th>合并单元格</th></tr></thead>\n<tbody>\n<tr><td rowspan=\"2\">跨行内容</td><td>第一行</td></tr>\n<tr><td>第二行</td></tr>\n</tbody>\n</table>"
	const source = table + "\n\n表格后正文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	merged, mergedOK := tt.Find("跨行内容")
	first, firstOK := tt.Find("第一行")
	last, lastOK := tt.Find("第二行")
	if !mergedOK || !firstOK || !lastOK || merged.X >= first.X || merged.Y <= first.Y || merged.Y >= last.Y || last.X != first.X {
		t.Fatalf("merged cell and its two rows did not render as a grid: %v, %v, %v", merged, first, last)
	}
	tt.ClickAt(merged.Center())
	if st.Focused() && st.CursorShape != editor.CursorNone {
		t.Fatal("clicking an HTML table displayed the editor caret")
	}
	at := len(table) + 1
	st.Select(at, at)
	prose, _ := st.Rect(at)
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + prose.X, Y: field.Bounds.Y + prose.Y + prose.H/2})
	tt.Key(0, ui.KeyBackspace)
	if st.Buffer.String() != source || st.CursorShape != editor.CursorNone {
		t.Fatalf("first Delete changed source or left a visible caret: %q at %d", st.Buffer.String(), st.Cursor())
	}
	tt.Key(0, ui.KeyEnter)
	if st.Buffer.String() != source || st.Cursor() != at || st.CursorShape == editor.CursorNone {
		t.Fatalf("Enter did not restore the caret below the HTML table: %q at %d", st.Buffer.String(), st.Cursor())
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != "表格后正文" {
		t.Fatalf("second Delete left %q", got)
	}
}

func TestLiveReaderKeepsHTMLTableSeparator(t *testing.T) {
	const table = "<table>\n<tr><td>甲</td></tr>\n</table>"
	const prose = "后文"
	const source = table + "\n\n" + prose + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	if _, ok := tt.Find("甲"); !ok {
		t.Fatal("HTML table did not render")
	}
	at := len(table) + 2
	if _, ok := st.Rect(at); !ok {
		t.Fatal("prose after HTML table is not visible")
	}
	st.Select(len(table)+2, len(table)+2)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace removed the separator: %q", got)
	}
	if _, ok := tt.Find("甲"); !ok {
		t.Fatal("HTML table disappeared after Backspace")
	}
}

func TestLiveReaderMarkdownTableSeparator(t *testing.T) {
	const table = "| A | B |\n| --- | --- |\n| 1 | 2 |"
	const prose = "后文"
	const source = table + "\n\n" + prose + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells before edit, want 4", got)
	}
	st.Select(len(table)+2, len(table)+2)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace removed the Markdown table separator: %q", got)
	}
	if got := len(liveTableCells(tt)); got != 4 {
		t.Fatalf("table has %d cells after Backspace, want 4; source=%q", got, st.Buffer.String())
	}
	if _, ok := st.Rect(len(table) + 2); !ok {
		t.Fatalf("prose line is not visible after Backspace; source=%q", st.Buffer.String())
	}
}

func TestLiveReaderScrolledTableClicksAndMenuUseVisibleColumn(t *testing.T) {
	var headings, divider, cells []string
	for column := range 8 {
		headings = append(headings, fmt.Sprintf("列 %02d", column))
		divider = append(divider, "---")
		cells = append(cells, strings.Repeat("纵向换行", 6)+fmt.Sprintf("内容%02d", column))
	}
	table := strings.Join(headings, " | ") + "\n" + strings.Join(divider, " | ") + "\n" + strings.Join(cells, " | ")
	source := "前文\n\n" + table + "\n\n后文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	cellsBefore := liveTableCells(tt)
	if len(cellsBefore) == 0 {
		t.Fatal("table has no visible cells")
	}
	tt.Scroll(cellsBefore[0].Bounds.Center(), 4000, 0)
	tt.Frame()
	visible := liveTableCells(tt)
	if len(visible) < 8 {
		t.Fatalf("scrolled table shows %d cells, want both rows of the visible columns", len(visible))
	}
	lastCell := visible[len(visible)-1]
	if lastCell.Bounds.X <= cellsBefore[0].Bounds.X {
		t.Fatalf("last column did not scroll into view: %+v", lastCell)
	}
	tt.ClickAt(lastCell.Bounds.Center())
	tt.Type("新")
	got := st.Buffer.String()
	cellStart := strings.LastIndex(got, " | ")
	proseStart := strings.Index(got, "\n\n后文")
	if cellStart < 0 || proseStart < cellStart || !strings.Contains(got[cellStart+3:proseStart], "新") {
		t.Fatalf("clicking a scrolled cell edited the wrong column: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("undo restored %q, want %q", got, source)
	}
	tt.Frame()
	visible = liveTableCells(tt)
	lastCell = visible[len(visible)-1]
	tt.RightClickAt(lastCell.Bounds.Center())
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("删除当前列"); err != nil {
		t.Fatal(err)
	}
	got = st.Buffer.String()
	if strings.Contains(got, "列 07") || strings.Contains(got, "内容07") || !strings.Contains(got, "列 06") {
		t.Fatalf("context menu deleted the wrong column: %q", got)
	}
}

func TestLiveReaderScrolledTableWithActiveFirstCellUsesVisibleColumn(t *testing.T) {
	var headings, divider, cells []string
	for column := range 8 {
		headings = append(headings, fmt.Sprintf("列 %02d", column))
		divider = append(divider, "---")
		cells = append(cells, strings.Repeat("纵向换行", 6)+fmt.Sprintf("内容%02d", column))
	}
	table := strings.Join(headings, " | ") + "\n" + strings.Join(divider, " | ") + "\n" + strings.Join(cells, " | ")
	source := "前文\n\n" + table + "\n\n后文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	before := liveTableCells(tt)
	if len(before) == 0 {
		t.Fatal("table has no visible cells")
	}
	tt.ClickAt(before[0].Bounds.Center())
	tt.Frame()
	tt.Scroll(before[0].Bounds.Center(), 4000, 0)
	tt.Frame()
	visible := liveTableCells(tt)
	if len(visible) < 8 {
		t.Fatalf("scrolled table shows %d cells, want both rows of the visible columns", len(visible))
	}
	target := visible[len(visible)-1]
	point := ui.Point{X: target.Bounds.X + 3, Y: target.Bounds.Y + target.Bounds.H/2}
	tt.ClickAt(point)
	tt.Type("新")
	got := st.Buffer.String()
	cellStart := strings.LastIndex(got, " | ")
	proseStart := strings.Index(got, "\n\n后文")
	if cellStart < 0 || proseStart < cellStart || !strings.Contains(got[cellStart+3:proseStart], "新") {
		t.Fatalf("clicking a scrolled cell with the first cell active edited the wrong column: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("undo restored %q, want %q", got, source)
	}
	tt.Frame()
	visible = liveTableCells(tt)
	target = visible[len(visible)-1]
	tt.RightClickAt(ui.Point{X: target.Bounds.X + 3, Y: target.Bounds.Y + target.Bounds.H/2})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("删除当前列"); err != nil {
		t.Fatal(err)
	}
	got = st.Buffer.String()
	if strings.Contains(got, "列 07") || strings.Contains(got, "内容07") || !strings.Contains(got, "列 06") {
		t.Fatalf("context menu with the first cell active deleted the wrong column: %q", got)
	}
}

func TestLiveReaderWideTableScrollbarDrags(t *testing.T) {
	var headings, divider, cells []string
	for column := range 16 {
		headings = append(headings, fmt.Sprintf("列 %02d", column))
		divider = append(divider, "---")
		cells = append(cells, strings.Repeat("纵向换行", 6)+fmt.Sprintf("内容%02d", column))
	}
	table := strings.Join(headings, " | ") + "\n" + strings.Join(divider, " | ") + "\n" + strings.Join(cells, " | ")
	source := table + "\n\n正文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	header := strings.Index(source, headings[0])
	before := liveTableCells(tt)
	if len(before) == 0 {
		t.Fatal("table has no visible cells")
	}
	headerBefore, _ := st.Rect(header)
	prose := strings.Index(source, "正文")
	proseBefore, _ := st.Rect(prose)
	bottom := before[0].Bounds.Y
	for _, cell := range before {
		bottom = max(bottom, cell.Bounds.Y+cell.Bounds.H)
	}
	start := ui.Point{X: before[0].Bounds.X + 20, Y: bottom + 4}
	tt.Drag(start, ui.Point{X: start.X + 260, Y: start.Y})
	tt.Frame()
	after := liveTableCells(tt)
	headerAfter, _ := st.Rect(header)
	if len(after) == 0 || headerAfter.X >= headerBefore.X-100 {
		t.Fatalf("dragging the scrollbar did not scroll the table: header %.1f -> %.1f, after %+v", headerBefore.X, headerAfter.X, after)
	}
	proseAfter, _ := st.Rect(prose)
	if proseAfter != proseBefore {
		t.Fatalf("scrollbar drag moved prose from %+v to %+v", proseBefore, proseAfter)
	}
	target := after[len(after)-1]
	for i := len(after) - 1; i >= 0; i-- {
		if after[i].Bounds.W > 40 && after[i].Role == ui.RoleCell {
			target = after[i]
			break
		}
	}
	tt.ClickAt(ui.Point{X: target.Bounds.X + 12, Y: target.Bounds.Y + target.Bounds.H/2})
	tt.Type("新")
	got := st.Buffer.String()
	fields := strings.Split(strings.Split(got, "\n")[2], "|")
	edited := -1
	for column, cell := range fields {
		if strings.Contains(cell, "新") {
			edited = column
			break
		}
	}
	if edited <= 0 {
		t.Fatalf("editing after scrollbar drag changed column %d: %q", edited, got)
	}
}

func TestLiveReaderShortTableRowClickAndDelete(t *testing.T) {
	const table = "左栏 | 中栏 | 右栏\n:--- | :---: | ---:\n甲 | 乙 | 丙\n少字段 | 保留空格"
	const source = table + "\n\n表格后正文"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	cells := liveTableCells(tt)
	if len(cells) != 8 {
		t.Fatalf("short-row table has %d backed cells, want 8", len(cells))
	}
	// Click the unbacked 3rd column on the short row (align with header col 2 X and short row Y).
	col2 := cells[2].Bounds
	shortRow := cells[7].Bounds
	tt.ClickAt(ui.Point{X: col2.Center().X, Y: shortRow.Center().Y})
	tt.Frame()
	tt.Type("补齐")
	if got := st.Buffer.String(); !strings.Contains(got, "少字段 | 保留空格 |补齐 |") && !strings.Contains(got, "少字段 | 保留空格 | 补齐 |") {
		t.Fatalf("clicking empty trailing column edited wrong cell: %q", got)
	}
	// Undo back to the short row, then delete the whole table via two Backspaces below it (no panic during table motion).
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	at := len(table) + 1
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if st.Buffer.String() != source || st.CursorShape != editor.CursorNone {
		t.Fatalf("first Backspace did not select short-row table: %q cursor=%v", st.Buffer.String(), st.CursorShape)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(300 * time.Millisecond)
	if got := st.Buffer.String(); got != "表格后正文" {
		t.Fatalf("second Backspace on short-row table left %q, want %q", got, "表格后正文")
	}
}

func TestLiveReaderConsecutiveDeletesOnComplexTablesDoNotPanic(t *testing.T) {
	a, tt, image := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	source := `Markdown 表格验收

左栏 | 中栏 | 右栏
:--- | :---: | ---:
**加粗** | *斜体* | ` + "`行内代码`" + `
 | 换行<br>测试 | $\alpha+\beta=\gamma$
` + "`` `a \\| b` ``" + ` | ~~删除~~ | [链接](https://example.com)
图片 | ` + image + ` | 结束
少字段 | 保留空格

表格后正文

> 1. 深层引用与列表
>    - [x] 已完成
>      > | 引用内表格 | 转义竖线与代码 | 行内公式 |
>      > | :--- | :---: | ---: |
>      > | **单元格 1** | ` + "`` `a \\| b` ``" + ` vs ` + "`a \\| b`" + ` | $\alpha+\beta=\gamma$ |
>      > | 换行<br>测试 | ~~删除~~ + [链接](https://example.com) | $x_{i,j}^{(k)}$ |

<table>
  <thead>
    <tr><th>原生 HTML 表格</th><th>合并单元格</th></tr>
  </thead>
  <tbody>
    <tr><td rowspan="2">跨行内容</td><td>第一行</td></tr>
    <tr><td>第二行</td></tr>
  </tbody>
</table>

`
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: source})
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "测试图片")
		return ok
	})
	tt.SetReduceMotion(false)

	// Start at the blank line below the HTML table at EOF and press Backspace repeatedly.
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Frame()
	for range 30 {
		tt.Key(0, ui.KeyBackspace)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(400 * time.Millisecond)

	// Also delete rapidly below the first Markdown table (contains inline image + short row).
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: source})
	tt.Frame()
	at := strings.Index(source, "\n\n表格后正文") + 1
	st.Select(at, at)
	tt.Frame()
	for range 10 {
		tt.Key(0, ui.KeyBackspace)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(400 * time.Millisecond)
}

func TestLiveReaderTableInlineImageUsesProportionalSize(t *testing.T) {
	a, tt, image := openLiveImageFixture(t, false)
	st := a.ActiveTab().Editor
	const header = "左栏 | 中栏 | 右栏\n--- | --- | ---\n"
	source := header + "图片 | " + image + " | 结束"
	st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: source})
	var img ui.AccessInfo
	waitApp(t, tt, func() bool {
		var ok bool
		img, ok = tt.AccessByRole(ui.RoleImage, "测试图片")
		return ok && img.Bounds.W > 50 && img.Bounds.H > 30
	})
	if img.Bounds.W <= 50 || img.Bounds.H <= 30 {
		t.Fatalf("table inline image stayed too small: %+v", img.Bounds)
	}
}

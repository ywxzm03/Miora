package ui

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/settings"
)

func TestLiveReaderTripleClickSelectsToLineEnd(t *testing.T) {
	const source = "# 表格菜单验收\n\n正文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	snap := st.Buffer.Snapshot()
	at := strings.Index(source, "菜单")
	r, ok := st.Rect(at)
	if !ok {
		t.Fatal("heading is not laid out")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("editor is missing")
	}
	tt.ClickCount(ui.Point{X: field.Bounds.X + r.X + 2, Y: field.Bounds.Y + r.Y + r.H/2}, 3)
	if got, want := st.Selection(), (editor.Selection{Anchor: snap.LineStart(0), Head: snap.LineEnd(0)}); got != want {
		t.Errorf("triple click selection = %+v, want %+v", got, want)
	}
}

func TestLiveReaderTripleClickDragSelectsToParagraphEnd(t *testing.T) {
	const source = "# 标题\n\n第一段一\n第一段二\n\n后文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	snap := st.Buffer.Snapshot()
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("editor is missing")
	}
	point := func(at int) ui.Point {
		r, ok := st.Rect(at)
		if !ok {
			t.Fatalf("offset %d is not laid out", at)
		}
		return ui.Point{X: field.Bounds.X + r.X + 2, Y: field.Bounds.Y + r.Y + r.H/2}
	}
	from := point(strings.Index(source, "标题") + 1)
	to := point(strings.Index(source, "一段二") + 1)
	tt.PressButton(from, 0, 3)
	tt.MoveTo(to)
	tt.ReleaseButton(to, 0)
	if got, want := st.Selection(), (editor.Selection{Anchor: snap.LineStart(0), Head: snap.LineEnd(3)}); got != want {
		t.Errorf("triple-click drag selection = %+v, want %+v", got, want)
	}
}

func TestLiveReaderSelectionDoesNotPaintGrayBehindHeading(t *testing.T) {
	const heading = "HTML / CSS 图片菜单验收"
	const source = "# " + heading + "\n\n正文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(len(source), len(source))
	tt.Frame()
	before := tt.Image()

	start, end := len("# "), len("# "+heading)
	st.Select(start, end)
	tt.Advance(250 * time.Millisecond)
	field, fieldOK := tt.AccessByRole(ui.RoleTextField, "")
	left, leftOK := st.Rect(start)
	right, rightOK := st.Rect(end)
	if !fieldOK || !leftOK || !rightOK {
		t.Fatal("selected heading is missing its layout")
	}
	x := int(field.Bounds.X + (left.X+right.X)/2)
	top := int(field.Bounds.Y + left.Y)
	bottom := int(field.Bounds.Y + left.Y + left.H)
	after := tt.Image()
	for _, y := range []int{top - 4, bottom + 4} {
		if got, want := after.RGBAAt(x, y), before.RGBAAt(x, y); got != want {
			t.Errorf("highlight outside text at (%d, %d) = %v, want %v", x, y, got, want)
		}
	}
	pixel := after.RGBAAt(x, top+2)
	if int(pixel.B)-int(pixel.R) < 10 {
		t.Errorf("selection is not blue: %v", pixel)
	}
}

func TestLiveReaderTableCaretUsesCells(t *testing.T) {
	const source = "Before\n\n| HeaderA | HeaderB |\n| :--- | ---: |\n| AlphaCC | BravoDD |\n| AlphaEE | DeltaFF |\n| | EmptyLeft |\n| EmptyRight | |\n\nAfter\n"
	a, tt := openLiveReader(t, source)
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.FontFamily = settings.FontFamilySystem })
	tt.Frame()
	st := a.ActiveTab().Editor
	offset := func(word string, column int) int { return strings.Index(source, word) + column }
	for _, move := range []struct {
		name string
		from int
		key  ui.Key
		mods ui.Modifiers
		want int
	}{
		{"down in left column", offset("AlphaCC", 3), ui.KeyDown, 0, offset("AlphaEE", 3)},
		{"left column down to empty", offset("AlphaEE", 3), ui.KeyDown, 0, offset("| | EmptyLeft", 1)},
		{"right across row", offset("BravoDD", 7), ui.KeyRight, 0, offset("AlphaEE", 0)},
		{"left across row", offset("AlphaEE", 0), ui.KeyLeft, 0, offset("BravoDD", 7)},
		{"right out of table", offset("| EmptyRight | |", 14), ui.KeyRight, 0, offset("After", 0)},
		{"line start", offset("BravoDD", 3), ui.KeyHome, 0, offset("BravoDD", 0)},
		{"line end", offset("AlphaCC", 3), ui.KeyEnd, 0, offset("AlphaCC", 7)},
		{"tab", offset("AlphaCC", 2), ui.KeyTab, 0, offset("BravoDD", 0)},
		{"backtab", offset("BravoDD", 2), ui.KeyTab, ui.Shift, offset("AlphaCC", 0)},
	} {
		t.Run(move.name, func(t *testing.T) {
			st.Select(move.from, move.from)
			tt.Frame()
			tt.Key(move.mods, move.key)
			if got := st.Cursor(); got != move.want {
				t.Errorf("caret = %d, want %d", got, move.want)
			}
		})
	}
	t.Run("up in right column", func(t *testing.T) {
		from := offset("BravoDD", 4)
		st.Select(from, from)
		tt.Frame()
		fromRect, ok := st.Rect(from)
		if !ok {
			t.Fatal("source caret has no layout")
		}
		tt.Key(0, ui.KeyUp)
		got := st.Cursor()
		headerStart := offset("HeaderB", 0)
		headerEnd := headerStart + len("HeaderB")
		if got < headerStart || got > headerEnd {
			t.Fatalf("caret = %d, want inside HeaderB [%d, %d]", got, headerStart, headerEnd)
		}
		gotRect, ok := st.Rect(got)
		if !ok {
			t.Fatal("target caret has no layout")
		}
		gotDist := abs(gotRect.X - fromRect.X)
		for pos := headerStart; pos <= headerEnd; pos++ {
			if r, ok := st.Rect(pos); ok && abs(r.X-fromRect.X)+0.5 < gotDist {
				t.Errorf("caret = %d (x=%.1f) is farther from x=%.1f than %d (x=%.1f)", got, gotRect.X, fromRect.X, pos, r.X)
			}
		}
	})
	if got := st.Buffer.String(); got != source {
		t.Errorf("navigation changed source: %q", got)
	}
}

func TestLiveReaderTableCaretKeepsHorizontalGoal(t *testing.T) {
	const source = "| Header | Other |\n| --- | --- |\n| abcdef | right |\n| x | short |\n| abcdxy | long |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "abcdef") + 4
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if got, want := st.Cursor(), strings.Index(source, "| x ")+3; got != want {
		t.Errorf("caret in short cell = %d, want %d", got, want)
	}
	tt.Key(0, ui.KeyDown)
	if got, want := st.Cursor(), strings.Index(source, "abcdxy")+4; got != want {
		t.Errorf("caret after short cell = %d, want %d", got, want)
	}
}

func TestLiveReaderTableCaretKeepsGoalAcrossAlignedCells(t *testing.T) {
	const source = "| 左 | 中 | 右 |\n| :--- | :---: | ---: |\n| AlphaCC | BravoDD | CharlieFF |\n| 短 | 一段比较长的文字用来测试折行 | 尾 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "BravoDD") + len("BravoDD")
	st.Select(at, at)
	tt.Frame()
	from, ok := st.Rect(at)
	if !ok {
		t.Fatal("source caret has no layout")
	}
	tt.Key(0, ui.KeyDown)
	got := st.Cursor()
	targetStart := strings.Index(source, "一段比较长的文字用来测试折行")
	targetEnd := targetStart + len("一段比较长的文字用来测试折行")
	if got < targetStart || got > targetEnd {
		t.Fatalf("caret = %d, want inside centered cell [%d, %d]", got, targetStart, targetEnd)
	}
	to, ok := st.Rect(got)
	if !ok {
		t.Fatal("target caret has no layout")
	}
	// 中文字符宽度约 15px，跨字体时最近字符边界距目标 X 不超过半个字符宽且应为该视觉行最近点
	gotDist := abs(to.X - from.X)
	if gotDist > 10 {
		t.Errorf("caret moved from x %.1f to %.1f (dist %.1f > 10)", from.X, to.X, gotDist)
	}
	for pos := targetStart; pos <= targetEnd; {
		if r, ok := st.Rect(pos); ok && abs(r.Y-to.Y) <= 1 && abs(r.X-from.X)+0.5 < gotDist {
			t.Errorf("caret landed at x %.1f (dist %.1f), closer boundary exists at offset %d (x %.1f)", to.X, gotDist, pos, r.X)
		}
		if pos == targetEnd {
			break
		}
		_, size := utf8.DecodeRuneInString(source[pos:targetEnd])
		pos += size
	}
}

func TestLiveReaderTableClickUsesClickedColumn(t *testing.T) {
	const source = "| 左 | 中 | 右 |\n| --- | :---: | ---: |\n| alpha | BravoDD | CharlieFF |\n| alpha | DeltaEE | EchoGG |\n"
	for _, word := range []string{"BravoDD", "DeltaEE"} {
		t.Run(word, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(0, 0)
			tt.Frame()
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("editor is missing")
			}
			text, ok := tt.Find(word)
			if !ok {
				t.Fatal("middle cell is missing")
			}
			point := ui.Point{X: text.X + text.W/2, Y: text.Y + text.H/2}
			tt.ClickAt(point)
			got := st.Cursor()
			start := strings.Index(source, word)
			if got < start || got > start+len(word) {
				t.Fatalf("click placed the caret at %d, outside %s", got, word)
			}
			rect, ok := st.Rect(got)
			if !ok {
				t.Fatal("clicked caret has no layout")
			}
			if x := field.Bounds.X + rect.X; abs(x-point.X) > 18 {
				t.Errorf("caret x %.1f after clicking %.1f", x, point.X)
			}
		})
	}
}

func TestLiveReaderTableVerticalEntersCaretColumn(t *testing.T) {
	const prose = "前文前文前文前文前文前文前文前文前文前文前文前文前文前文前文前文"
	const source = prose + "\n\n| C1 | C2 | C3 |\n| --- | --- | --- |\n| a | b | c |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("editor is missing")
	}
	cells := liveTableCells(tt)
	if len(cells) < 3 {
		t.Fatal("table cells are missing")
	}
	at := len(prose) - 1
	st.Select(at, at)
	tt.Frame()
	rect, ok := st.Rect(at)
	if !ok || field.Bounds.X+rect.X < cells[2].Bounds.X {
		t.Fatalf("prose caret x %.1f is not over column 3 at %.1f", field.Bounds.X+rect.X, cells[2].Bounds.X)
	}
	tt.Key(0, ui.KeyDown)
	got := st.Cursor()
	if start := strings.Index(source, "C3"); got < start || got > start+len("C3") {
		t.Errorf("entering the table placed the caret at %d, outside C3", got)
	}
}

func TestLiveReaderTableVerticalExitsIntoProseAtGoalX(t *testing.T) {
	const prose = "表格后的正文"
	const source = "| A | B |\n| --- | --- |\n| a | 尾 |\n\n" + prose + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "尾") + len("尾")
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if got, want := st.Cursor(), strings.Index(source, prose)+len(prose); got != want {
		t.Errorf("leaving table placed the caret at %d, want line end %d", got, want)
	}
}

func TestLiveReaderTableKeepsColumnWidthsUntilContentOverflows(t *testing.T) {
	const source = "| A | B | C |\n| --- | --- | --- |\n| x | y | z |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "| x") + len("| x")
	st.Select(at, at)
	tt.Frame()

	columns := func() []ui.AccessInfo {
		cells := liveTableCells(tt)
		if len(cells) != 6 {
			t.Fatalf("table has %d cells, want 6", len(cells))
		}
		return cells
	}
	before := columns()
	for _, text := range []string{"短字", " test", " 文"} {
		tt.Type(text)
		for index, cell := range columns() {
			want := before[index].Bounds
			if got := cell.Bounds; got.X != want.X || got.W != want.W {
				t.Fatalf("typing %q changed cell %d from X=%g W=%g to X=%g W=%g",
					text, index, want.X, want.W, got.X, got.W)
			}
		}
	}
	tt.Type(strings.Repeat("长", 60))
	if got, want := columns()[0].Bounds.W, before[0].Bounds.W; got <= want {
		t.Fatalf("overflowing text kept column at %g, want it wider than %g", got, want)
	}
	tableWidth := func() float32 {
		var width float32
		for _, cell := range columns()[:3] {
			width += cell.Bounds.W
		}
		return width
	}
	wide := tableWidth()
	tt.Resize(900, 700)
	tt.Advance(250 * time.Millisecond)
	if got := tableWidth(); got >= wide {
		t.Fatalf("narrowing the window kept the table at %g, want narrower than %g", got, wide)
	}
}

func TestLiveReaderTableTrailingSpacesKeepCaretInCell(t *testing.T) {
	const header = "| A | B |\n| --- | --- |\n"
	for _, test := range []struct {
		name, row, want string
	}{
		{"padded", "|  | Tail |\n", "| 文字  后 | Tail |\n"},
		{"no padding before pipe", "|a| Tail |\n", "|a文字  后 | Tail |\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt := openLiveReader(t, header+test.row)
			st := a.ActiveTab().Editor
			at := len(header) + 2
			st.Select(at, at)
			tt.Frame()
			tt.Type("文字")
			at += len("文字")
			previous, ok := st.Rect(at)
			if !ok || st.Cursor() != at {
				t.Fatalf("typing placed caret at %d, want %d", st.Cursor(), at)
			}
			for _, text := range []string{" ", " ", "后"} {
				tt.Type(text)
				at += len(text)
				rect, ok := st.Rect(st.Cursor())
				if !ok || st.Cursor() != at || rect.Y != previous.Y || rect.X <= previous.X || rect.X-previous.X > 30 {
					t.Fatalf("after typing %q, caret = %d at %+v, want %d near %+v", text, st.Cursor(), rect, at, previous)
				}
				previous = rect
			}
			if got, want := st.Buffer.String(), header+test.want; got != want {
				t.Fatalf("table after typing = %q, want %q", got, want)
			}
		})
	}
}

func TestLiveReaderTableCaretClampsToCells(t *testing.T) {
	const source = "| 1 | 1 |\n| --- | --- |\n|  |  |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	for _, move := range []struct{ at, want int }{
		{0, 2},
		{1, 2},
		{4, 3},
		{5, 6},
		{8, 7},
		{9, 7},
		{30, 29},
		{31, 29},
	} {
		st.Select(move.at, move.at)
		tt.Frame()
		if got := st.Cursor(); got != move.want {
			t.Errorf("caret at %d = %d, want %d", move.at, got, move.want)
		}
	}
	st.Select(9, 9)
	tt.Frame()
	tt.Type("x")
	if got, want := st.Buffer.String(), "| 1 | 1x |\n| --- | --- |\n|  |  |\n"; got != want {
		t.Errorf("typing at the row end = %q, want %q", got, want)
	}
}

func TestLiveReaderEmptyTableCellCaretStaysInsideCell(t *testing.T) {
	const source = "|  |  |\n| --- | --- |\n|  |  |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	body := strings.LastIndex(source, "|  |  |")
	tt.Frame()

	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("editor is missing")
	}
	cells := liveTableCells(tt)
	if len(cells) != 4 {
		t.Fatalf("table has %d accessible cells, want 4", len(cells))
	}
	th := markdownTheme()
	padX := float32(math.Round(float64(th.FontSize * th.LineHeight * liveTableCellPadX)))
	for _, tc := range []struct {
		name string
		cell int
		at   int
	}{
		{"header", 0, 2},
		{"body", 2, body + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st.Select(tc.at, tc.at)
			tt.Frame()
			rect, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("empty cell caret has no layout")
			}
			wantX := cells[tc.cell].Bounds.X + padX
			if gotX := field.Bounds.X + rect.X; abs(gotX-wantX) > 1 {
				t.Errorf("empty cell caret x = %g, want %g inside the cell", gotX, wantX)
			}
		})
	}
	saveScreenshot(t, tt, "empty-table-caret")

	cell := cells[2].Bounds
	tt.ClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y + cell.H/2})
	tt.Frame()
	if got := st.Cursor(); got != body+2 {
		t.Fatalf("click in empty cell placed the caret at %d, want %d", got, body+2)
	}
	tt.Type("x")
	if got, want := st.Buffer.String(), "|  |  |\n| --- | --- |\n| x |  |\n"; got != want {
		t.Errorf("typing in empty cell = %q, want %q", got, want)
	}
}

func TestLiveReaderDoubleDeleteEmptyFirstCellRemovesTable(t *testing.T) {
	const before = "前文\n\n"
	const table = "|  |  |\n| --- | --- |\n|  | 内容 |\n"
	const after = "\n后文"
	const source = before + table + after
	const want = before + "后文"
	header := strings.Index(source, "|  |  |")
	body := strings.Index(source, "|  | 内容 |")

	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"forward delete", ui.KeyDelete},
		{"backspace (Mac Delete)", ui.KeyBackspace},
	} {
		t.Run(key.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			cells := liveTableCells(tt)
			if len(cells) != 4 {
				t.Fatalf("table has %d accessible cells, want 4", len(cells))
			}
			tt.ClickAt(cells[0].Bounds.Center())
			if got := st.Cursor(); got != header+2 {
				t.Fatalf("click in first cell placed caret at %d, want %d", got, header+2)
			}
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("first press changed document: %q", got)
			}
			tt.ClickAt(cells[0].Bounds.Center())
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("press after a click changed document: %q", got)
			}
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != want {
				t.Fatalf("quick second press = %q, want %q", got, want)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("undo restored %q, want %q", got, source)
			}
		})
	}

	t.Run("slow second delete", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(header+2, header+2)
		tt.Frame()
		tt.Key(0, ui.KeyDelete)
		tt.Advance(liveTableDoubleDeleteWindow + 50*time.Millisecond)
		tt.Key(0, ui.KeyDelete)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("slow second Delete removed table: %q", got)
		}
	})

	for _, tc := range []struct {
		name string
		at   int
	}{
		{"second header cell", header + 5},
		{"first body cell", body + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(tc.at, tc.at)
			tt.Frame()
			tt.Key(0, ui.KeyDelete)
			tt.Key(0, ui.KeyDelete)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("double Delete in %s removed table: %q", tc.name, got)
			}
		})
	}
}

func TestLiveReaderDeletesTableSoftBreakAsOneUnit(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n| Alpha | Bravo |\n"
	for _, test := range []struct {
		name string
		key  ui.Key
		from int
		to   int
	}{
		{"backspace after break", ui.KeyBackspace, 4, 4},
		{"delete before break", ui.KeyDelete, 0, 0},
		{"delete partial selection", ui.KeyDelete, 1, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			at := strings.Index(source, "Alpha") + 2
			st.Select(at, at)
			tt.Frame()
			tt.Key(ui.Shift, ui.KeyEnter)
			withBreak := strings.Replace(source, "Alpha", "Al<br>pha", 1)
			if got := st.Buffer.String(); got != withBreak {
				t.Fatalf("Shift+Enter produced %q, want %q", got, withBreak)
			}
			st.Select(at+test.from, at+test.to)
			tt.Frame()
			tt.Key(0, test.key)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("deleting the break left %q, want %q", got, source)
			}
		})
	}
}

func TestLiveReaderTableEditsPreserveDelimiters(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n| Alpha | Bravo |\n| | Empty |\n"
	alpha, bravo := strings.Index(source, "Alpha"), strings.Index(source, "Bravo")
	empty := strings.Index(source, "| |") + 1
	for _, edit := range []struct {
		name         string
		anchor, head int
		key          ui.Key
		mods         ui.Modifiers
		paste        string
		want         string
	}{
		{"backspace at cell start", alpha, alpha, ui.KeyBackspace, 0, "", source},
		{"backspace in empty cell", empty, empty, ui.KeyBackspace, 0, "", source},
		{"delete at cell end", alpha + 5, alpha + 5, ui.KeyDelete, 0, "", source},
		{"delete only the separator", alpha + 5, bravo, ui.KeyBackspace, 0, "", source},
		{"delete a cross-cell selection", alpha + 2, bravo + 2, ui.KeyBackspace, 0, "", strings.Replace(source, "Alpha | Bravo", "Al | avo", 1)},
		{"enter in cell", alpha + 2, alpha + 2, ui.KeyEnter, 0, "", source},
		{"shift enter adds cell line break", alpha + 2, alpha + 2, ui.KeyEnter, ui.Shift, "", strings.Replace(source, "Alpha", "Al<br>pha", 1)},
		{"multiline paste stays in the cell", alpha + 2, alpha + 2, ui.KeyV, ui.Cmd, "一\n二|三", strings.Replace(source, "Alpha", "Al一<br>二\\|三pha", 1)},
		{"cut preserves the separator", alpha + 2, bravo + 2, ui.KeyX, ui.Cmd, "", strings.Replace(source, "Alpha | Bravo", "Al | avo", 1)},
	} {
		t.Run(edit.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(edit.anchor, edit.head)
			tt.Frame()
			if edit.paste != "" {
				tt.SetClipboard(edit.paste)
			}
			tt.Key(edit.mods, edit.key)
			if got := st.Buffer.String(); got != edit.want {
				t.Fatalf("source = %q, want %q", got, edit.want)
			}
			if edit.want != source {
				tt.Key(ui.Cmd, ui.KeyZ)
				if got := st.Buffer.String(); got != source {
					t.Errorf("undo restored %q, want %q", got, source)
				}
			}
		})
	}
}

func TestLiveReaderDeleteKeepsProseOutsideTable(t *testing.T) {
	const table = "| 左栏 | 右栏 |\n| :--- | ---: |\n| **甲** | 乙 |\n| 丙 | 丁\\|戊 |\n"
	const prose = "表格后正文\n"
	for _, test := range []struct {
		name      string
		gap       string
		selection func(blank, body int) (int, int)
		key       ui.Key
		mods      ui.Modifiers
		presses   int
		want      string
		wantCells int
	}{
		{"backspace at start of prose", "\n", func(_, body int) (int, int) { return body, body }, ui.KeyBackspace, 0, 1, table + "\n" + prose, 6},
		{"backspace on separator", "\n", func(blank, _ int) (int, int) { return blank, blank }, ui.KeyBackspace, 0, 2, prose, 0},
		{"forward delete on separator", "\n", func(blank, _ int) (int, int) { return blank, blank }, ui.KeyDelete, 0, 2, prose, 0},
		{"delete word at start of prose", "\n", func(_, body int) (int, int) { return body, body }, ui.KeyBackspace, ui.Alt, 1, table + "\n" + prose, 6},
		{"delete selected separator", "\n", func(blank, body int) (int, int) { return blank, body }, ui.KeyDelete, 0, 1, table + "\n" + prose, 6},
		{"delete selection through part of prose", "\n", func(blank, body int) (int, int) { return blank, body + len("表格") }, ui.KeyDelete, 0, 1, table + "\n后正文\n", 6},
		{"remove an extra blank line", "\n\n", func(_, body int) (int, int) { return body, body }, ui.KeyBackspace, 0, 1, table + "\n" + prose, 6},
		{"delete a character in prose", "\n", func(_, body int) (int, int) { return body, body }, ui.KeyDelete, 0, 1, table + "\n格后正文\n", 6},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := table + test.gap + prose
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			anchor, head := test.selection(len(table), len(table)+len(test.gap))
			st.Select(anchor, head)
			tt.Frame()
			for press := 0; press < test.presses; press++ {
				tt.Key(test.mods, test.key)
				if press+1 < test.presses {
					if got := st.Buffer.String(); got != source {
						t.Fatalf("delete press %d changed source to %q, want %q", press+1, got, source)
					}
					if got := len(liveTableCells(tt)); got != 6 {
						t.Fatalf("table has %d cells after first delete, want 6", got)
					}
					tt.Advance(time.Second)
				}
			}
			if got := st.Buffer.String(); got != test.want {
				t.Fatalf("source = %q, want %q", got, test.want)
			}
			if got := len(liveTableCells(tt)); got != test.wantCells {
				t.Errorf("visible table cells = %d, want %d", got, test.wantCells)
			}
		})
	}
}

func TestLiveReaderDeleteKeepsProseOutsideHeaderOnlyTable(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n\nAfter\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "After")
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("source = %q, want %q", got, source)
	}
}

func TestLiveReaderCodeCaretUsesBody(t *testing.T) {
	const source = "Before\n\n> Quote\n\n```go\nalpha\nbravo\n```\n\nAfter\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	before, first, last := strings.Index(source, "Quote"), strings.Index(source, "alpha"), strings.Index(source, "bravo")
	st.Select(before, before)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if got := st.Cursor(); got != first {
		t.Errorf("down from quote landed at %d, want the first code line %d", got, first)
	}
	st.Select(first, first)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("backspace deleted the opening fence: %q", got)
	}
	end := last + len("bravo")
	st.Select(end, end)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("delete removed the closing fence: %q", got)
	}
	tt.Key(0, ui.KeyDown)
	if got, want := st.Cursor(), strings.Index(source, "After"); got != want {
		t.Errorf("down from last code line landed at %d, want prose %d", got, want)
	}
}

func TestLiveReaderCodeClickEditsClickedRow(t *testing.T) {
	const source = "Before\n\n```go\nalpha\nbravo\n```\n\nAfter\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("editor is missing")
	}
	_, ok = tt.Find("切换代码块语言")
	if !ok {
		t.Fatal("code block is missing")
	}
	last := strings.Index(source, "bravo") + 2
	r, ok := st.Rect(last)
	if !ok {
		t.Fatal("code caret has no layout")
	}
	st.Select(2, 2)
	tt.Frame()
	point := ui.Point{X: field.Bounds.X + r.X, Y: field.Bounds.Y + r.Y + r.H/2}
	tt.ClickAt(point)
	tt.Type("验")
	if got, want := st.Buffer.String(), strings.Replace(source, "bravo", "br验avo", 1); got != want {
		t.Errorf("typing after clicking the second code line = %q, want %q", got, want)
	}
}

func TestLiveReaderCrossHeadingEditsTitleText(t *testing.T) {
	const source = "## LevelTwo\n\n### LevelThree\n\nBody\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	start := strings.Index(source, "LevelTwo") + 4
	st.Select(start, start)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Type("New ")
	if got, want := st.Buffer.String(), strings.Replace(source, "### LevelThree", "### New LevelThree", 1); got != want {
		t.Errorf("typing after vertical navigation = %q, want %q", got, want)
	}
}

func TestLiveReaderWrappedTableCellKeepsCaretInsideGrid(t *testing.T) {
	const head = "| 左 | 右 |\n| --- | --- |\n| 上一行 | 上 |\n| "
	long := strings.Repeat("用来检查中文折行", 15)
	source := head + long + " | 旁边 |\n\n后文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	end := len(head + long)
	st.Select(end, end)
	tt.Frame()
	first, firstOK := st.Rect(len(head))
	last, lastOK := st.Rect(end)
	right, rightOK := st.Rect(strings.Index(source, "旁边"))
	if !firstOK || !lastOK || !rightOK || last.Y <= first.Y || last.X >= right.X {
		t.Fatalf("wrapped caret: first %v, last %v, adjacent cell %v", first, last, right)
	}
	tt.Key(0, ui.KeyUp)
	if at := st.Cursor(); at < len(head) || at >= end {
		t.Fatalf("up from a wrapped visual row left its cell at byte %d", at)
	}
	if got := st.Buffer.String(); got != source {
		t.Errorf("moving changed the source: %q", got)
	}
}

func TestLiveReaderTableCompositionPreservesDelimiters(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n| Alpha | Bravo |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(strings.Index(source, "Alpha")+2, strings.Index(source, "Bravo")+2)
	tt.Frame()
	tt.Compose("ni", 2)
	tt.Type("你")
	if got, want := st.Buffer.String(), strings.Replace(source, "Alpha", "Al你", 1); got != want {
		t.Errorf("composition across cells = %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != source {
		t.Errorf("undoing composition = %q, want %q", got, source)
	}
}

func TestLiveReaderTableCompositionDoesNotUnderlineCell(t *testing.T) {
	const source = "| 表头的 | 表头 |\n| --- | --- |\n| 发 | 发发 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "表头的") + len("表头的")
	st.Select(at, at)
	tt.Frame()
	cells := liveTableCells(tt)
	if len(cells) != 4 {
		t.Fatalf("table has %d accessible cells, want 4", len(cells))
	}
	cell := cells[0].Bounds
	before := tt.Image()
	tt.Compose("f", 1)
	input := tt.TextInputState()
	if !input.Active || input.Client == nil {
		t.Fatal("editor no longer accepts IME input")
	}
	if _, marked := input.Client.MarkedRange(); !marked {
		t.Fatal("pinyin is not being composed")
	}
	during := tt.Image()
	for row := int(cell.Y+cell.H) - 5; row < int(cell.Y+cell.H); row++ {
		for column := int(cell.X + cell.W/2); column < int(cell.X+cell.W)-4; column++ {
			if got, want := during.RGBAAt(column, row), before.RGBAAt(column, row); got != want {
				t.Fatalf("composition changed the cell's lower edge at (%d, %d): got %v, want %v", column, row, got, want)
			}
		}
	}
	tt.Type("发")
	if got, want := st.Buffer.String(), strings.Replace(source, "表头的", "表头的发", 1); got != want {
		t.Fatalf("committing the pinyin produced %q, want %q", got, want)
	}
}

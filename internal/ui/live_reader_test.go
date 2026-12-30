package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/app"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/settings"
)

func openLiveReader(t *testing.T, source string) (*app.App, *ui.Tester) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "live.md")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	tt.Advance(250 * time.Millisecond)
	return a, tt
}

func TestLiveReaderVerticalCaretSkipsSeparators(t *testing.T) {
	const source = "## 二级示例\n\n### 三级示例\n正文甲乙丙丁\n \n正文甲乙丙戊\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	snap := st.Buffer.Snapshot()
	for _, step := range []struct {
		from, to int
		key      ui.Key
		column   int
	}{
		{0, 2, ui.KeyDown, 0},
		{2, 0, ui.KeyUp, 0},
		{2, 3, ui.KeyDown, 0},
		{3, 2, ui.KeyUp, 0},
		{3, 5, ui.KeyDown, len("正文甲")},
		{5, 3, ui.KeyUp, len("正文甲")},
	} {
		at := snap.LineEnd(step.from)
		if step.column > 0 {
			at = snap.LineStart(step.from) + step.column
		}
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, step.key)
		want := snap.LineStart(step.to) + step.column
		if got := st.Cursor(); step.column == 0 {
			actual, actualOK := st.Rect(got)
			start, startOK := st.Rect(want)
			if st.CursorPos().Line != step.to || !actualOK || !startOK || abs(actual.X-start.X) > 1 {
				t.Errorf("from line %d with %v reached %+v, want the start of line %d", step.from, step.key, st.CursorPos(), step.to)
			}
		} else if got != want {
			t.Errorf("from line %d with %v reached %+v, want line %d at byte %d", step.from, step.key, st.CursorPos(), step.to, want)
		}
	}
	anchor := snap.LineEnd(0)
	st.Select(anchor, anchor)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyDown)
	if got, want := st.Selection(), (editor.Selection{Anchor: anchor, Head: snap.LineStart(2) + len("### ")}); got != want {
		t.Errorf("Shift+Down selection = %+v, want %+v", got, want)
	}
	if got := st.Buffer.String(); got != source {
		t.Fatalf("vertical navigation changed the Markdown source: %q", got)
	}
}

func TestLiveReaderVerticalCaretKeepsXAcrossSameHeadingLevel(t *testing.T) {
	const source = "## 甲乙丙丁戊己\n## 甲乙丙丁戊庚\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	start := len("## 甲乙")
	st.Select(start, start)
	tt.Frame()
	x, ok := st.Rect(start)
	if !ok {
		t.Fatal("heading caret is outside the editor")
	}
	tt.Key(0, ui.KeyDown)
	if got, want := st.Cursor(), strings.Index(source, "\n")+1+start; got != want {
		t.Errorf("same-level move reached byte %d, want %d", got, want)
	}
	if y, ok := st.Rect(st.Cursor()); !ok || abs(x.X-y.X) > 1 {
		t.Errorf("same-level move changed X from %g to %g", x.X, y.X)
	}
	tt.Key(0, ui.KeyUp)
	if got := st.Cursor(); got != start {
		t.Errorf("return to the first heading reached byte %d, want %d", got, start)
	}
}

func TestLiveReaderHorizontalCaretSkipsSeparators(t *testing.T) {
	const source = "甲乙\n \n丙丁\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	snap := st.Buffer.Snapshot()
	left, right := snap.LineEnd(0), snap.LineStart(2)
	st.Select(left, left)
	tt.Frame()
	for _, step := range []struct {
		key  ui.Key
		want int
	}{
		{ui.KeyRight, right},
		{ui.KeyRight, right + len("丙")},
		{ui.KeyLeft, right},
		{ui.KeyLeft, left},
	} {
		tt.Key(0, step.key)
		if got := st.Cursor(); got != step.want {
			t.Fatalf("key %v reached %+v, want byte %d", step.key, st.CursorPos(), step.want)
		}
	}
	tt.Key(ui.Shift, ui.KeyRight)
	if got := st.Selection(); got.Anchor != left || got.Head != right {
		t.Errorf("Shift+Right selection = %+v, want [%d, %d]", got, left, right)
	}
	if got := st.Buffer.String(); got != source {
		t.Fatalf("arrow keys changed the Markdown source: %q", got)
	}
}

func TestLiveReaderPointerSkipsSeparators(t *testing.T) {
	const source = "甲乙\n \n丙丁\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	snap := st.Buffer.Snapshot()
	upper := len("甲")
	lower := snap.LineStart(2) + len("丙")
	caret, ok := st.Rect(upper)
	if !ok {
		t.Fatal("text is outside the editor")
	}
	top, bottom := st.LineTop(1), st.LineTop(2)
	x := field.Bounds.X + caret.X
	y := func(y float64) float32 { return field.Bounds.Y + float32(y-st.ScrollY()) }
	for _, step := range []struct {
		point ui.Point
		want  int
	}{
		{ui.Point{X: x, Y: y(top + 2)}, upper},
		{ui.Point{X: x, Y: y(bottom - 2)}, lower},
	} {
		tt.ClickAt(step.point)
		if got := st.Cursor(); got != step.want {
			t.Errorf("clicking at %v reached %+v, want byte %d", step.point, st.CursorPos(), step.want)
		}
		if got := st.LineTop(2) - st.LineTop(1); got != bottom-top {
			t.Errorf("clicking expanded the separator from %g to %g", bottom-top, got)
		}
	}
	start := ui.Point{X: x, Y: field.Bounds.Y + caret.Y + caret.H/2}
	tt.Drag(start, ui.Point{X: x, Y: y(bottom - 2)})
	if got := st.Selection(); got.Anchor != upper || got.Head != lower {
		t.Errorf("dragging into the separator selected %+v, want [%d, %d]", got, upper, lower)
	}
	if got := st.Buffer.String(); got != source {
		t.Fatalf("pointer input changed the Markdown source: %q", got)
	}
}

func TestLiveReaderKeepsMarkdownConcealed(t *testing.T) {
	const source = "# Title\n\n*first* and **second**\n\n- *item*\n\n| Name | Note |\n| --- | --- |\n| *cell* | **neighbor** |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := func(word string) int { return strings.Index(source, word) }
	covered := func(offset int) bool {
		for _, replacement := range st.Replacements() {
			if offset >= replacement.Start && offset < replacement.End {
				return true
			}
		}
		return false
	}
	positions := []int{
		0,
		at("first") - 1,
		at("second") - 2,
		at("- *item"),
		at("| --- | --- |"),
	}
	for _, caret := range []string{"Title", "first", "second", "item", "cell"} {
		st.Select(at(caret), at(caret))
		tt.Frame()
		for _, pos := range positions {
			if !covered(pos) {
				t.Errorf("caret in %q exposed Markdown at byte %d", caret, pos)
			}
		}
	}
	if got := st.Buffer.String(); got != source {
		t.Errorf("moving the caret rewrote the document: %q", got)
	}
}

func TestLiveReaderHeadingAndDelimiterInput(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	height := func() float32 {
		r, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("caret is out of view")
		}
		return r.H
	}
	normal := height()
	tt.Type("#")
	if got := height(); got != normal {
		t.Errorf("caret height after # = %v, want body height %v until a space follows", got, normal)
	}
	tt.Type(" ")
	h1 := height()
	tt.Type("Heading")
	tt.Key(0, ui.KeyEnter)
	tt.Type("##")
	if got := height(); got != normal {
		t.Errorf("caret height after ## = %v, want body height %v until a space follows", got, normal)
	}
	tt.Type(" ")
	h2 := height()
	if !(h1 > h2 && h2 > normal) {
		t.Errorf("caret heights for # and ## headings = %v and %v, want both above body height %v with # larger", h1, h2, normal)
	}
	tt.Type("子标题")
	tt.Key(0, ui.KeyEnter)
	tt.Type("`")
	tt.Type("code")
	if got := st.Buffer.String(); got != "# Heading\n## 子标题\n`code\n" {
		t.Errorf("delimiter input = %q, want no automatic closing backtick", got)
	}
	tt.Type("`")
	if got := st.Buffer.String(); got != "# Heading\n## 子标题\n`code`\n" {
		t.Errorf("typed inline code = %q", got)
	}
	tt.Type(" ")
	tt.Type("*")
	tt.Type("italic")
	if got := st.Buffer.String(); got != "# Heading\n## 子标题\n`code` *italic\n" {
		t.Errorf("delimiter input = %q, want no automatic closing asterisk", got)
	}
}

func TestLiveReaderCaretHeightInterpolates(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	theme := *st.Theme
	theme.Cursor = style.Hex("#ff0000")
	st.Theme = &theme
	st.Refresh()
	tt.Frame()
	height := func() int {
		img := tt.Image()
		top, bottom := img.Bounds().Max.Y, -1
		for y := 0; y < 150; y++ {
			for x := 230; x < 440; x++ {
				c := img.RGBAAt(x, y)
				if c.R > 220 && c.G < 64 && c.B < 64 {
					top, bottom = min(top, y), max(bottom, y)
				}
			}
		}
		if bottom < 0 {
			t.Fatal("caret was not painted")
		}
		return bottom - top + 1
	}

	body := height()
	tt.Type("#")
	tt.Advance(160 * time.Millisecond)
	if got := height(); got != body {
		t.Fatalf("painted caret height after # = %d, want body height %d", got, body)
	}
	tt.Type(" ")
	tt.Advance(48 * time.Millisecond)
	mid := height()
	tt.Advance(130 * time.Millisecond)
	h1 := height()
	if !(body < mid && mid < h1) {
		t.Fatalf("painted caret height as heading grew = %d, %d, %d", body, mid, h1)
	}
	st.Select(0, 0)
	tt.Key(0, ui.KeyDelete)
	tt.Advance(48 * time.Millisecond)
	mid = height()
	tt.Advance(130 * time.Millisecond)
	plain := height()
	if !(h1 > mid && mid > plain && plain == body) {
		t.Fatalf("painted caret height as heading shrank = %d, %d, %d (body %d)", h1, mid, plain, body)
	}
}

func TestLiveReaderCaretHeightMatchesLineText(t *testing.T) {
	const source = "# 标题\n\n正文\n\n| 左 |\n| --- |\n| 单元 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	resolveFont := func(f editor.Font) editor.Font {
		if f.Family == "" {
			f.Family = st.Font.Family
		}
		if f.Size <= 0 {
			f.Size = st.Font.Size
		}
		if f.Weight == 0 {
			f.Weight = st.Font.Weight
		}
		if !f.Italic {
			f.Italic = st.Font.Italic
		}
		if f.Features == "" {
			f.Features = st.Font.Features
		}
		return f
	}
	textHeight := func(f editor.Font) float32 {
		f = resolveFont(f)
		metrics := (ui.Font{
			Family: f.Family, Size: f.Size, Weight: f.Weight, Italic: f.Italic, Features: f.Features,
		}).Metrics()
		return metrics.Ascent + metrics.Descent
	}
	lineStyle := func(line int) editor.LineStyle {
		for _, style := range st.LineStyles() {
			if style.Line == line {
				return style
			}
		}
		t.Fatalf("line %d has no live style", line)
		return editor.LineStyle{}
	}
	check := func(label string, at int, style editor.LineStyle) {
		t.Helper()
		st.Select(at, at)
		tt.Frame()
		caret, ok := st.Rect(at)
		if !ok {
			t.Fatalf("%s caret is outside the editor", label)
		}
		font := resolveFont(style.Font)
		wantHeight := textHeight(font)
		rowHeight := float32(math.Round(float64(font.Size * style.LineHeight)))
		if abs(caret.H-wantHeight) > 1 {
			t.Errorf("%s caret height = %g, want text height %g", label, caret.H, wantHeight)
		}
		wantY := float32(st.LineTop(style.Line)) + style.PadTop + (rowHeight-wantHeight)/2
		if abs(caret.Y-wantY) > 1 {
			t.Errorf("%s caret top = %g, want centered at %g", label, caret.Y, wantY)
		}
	}

	check("heading", strings.Index(source, "标题"), lineStyle(0))
	check("body", strings.Index(source, "正文"), editor.LineStyle{
		Line:       2,
		Font:       st.Font,
		LineHeight: st.LineHeight,
	})
	check("table", strings.Index(source, "单元"), lineStyle(6))

}

func TestLiveReaderSelectionFormatting(t *testing.T) {
	a, tt := openLiveReader(t, "alpha beta\n")
	st := a.ActiveTab().Editor
	st.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("加粗"); err != nil {
		t.Fatalf("selection should show a bold control: %v", err)
	}
	if got := st.Buffer.String(); got != "**alpha** beta\n" {
		t.Fatalf("formatting result = %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != "alpha beta\n" {
		t.Fatalf("undo after formatting = %q", got)
	}
}

func TestLiveReaderSelectionToolbarShowsFourFormatControls(t *testing.T) {
	a, tt := openLiveReader(t, "alpha beta\n")
	a.ActiveTab().Editor.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	tt.Advance(250 * time.Millisecond)

	for _, label := range []string{"加粗", "斜体", "行内代码", "删除线"} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("selection toolbar is missing %q", label)
		}
	}
	if _, ok := tt.Find("添加链接"); ok {
		t.Fatal("selection toolbar still offers link formatting")
	}
}

func TestLiveReaderSelectionToolbarShowsActiveFormats(t *testing.T) {
	const (
		boldLabel   = "加粗"
		italicLabel = "斜体"
		codeLabel   = "行内代码"
		strikeLabel = "删除线"
	)
	cases := []struct {
		name   string
		source string
		text   string
		end    string
		active []string
	}{
		{"plain", "alpha beta\n", "alpha", "", nil},
		{"bold body", "**alpha**\n", "alpha", "", []string{boldLabel}},
		{"bold with delimiters", "**alpha**\n", "**alpha**", "", []string{boldLabel}},
		{"italic", "*alpha*\n", "alpha", "", []string{italicLabel}},
		{"inline code", "`alpha`\n", "alpha", "", []string{codeLabel}},
		{"strikethrough", "~~alpha~~\n", "alpha", "", []string{strikeLabel}},
		{"bold and italic", "***alpha***\n", "alpha", "", []string{boldLabel, italicLabel}},
		{"partial bold", "**alpha** beta\n", "alpha", "beta", nil},
		{"table cell", "| a | b |\n| --- | --- |\n| c | **delta** |\n", "delta", "", []string{boldLabel}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			start := strings.Index(tc.source, tc.text)
			if start < 0 {
				t.Fatalf("test text %q is missing from %q", tc.text, tc.source)
			}
			endText := tc.text
			if tc.end != "" {
				endText = tc.end
			}
			end := strings.Index(tc.source, endText)
			if end < 0 {
				t.Fatalf("test end text %q is missing from %q", endText, tc.source)
			}
			end += len(endText)
			a.ActiveTab().Editor.SetSelections(editor.Selection{Anchor: start, Head: end})
			tt.Advance(250 * time.Millisecond)

			active := make(map[string]bool, len(tc.active))
			for _, label := range tc.active {
				active[label] = true
			}
			for _, label := range []string{boldLabel, italicLabel, codeLabel, strikeLabel} {
				if got := tt.Checked(label); got != active[label] {
					t.Errorf("%s checked = %v, want %v", label, got, active[label])
				}
			}
		})
	}
}

func TestLiveReaderSelectionToolbarUpdatesActiveFormatAfterClick(t *testing.T) {
	a, tt := openLiveReader(t, "alpha beta\n")
	st := a.ActiveTab().Editor
	st.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("加粗"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if !tt.Checked("加粗") {
		t.Fatal("bold control is not active after applying bold")
	}
	if err := tt.Click("加粗"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	if got := st.Buffer.String(); got != "alpha beta\n" {
		t.Fatalf("second click did not remove bold: %q", got)
	}
	if tt.Checked("加粗") {
		t.Fatal("bold control stayed active after removing bold")
	}
}

func TestLiveReaderSelectionToolbarStaysVisibleWhileFormatting(t *testing.T) {
	a, tt := openLiveReader(t, "alpha beta\n")
	st := a.ActiveTab().Editor
	st.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	tt.Advance(250 * time.Millisecond)
	if _, ok := tt.Find("加粗"); !ok {
		t.Fatal("selection toolbar did not show")
	}
	if err := tt.Click("加粗"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("加粗"); !ok {
		t.Fatal("selection toolbar flickered after clicking bold")
	}
	if !tt.Checked("加粗") {
		t.Fatal("bold is not active after clicking")
	}
	tt.Advance(16 * time.Millisecond)
	if _, ok := tt.Find("加粗"); !ok {
		t.Fatal("selection toolbar disappeared after clicking bold")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if _, ok := tt.Find("加粗"); !ok {
		t.Fatal("selection toolbar flickered after Cmd+B")
	}
	if tt.Checked("加粗") {
		t.Fatal("bold stayed active after Cmd+B")
	}
	if got := st.Buffer.String(); got != "alpha beta\n" {
		t.Fatalf("source after Cmd+B = %q", got)
	}
	if err := tt.Click("斜体"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("斜体"); !ok {
		t.Fatal("selection toolbar flickered after clicking italic")
	}
	if err := tt.Click("加粗"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("斜体"); !ok || !tt.Checked("斜体") {
		t.Fatal("selection toolbar lost italic after stacking bold")
	}
	if got := st.Buffer.String(); got != "***alpha*** beta\n" {
		t.Fatalf("stacked bold and italic source = %q", got)
	}
}

func TestLiveReaderSelectionToolbarActiveWithHiddenClosers(t *testing.T) {
	a, tt := openLiveReader(t, "~~**alpha**~~\n")
	st := a.ActiveTab().Editor
	st.SetSelections(editor.Selection{Anchor: 4, Head: 13})
	tt.Advance(250 * time.Millisecond)
	if !tt.Checked("加粗") || !tt.Checked("删除线") {
		t.Fatal("nested formats are not both active for the dragged selection")
	}
	if err := tt.Click("删除线"); err != nil {
		t.Fatal(err)
	}
	if got := st.Buffer.String(); got != "**alpha**\n" {
		t.Fatalf("removing strike from nested bold = %q", got)
	}
}

func TestLiveReaderInlineCodeRendersAfterTypedBackticks(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	tt.Type("`")
	tt.Type("你好")
	tt.Type("`")
	tt.Frame()

	if got := st.Buffer.String(); got != "`你好`\n" {
		t.Fatalf("typed inline code = %q", got)
	}
	if _, ok := liveReplacementAt(st, 0); !ok {
		t.Error("opening backtick is still shown after the code span closes")
	}
	if _, ok := liveReplacementAt(st, strings.LastIndex(st.Buffer.String(), "`")); !ok {
		t.Error("closing backtick is still shown after the code span closes")
	}
}

func TestLiveReaderDoubleBacktickCodeSpanHidesDelimiters(t *testing.T) {
	const source = "``你好``\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	tt.Frame()
	for _, at := range []int{0, strings.LastIndex(source, "``")} {
		rep, ok := liveReplacementAt(st, at)
		if !ok || rep.Text != "" {
			t.Fatalf("delimiter at %d = %+v, found=%v; want hidden", at, rep, ok)
		}
	}
}

func TestLiveReaderInlineCodeMatchesSpacingWithAndWithoutSourceSpaces(t *testing.T) {
	const tight = "生成`add.s`汇编"
	const spaced = "生成 `add.s` 汇编"
	const source = tight + "\n" + spaced + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	caret := func(at int) ui.Rect {
		t.Helper()
		r, ok := st.Rect(at)
		if !ok {
			t.Fatalf("no caret geometry at %d", at)
		}
		return r
	}
	code := strings.Index(tight, "add.s")
	codeEnd := code + len("add.s")
	line2 := len(tight) + 1
	spacedCode := line2 + strings.Index(spaced, "add.s")
	spacedEnd := spacedCode + len("add.s")
	left, right := caret(code).X-caret(code-1).X, caret(codeEnd+1).X-caret(codeEnd).X
	wantLeft := caret(spacedCode).X - caret(line2+len("生成")).X
	wantRight := caret(spacedEnd+2).X - caret(spacedEnd).X
	if left <= 0 || right <= 0 || abs(left-wantLeft) > 1 || abs(right-wantRight) > 1 {
		t.Errorf("unspaced code has gaps (%g, %g), want the spaced code's (%g, %g)", left, right, wantLeft, wantRight)
	}
	st.Select(code-1, code-1)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyRight)
	if sel := st.Selection(); sel.Anchor != code-1 || sel.Head != code+1 {
		t.Fatalf("selecting the first code character stopped at %+v", sel)
	}
	st.Select(code+1, code+1)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if want := source[:code] + source[code+1:]; st.Buffer.String() != want {
		t.Fatalf("backspace inside inline code produced %q, want %q", st.Buffer.String(), want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if st.Buffer.String() != source || st.Cursor() != code+1 {
		t.Fatalf("undo left %q at %d, want original at %d", st.Buffer.String(), st.Cursor(), code+1)
	}
}

func TestLiveReaderInlineCodeBoundaryNavigationAndDelete(t *testing.T) {
	const source = "回`Server Hello`你的\n"
	fullStart := strings.Index(source, "`")
	innerStart := fullStart + 1
	innerEnd := strings.Index(source, "Hello") + len("Hello")
	fullEnd := innerEnd + 1
	afterNi := fullEnd + len("你")

	t.Run("right_and_left_stop_on_both_sides_of_each_backtick", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor

		// Walk right across the right edge: innerEnd-1 -> innerEnd -> fullEnd -> afterNi.
		st.Select(innerEnd-1, innerEnd-1)
		tt.Frame()
		for _, want := range []int{innerEnd, fullEnd, afterNi} {
			tt.Key(0, ui.KeyRight)
			if got := st.Cursor(); got != want {
				t.Fatalf("Right reached %d, want %d", got, want)
			}
		}

		// Walk left across the right edge: afterNi -> fullEnd -> innerEnd -> innerEnd-1.
		for _, want := range []int{fullEnd, innerEnd, innerEnd - 1} {
			tt.Key(0, ui.KeyLeft)
			if got := st.Cursor(); got != want {
				t.Fatalf("Left reached %d, want %d", got, want)
			}
		}

		// Walk right across the left edge: 0 -> fullStart -> innerStart -> innerStart+1.
		st.Select(0, 0)
		tt.Frame()
		for _, want := range []int{fullStart, innerStart, innerStart + 1} {
			tt.Key(0, ui.KeyRight)
			if got := st.Cursor(); got != want {
				t.Fatalf("Right across left edge reached %d, want %d", got, want)
			}
		}

		// Walk left across the left edge: innerStart+1 -> innerStart -> fullStart -> 0.
		for _, want := range []int{innerStart, fullStart, 0} {
			tt.Key(0, ui.KeyLeft)
			if got := st.Cursor(); got != want {
				t.Fatalf("Left across left edge reached %d, want %d", got, want)
			}
		}
	})

	t.Run("typing_outside_edges_stays_outside_inline_code", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(afterNi, afterNi)
		tt.Frame()
		tt.Key(0, ui.KeyLeft)
		tt.Type("右")
		if got, want := st.Buffer.String(), "回`Server Hello`右你的\n"; got != want {
			t.Fatalf("typing at fullEnd = %q, want %q", got, want)
		}

		st.Select(0, 0)
		tt.Frame()
		tt.Key(0, ui.KeyRight)
		tt.Type("左")
		if got, want := st.Buffer.String(), "回左`Server Hello`右你的\n"; got != want {
			t.Fatalf("typing at fullStart = %q, want %q", got, want)
		}
	})

	t.Run("eol_spaced_and_soft_wrap_keep_outer_edge_visible_on_same_row", func(t *testing.T) {
		// 1. End of line: Right from innerEnd visibly steps outside the pill on line 0.
		const eolSource = "的`Client`\n下一行\n"
		a, tt := openLiveReader(t, eolSource)
		st := a.ActiveTab().Editor
		eolInnerEnd := strings.Index(eolSource, "Client") + len("Client")
		eolFullEnd := eolInnerEnd + 1
		st.Select(eolInnerEnd, eolInnerEnd)
		tt.Frame()
		inRect, ok1 := st.Rect(eolInnerEnd)
		tt.Key(0, ui.KeyRight)
		if got := st.Cursor(); got != eolFullEnd {
			t.Fatalf("Right at EOL innerEnd = %d, want fullEnd %d", got, eolFullEnd)
		}
		outRect, ok2 := st.Rect(eolFullEnd)
		if !ok1 || !ok2 || abs(outRect.Y-inRect.Y) > 0.5 || outRect.X <= inRect.X+1 {
			t.Fatalf("EOL outer caret = %+v, inner = %+v; want same row and strictly right of inner", outRect, inRect)
		}
		tt.Key(0, ui.KeyRight)
		if got, want := st.Cursor(), strings.Index(eolSource, "下一行"); got != want {
			t.Fatalf("second Right at EOL = %d, want next line %d", got, want)
		}

		// 2. Spaced inline code: outer edges stay visually outside the pill padding.
		const spacedSource = "的 `Client` 你的\n"
		a2, tt2 := openLiveReader(t, spacedSource)
		st2 := a2.ActiveTab().Editor
		sFullStart := strings.Index(spacedSource, "`")
		sInnerStart := sFullStart + 1
		sInnerEnd := strings.Index(spacedSource, "Client") + len("Client")
		sFullEnd := sInnerEnd + 1
		tt2.Frame()
		lOut, _ := st2.Rect(sFullStart)
		lIn, _ := st2.Rect(sInnerStart)
		rIn, _ := st2.Rect(sInnerEnd)
		rOut, _ := st2.Rect(sFullEnd)
		if lOut.X >= lIn.X-1 {
			t.Fatalf("spaced left outer X = %g, inner X = %g; want strictly left", lOut.X, lIn.X)
		}
		if rOut.X <= rIn.X+1 {
			t.Fatalf("spaced right outer X = %g, inner X = %g; want strictly right", rOut.X, rIn.X)
		}

		// 3. Soft wrap immediately after inline code: Right from innerEnd stays on row 0.
		for n := 15; n <= 45; n++ {
			wrapped := strings.Repeat("测", n) + "的`Client`后续很多用来触发换行的中文内容\n"
			a3, tt3 := openLiveReader(t, wrapped)
			st3 := a3.ActiveTab().Editor
			wInnerEnd := strings.Index(wrapped, "Client") + len("Client")
			wFullEnd := wInnerEnd + 1
			nextChar := wFullEnd + len("后")
			tt3.Frame()
			rInner, okA := st3.Rect(wInnerEnd)
			rNext, okB := st3.Rect(nextChar)
			if !okA || !okB || rNext.Y <= rInner.Y+1 {
				continue
			}
			// Found a width where `Client` sits at the end of row 0 and "后续..." wraps to row 1.
			st3.Select(wInnerEnd, wInnerEnd)
			tt3.Frame()
			tt3.Key(0, ui.KeyRight)
			if got := st3.Cursor(); got != wFullEnd {
				t.Fatalf("soft-wrap Right at innerEnd = %d, want fullEnd %d", got, wFullEnd)
			}
			rOuter, okC := st3.Rect(wFullEnd)
			if !okC || abs(rOuter.Y-rInner.Y) > 0.5 || rOuter.X <= rInner.X+1 {
				t.Fatalf("soft-wrap outer caret = %+v, inner = %+v; want same row and strictly right", rOuter, rInner)
			}
			return
		}
		t.Fatal("failed to construct soft-wrap right after inline code")
	})

	t.Run("delete_and_backspace_remove_text_and_empty_backticks", func(t *testing.T) {
		cases := []struct {
			name   string
			source string
			caret  int
			key    ui.Key
			want   string
		}{
			{"backspace_outside_right_deletes_text", "回`test`你的\n", len("回`test`"), ui.KeyBackspace, "回`tes`你的\n"},
			{"backspace_inside_right_deletes_text", "回`test`你的\n", len("回`test"), ui.KeyBackspace, "回`tes`你的\n"},
			{"backspace_outside_right_last_char_removes_backticks", "回`a`你的\n", len("回`a`"), ui.KeyBackspace, "回你的\n"},
			{"backspace_inside_last_char_removes_backticks", "回`a`你的\n", len("回`a"), ui.KeyBackspace, "回你的\n"},
			{"backspace_padded_double_backticks_removes_all", "回`` a ``你的\n", len("回`` a ``"), ui.KeyBackspace, "回你的\n"},
			{"delete_outside_left_deletes_text", "回`test`你的\n", len("回"), ui.KeyDelete, "回`est`你的\n"},
			{"delete_outside_left_last_char_removes_backticks", "回`a`你的\n", len("回"), ui.KeyDelete, "回你的\n"},
			{"backspace_inside_left_deletes_prev_text", "回`test`你的\n", len("回`"), ui.KeyBackspace, "`test`你的\n"},
			{"delete_inside_right_deletes_next_text", "回`test`你的\n", len("回`test"), ui.KeyDelete, "回`test`的\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				a, tt := openLiveReader(t, tc.source)
				st := a.ActiveTab().Editor
				st.Select(tc.caret, tc.caret)
				tt.Frame()
				tt.Key(0, tc.key)
				if got := st.Buffer.String(); got != tc.want {
					t.Fatalf("%s = %q, want %q", tc.name, got, tc.want)
				}
			})
		}
	})
}

func TestLiveReaderTypingAfterInlineFormatStaysOutside(t *testing.T) {
	cases := []struct {
		name     string
		source   string
		innerEnd int
		want     string
	}{
		{"bold", "**alpha**\n", 7, "**alpha**x\n"},
		{"italic", "*alpha*\n", 7, "*alpha*x\n"},
		{"inline code", "`alpha`\n", 7, "`alpha`x\n"},
		{"strikethrough", "~~alpha~~\n", 9, "~~alpha~~x\n"},
		{"link", "[alpha](https://x)\n", 7, "[alpha](https://x)x\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("live editor is missing")
			}
			r, ok := st.Rect(tc.innerEnd)
			if !ok {
				t.Fatal("formatted text is outside the editor")
			}
			tt.ClickAt(ui.Point{X: field.Bounds.X + r.X + 3, Y: field.Bounds.Y + r.Y + r.H/2})
			tt.Frame()
			tt.Type("x")
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("typing after %s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestLiveReaderDeletingRenderedTextRemovesMarkdownSyntax(t *testing.T) {
	cases := []struct {
		name, source, selected, want string
	}{
		{"bold", "前**示例**后\n", "示例", "前后\n"},
		{"italic", "前*示例*后\n", "示例", "前后\n"},
		{"inline code", "前`示例`后\n", "示例", "前后\n"},
		{"double backtick code", "前``示例``后\n", "示例", "前后\n"},
		{"strikethrough", "前~~示例~~后\n", "示例", "前后\n"},
		{"link", "前[示例](https://x)后\n", "示例", "前后\n"},
		{"auto link", "前<https://x>后\n", "https://x", "前后\n"},
		{"partial bare autolink", "前https://x后\n", "ttps://", "前hx后\n"},
		{"nested emphasis", "前***示例***后\n", "示例", "前后\n"},
		{"link with bold", "前[**示例**](https://x)后\n", "示例", "前后\n"},
		{"partial bold", "**示例**\n", "示", "**例**\n"},
		{"partial nested italic", "**粗*斜*粗**\n", "斜", "**粗粗**\n"},
		{"table cell", "| **示例** | 后 |\n| --- | --- |\n", "示例", "|  | 后 |\n| --- | --- |\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			start := strings.Index(tc.source, tc.selected)
			if start < 0 {
				t.Fatalf("selection %q is missing from %q", tc.selected, tc.source)
			}
			st.Select(start, start+len(tc.selected))
			tt.Frame()
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("deleting %s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestLiveReaderDeletingAllNestedRenderedTextRemovesSyntax(t *testing.T) {
	const source = "**粗*斜*粗**\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	start := strings.Index(source, "粗")
	end := strings.LastIndex(source, "粗") + len("粗")
	st.Select(start, end)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := st.Buffer.String(); got != "\n" {
		t.Fatalf("deleting all nested text = %q, want empty line", got)
	}
}

func TestLiveReaderDeleteFormattedEdgesRemovesSyntax(t *testing.T) {
	cases := []struct {
		name, source, want string
		caret              int
		key                ui.Key
		repeat             int
		mods               ui.Modifiers
	}{
		{"bold backspace", "**a**\n", "\n", len("**a**"), ui.KeyBackspace, 1, 0},
		{"bold delete", "**a**\n", "\n", 0, ui.KeyDelete, 1, 0},
		{"italic backspace", "*a*\n", "\n", len("*a*"), ui.KeyBackspace, 1, 0},
		{"inline code delete", "`a`\n", "\n", 0, ui.KeyDelete, 1, 0},
		{"strikethrough backspace", "~~a~~\n", "\n", len("~~a~~"), ui.KeyBackspace, 1, 0},
		{"bold backspace keeps remaining text", "**示例**\n", "**示**\n", len("**示例**"), ui.KeyBackspace, 1, 0},
		{"bold delete keeps remaining text", "**示例**\n", "**例**\n", 0, ui.KeyDelete, 1, 0},
		{"bold backspace removes last two", "**示例**\n", "\n", len("**示例**"), ui.KeyBackspace, 2, 0},
		{"italic delete removes both", "*示例*\n", "\n", 0, ui.KeyDelete, 2, 0},
		{"option backspace removes formatted word", "alpha **beta**\n", "alpha \n", len("alpha **beta**"), ui.KeyBackspace, 1, ui.Alt},
		{"option delete removes formatted word", "alpha **beta**\n", "alpha \n", len("alpha "), ui.KeyDelete, 1, ui.Alt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(tc.caret, tc.caret)
			tt.Frame()
			for range tc.repeat {
				tt.Key(tc.mods, tc.key)
			}
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("%s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestLiveReaderDoesNotAutoCompleteDelimiters(t *testing.T) {
	for _, tc := range []struct {
		name, typed, want string
	}{
		{"parenthesis", "(", "(\n"},
		{"bracket", "[", "[\n"},
		{"brace", "{", "{\n"},
		{"asterisk", "*", "*\n"},
		{"underscore", "_", "_\n"},
		{"backtick", "`", "`\n"},
		{"tilde", "~", "~\n"},
		{"dollar", "$", "$\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, "\n")
			st := a.ActiveTab().Editor
			tt.Type(tc.typed)
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("typing %s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
	t.Run("selection", func(t *testing.T) {
		a, tt := openLiveReader(t, "alpha\n")
		st := a.ActiveTab().Editor
		st.Select(0, len("alpha"))
		tt.Frame()
		tt.Type("*")
		tt.Frame()
		if got := st.Buffer.String(); got != "*\n" {
			t.Fatalf("typing over a selection = %q, want replacement without Markdown wrapping", got)
		}
	})
}

func TestLiveReaderFormatSelectionArrowCollapsesOutside(t *testing.T) {
	cases := []struct {
		label string
		want  string
	}{
		{"加粗", "**alpha**x beta\n"},
		{"斜体", "*alpha*x beta\n"},
		{"行内代码", "`alpha`x beta\n"},
		{"删除线", "~~alpha~~x beta\n"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			a, tt := openLiveReader(t, "alpha beta\n")
			st := a.ActiveTab().Editor
			st.SetSelections(editor.Selection{Anchor: 0, Head: 5})
			tt.Advance(250 * time.Millisecond)
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			tt.Type("x")
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("typing after %s = %q, want %q", tc.label, got, tc.want)
			}
		})
	}
}

func TestLiveReaderListMarkersWaitForSpace(t *testing.T) {
	t.Run("unordered", func(t *testing.T) {
		a, tt := openLiveReader(t, "\n")
		st := a.ActiveTab().Editor
		tt.Type("-")
		tt.Frame()
		if got := st.Buffer.String(); got != "-\n" {
			t.Fatalf("typing unordered marker = %q", got)
		}
		if replacement, ok := liveReplacementAt(st, 0); ok {
			t.Fatalf("unordered marker rendered before space as %+v", replacement)
		}
		tt.Type(" ")
		tt.Frame()
		replacement, ok := liveReplacementAt(st, 0)
		if !ok || replacement.Text != "" || replacement.Content == nil {
			t.Fatalf("unordered marker after space = %+v, found=%v", replacement, ok)
		}
	})

	t.Run("ordered", func(t *testing.T) {
		a, tt := openLiveReader(t, "\n")
		st := a.ActiveTab().Editor
		tt.Type("1.")
		tt.Frame()
		if got := st.Buffer.String(); got != "1.\n" {
			t.Fatalf("plain ordered marker = %q", got)
		}
		if _, ok := tt.Find("拖动有序列表项 1."); ok {
			t.Fatal("plain 1. should not render as an ordered-list marker")
		}

		tt.Type(" ")
		tt.Frame()
		if got := st.Buffer.String(); got != "1. \n" {
			t.Fatalf("ordered marker = %q", got)
		}
		badge, ok := tt.Find("拖动有序列表项 1.")
		if !ok {
			t.Fatal("ordered-list marker has no draggable badge")
		}
		if badge.W < 16 || badge.H < 16 {
			t.Fatalf("ordered-list badge is too small: %+v", badge)
		}
		if got := st.Cursor(); got != len("1. ") {
			t.Fatalf("caret after ordered marker = %d, want %d", got, len("1. "))
		}
	})

	t.Run("unordered_after_paragraph", func(t *testing.T) {
		const prefix = "接入网络\n"
		a, tt := openLiveReader(t, prefix)
		st := a.ActiveTab().Editor
		st.Select(len(prefix), len(prefix))
		tt.Frame()
		tt.Type("-")
		tt.Frame()
		if style, ok := liveLineStyle(st, 0); ok && style.Font.Size > markdownTheme().FontSize {
			t.Fatalf("a single dash enlarged the preceding text: %+v", style)
		}
		if _, ok := liveReplacementAt(st, len(prefix)); ok {
			t.Fatal("a single dash should remain visible before entering a space")
		}
		tt.Type(" ")
		tt.Frame()
		if got := st.Buffer.String(); got != prefix+"- " {
			t.Fatalf("buffer = %q", got)
		}
		if style0, ok := liveLineStyle(st, 0); ok && style0.Font.Size > markdownTheme().FontSize {
			t.Fatalf("preceding paragraph was misparsed as a Setext heading: %+v", style0)
		}
		rep, ok := liveReplacementAt(st, len(prefix))
		if !ok || rep.Content == nil {
			t.Fatalf("unordered marker after paragraph did not render immediately: rep=%+v ok=%v", rep, ok)
		}
		if _, ok := tt.Find("无序列表圆点"); !ok {
			t.Fatal("unordered bullet did not render after typing '- ' below a paragraph")
		}
	})

	t.Run("ordered_after_paragraph", func(t *testing.T) {
		const prefix = "第一行正文\n"
		a, tt := openLiveReader(t, prefix)
		st := a.ActiveTab().Editor
		st.Select(len(prefix), len(prefix))
		tt.Frame()
		tt.Type("1. ")
		tt.Frame()
		if got := st.Buffer.String(); got != prefix+"1. " {
			t.Fatalf("buffer = %q", got)
		}
		rep, ok := liveReplacementAt(st, len(prefix))
		if !ok || rep.Content == nil {
			t.Fatalf("ordered marker after paragraph did not render immediately: rep=%+v ok=%v", rep, ok)
		}
		if _, ok := tt.Find("拖动有序列表项 1."); !ok {
			t.Fatal("ordered marker did not render after typing '1. ' below a paragraph")
		}
	})

	t.Run("inside_blockquote_after_paragraph", func(t *testing.T) {
		const prefix = "> 引用段落\n> "
		for _, tc := range []struct {
			name, typed, find string
		}{
			{"unordered", "- ", "无序列表圆点"},
			{"ordered", "1. ", "拖动有序列表项 1."},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a, tt := openLiveReader(t, prefix)
				st := a.ActiveTab().Editor
				st.Select(len(prefix), len(prefix))
				tt.Frame()
				tt.Type(tc.typed)
				tt.Frame()
				if _, ok := tt.Find(tc.find); !ok {
					t.Fatalf("quoted %s marker %q did not render immediately", tc.name, tc.typed)
				}
				lineStart := st.Buffer.Snapshot().LineStart(1)
				if rep, ok := liveReplacementAt(st, lineStart); !ok || rep.Text != "" {
					t.Fatalf("quote prefix on line 1 was not hidden for %s: rep=%+v ok=%v", tc.name, rep, ok)
				}
			})
		}
	})

	t.Run("dedented_after_nested_list", func(t *testing.T) {
		const prefix = "- 一\n\t- 二\n"
		a, tt := openLiveReader(t, prefix)
		st := a.ActiveTab().Editor
		st.Select(len(prefix), len(prefix))
		tt.Frame()
		tt.Type("- ")
		tt.Frame()
		rep, ok := liveReplacementAt(st, len(prefix))
		if !ok || rep.Content == nil {
			t.Fatalf("dedented unordered marker did not render immediately: rep=%+v ok=%v", rep, ok)
		}
	})
}

func TestLiveReaderRecognizesSetextHeadingWithTwoDashes(t *testing.T) {
	const prefix = "接入网络\n"
	a, tt := openLiveReader(t, prefix)
	st := a.ActiveTab().Editor
	st.Select(len(prefix), len(prefix))
	tt.Frame()
	tt.Type("--")
	if style, ok := liveLineStyle(st, 0); !ok || style.Font.Size <= markdownTheme().FontSize {
		t.Fatalf("two dashes should style the preceding line as a heading: %+v", style)
	}
}

func TestLiveReaderOrderedListDragSwapsLine(t *testing.T) {
	const source = "第一段\n1. 第一项\n第三段\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	badge, ok := tt.Find("拖动有序列表项 1.")
	if !ok {
		t.Fatal("ordered-list badge is missing")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	target, placed := st.Rect(strings.Index(source, "第三段"))
	if !placed {
		t.Fatal("drop target is outside the editor")
	}
	to := ui.Point{X: field.Bounds.X + target.X + 12, Y: field.Bounds.Y + target.Y + target.H/2}

	tt.PressButton(badge.Center(), 0, 1)
	tt.MoveTo(to)
	during := tt.Image()
	line := st.Buffer.Snapshot().LineOf(strings.Index(source, "第三段"))
	dropY := int(field.Bounds.Y + float32(st.LineTop(line+1)-st.ScrollY()))
	blue := false
	for y := dropY - 3; y <= dropY+3 && !blue; y++ {
		for x := int(field.Bounds.X + 12); x < int(field.Bounds.X+field.Bounds.W-12); x++ {
			c := during.RGBAAt(x, y)
			if int(c.B) > 180 && int(c.B) > int(c.R)+24 && int(c.B) >= int(c.G) {
				blue = true
				break
			}
		}
	}
	if !blue {
		t.Error("dragging an ordered-list item shows no blue drop line")
	}
	tt.ReleaseButton(to, 0)
	tt.Frame()

	if got, want := st.Buffer.String(), "第一段\n第三段\n1. 第一项\n"; got != want {
		t.Fatalf("dragging onto a nonempty line = %q, want swap %q", got, want)
	}
}

func TestLiveReaderOrderedListDragMovesIntoBlankLine(t *testing.T) {
	const source = "第一段\n1. 第一项\n\n尾段\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	badge, ok := tt.Find("拖动有序列表项 1.")
	if !ok {
		t.Fatal("ordered-list badge is missing")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	blank := st.Buffer.Snapshot().LineStart(2)
	target, placed := st.Rect(blank)
	if !placed {
		t.Fatal("blank drop target is outside the editor")
	}
	to := ui.Point{X: field.Bounds.X + target.X + 12, Y: field.Bounds.Y + target.Y + target.H/2}
	tt.Drag(badge.Center(), to)

	if got, want := st.Buffer.String(), "第一段\n\n1. 第一项\n尾段\n"; got != want {
		t.Fatalf("dragging onto a blank line = %q, want move %q", got, want)
	}
}

func TestLiveReaderListMarkersShowDragBackgroundOnlyOnHover(t *testing.T) {
	const source = "1. 有序项\n- 无序项\n"
	_, tt := openLiveReader(t, source)
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	ordered, ok := tt.Find("拖动有序列表项 1.")
	if !ok {
		t.Fatal("ordered-list drag target is missing")
	}
	bulleted, ok := tt.Find("拖动无序列表项")
	if !ok {
		t.Fatal("unordered-list drag target is missing")
	}
	countPill := func(r ui.Rect) int {
		img := tt.Image()
		count := 0
		for y := max(0, int(r.Y)); y < min(img.Bounds().Max.Y, int(r.Y+r.H)); y++ {
			for x := max(0, int(r.X)); x < min(img.Bounds().Max.X, int(r.X+r.W)); x++ {
				c := img.RGBAAt(x, y)
				if c.R == 228 && c.G == 228 && c.B == 228 {
					count++
				}
			}
		}
		return count
	}
	away := ui.Point{X: field.Bounds.X + field.Bounds.W - 30, Y: field.Bounds.Y + field.Bounds.H - 30}
	tt.MoveTo(away)
	tt.Frame()
	tt.Frame()
	if got := countPill(ordered); got >= 30 {
		t.Errorf("ordered-list marker shows a background without hover: %d pixels", got)
	}
	if got := countPill(bulleted); got >= 30 {
		t.Errorf("unordered marker shows a background without hover: %d pixels", got)
	}

	tt.MoveTo(ordered.Center())
	tt.Frame()
	tt.Frame()
	if got := countPill(ordered); got < 30 {
		t.Errorf("hovered ordered-list marker has no background: %d pixels", got)
	}
	if got := countPill(bulleted); got >= 30 {
		t.Errorf("unordered marker keeps a background while only its neighbor is hovered: %d pixels", got)
	}

	tt.MoveTo(bulleted.Center())
	tt.Frame()
	tt.Frame()
	if got := countPill(bulleted); got < 30 {
		t.Errorf("hovered unordered marker has no background: %d pixels", got)
	}
	if got := countPill(ordered); got >= 30 {
		t.Errorf("ordered-list marker keeps a background after the pointer leaves: %d pixels", got)
	}
}

func TestLiveReaderUnorderedListDragSwapsLine(t *testing.T) {
	const source = "第一段\n- 第一项\n第三段\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	badge, ok := tt.Find("拖动无序列表项")
	if !ok {
		t.Fatal("unordered-list drag target is missing")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	target, placed := st.Rect(strings.Index(source, "第三段"))
	if !placed {
		t.Fatal("drop target is outside the editor")
	}
	to := ui.Point{X: field.Bounds.X + target.X + 12, Y: field.Bounds.Y + target.Y + target.H/2}
	tt.Drag(badge.Center(), to)

	if got, want := st.Buffer.String(), "第一段\n第三段\n- 第一项\n"; got != want {
		t.Fatalf("dragging an unordered item onto a nonempty line = %q, want swap %q", got, want)
	}
}

func TestLiveReaderQuoteDragMovesWholeBlock(t *testing.T) {
	const source = "开头\n\n> 第一行\n> 第二行\n\n尾段\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	blank := st.Buffer.Snapshot().LineStart(1)
	target, placed := st.Rect(blank)
	if !placed {
		t.Fatal("blank drop target is outside the editor")
	}
	to := ui.Point{X: field.Bounds.X + target.X + 12, Y: field.Bounds.Y + target.Y + target.H/2}
	from := ui.Point{X: field.Bounds.X + st.TextX() + markdownTheme().QuoteBarWidth/2, Y: field.Bounds.Y + float32((st.LineTop(2)+st.LineTop(3))/2-st.ScrollY())}
	top := ui.Point{X: from.X, Y: field.Bounds.Y + float32(st.LineTop(2)-st.ScrollY()) - 1}
	tt.PressButton(top, 0, 1)
	tt.ReleaseButton(top, 0)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("clicking the rail above the first quote row moved the block: %q", got)
	}
	tt.Drag(from, to)

	if got, want := st.Buffer.String(), "开头\n> 第一行\n> 第二行\n\n\n尾段\n"; got != want {
		t.Fatalf("dragging a quote block = %q, want whole-block move %q", got, want)
	}
}

func TestLiveReaderQuoteDragStartsOnContinuationRail(t *testing.T) {
	const source = "开头\n\n> 第一行\n省略标记的延续行\n> 最后一行\n\n尾段\n"
	for _, line := range []int{3, 4} {
		t.Run(strconv.Itoa(line), func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("live editor is missing")
			}
			y := func(line int) float32 {
				return field.Bounds.Y + float32((st.LineTop(line)+st.LineTop(line+1))/2-st.ScrollY())
			}
			from := ui.Point{X: field.Bounds.X + st.TextX() + markdownTheme().QuoteBarWidth/2, Y: y(line)}
			to := ui.Point{X: field.Bounds.X + st.TextX() + 30, Y: y(5)}
			tt.Drag(from, to)
			if got, want := st.Buffer.String(), "开头\n\n\n> 第一行\n省略标记的延续行\n> 最后一行\n尾段\n"; got != want {
				t.Fatalf("dragging from quote line %d = %q, want %q", line, got, want)
			}
		})
	}
}

func TestLiveReaderQuoteWaitsForSpace(t *testing.T) {
	a, tt := openLiveReader(t, "")
	st := a.ActiveTab().Editor
	rendered := func(want bool) {
		t.Helper()
		if _, hidden := liveReplacementAt(st, 0); hidden != want {
			t.Errorf("quote marker is hidden = %t, want %t for %q", hidden, want, st.Buffer.String())
		}
		style, _ := liveLineStyle(st, 0)
		if got := style.Inset > 0; got != want {
			t.Errorf("quote is indented = %t, want %t for %q", got, want, st.Buffer.String())
		}
	}
	tt.Type(">")
	rendered(false)
	tt.Key(0, ui.KeyEnter)
	if got := st.Buffer.String(); got != ">\n" {
		t.Fatalf("Enter after an unconfirmed marker left %q, want %q", got, ">\n")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != "" {
		t.Fatalf("backspace left %q, want an empty line", got)
	}

	tt.Type(">")
	tt.Type("正文")
	tt.Advance(120 * time.Millisecond)
	rendered(false)
	st.Select(1, 1)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	if got := st.Buffer.String(); got != ">文" {
		t.Fatalf("Delete in plain text left %q, want %q", got, ">文")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	st.Select(1, 1)
	tt.Frame()
	tt.Type(" ")
	rendered(true)
	if got := st.Buffer.String(); got != "> 正文" {
		t.Errorf("after adding the space = %q, want %q", got, "> 正文")
	}

	a, tt = openLiveReader(t, "")
	st = a.ActiveTab().Editor
	tt.Type(">")
	tt.Type(" ")
	rendered(true)
	tt.Key(0, ui.KeyEnter)
	if got := st.Buffer.String(); got != "" || st.Cursor() != 0 {
		t.Errorf("Enter in the empty quote left %q at %d", got, st.Cursor())
	}
}

func TestLiveReaderBareQuoteMarkerCanSeparateQuoteParagraphs(t *testing.T) {
	const source = ">\n> 第一段\n>\n> 第二段"
	a, _ := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	if _, hidden := liveReplacementAt(st, 0); hidden {
		t.Error("the leading bare marker should remain visible")
	}
	for line := 1; line <= 3; line++ {
		start := st.Buffer.Snapshot().LineStart(line)
		if _, hidden := liveReplacementAt(st, start); !hidden {
			t.Errorf("quote continuation on line %d showed its marker", line+1)
		}
	}
}

func TestLiveReaderCompactsParagraphGapInsideQuote(t *testing.T) {
	const source = "1. 看「是否跨函数调用」分阵营\n\n   - 用完即弃的临时变量\n\n   > 调用者保存寄存器不需要push/pop\n   >\n   > 而被调用者保存寄存器需要通过push/pop\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	const first, gap, second = 4, 5, 6
	assertGap := func() {
		t.Helper()
		row := st.LineTop(gap) - st.LineTop(first)
		if height := st.LineTop(second) - st.LineTop(gap); height <= 0 || height >= row*0.7 {
			t.Errorf("quote paragraph gap = %g, text row = %g", height, row)
		}
		if got := st.Buffer.String(); got != source {
			t.Errorf("rendering changed the source to %q", got)
		}
	}
	assertGap()
	at := st.Buffer.Snapshot().LineEnd(gap)
	st.Select(at, at)
	tt.Frame()
	tt.Type(" 新内容")
	if got := st.Buffer.Snapshot().Line(gap); got != "   > 新内容" {
		t.Fatalf("editing the separator left %q", got)
	}
	if height := st.LineTop(second) - st.LineTop(gap); height != st.LineTop(gap)-st.LineTop(first) {
		t.Errorf("quote row with text has height %g", height)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	assertGap()
	if got := st.Cursor(); got != at {
		t.Errorf("undo moved the caret to %d, want %d", got, at)
	}
}

func TestLiveReaderQuoteEnterContinuesThenExits(t *testing.T) {
	const source = "> 第一行"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(len(source), len(source))
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if got, want := st.Buffer.String(), "> 第一行\n> "; got != want || st.Cursor() != len(want) {
		t.Fatalf("Enter after quote text = %q at %d, want %q at %d", got, st.Cursor(), want, len(want))
	}
	tt.Key(0, ui.KeyEnter)
	tt.Type("正文")
	if got, want := st.Buffer.String(), "> 第一行\n\n正文"; got != want {
		t.Fatalf("text after exiting the quote = %q, want %q", got, want)
	}
	if style, ok := liveLineStyle(st, 2); ok && style.Color == markdownTheme().QuoteText {
		t.Fatal("text typed after exiting is still part of the quote")
	}
}

func TestLiveReaderEnterMovesByOneRow(t *testing.T) {
	for _, source := range []string{"你好", "你好\n\n后文", "> 你好", "> 你好\n\n后文"} {
		t.Run(source, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			at := st.Buffer.Snapshot().LineEnd(0)
			st.Select(at, at)
			tt.Frame()
			center := func() float64 {
				t.Helper()
				r, ok := st.Rect(st.Cursor())
				if !ok {
					t.Fatal("caret has no layout")
				}
				return float64(r.Y+r.H/2) + st.ScrollY()
			}
			start := center()
			tt.Key(0, ui.KeyEnter)
			middle := center()
			tt.Key(0, ui.KeyEnter)
			bottom := center()
			if textStep, blankStep := middle-start, bottom-middle; textStep <= 0 || math.Abs(textStep-blankStep) > 1 {
				t.Errorf("Enter moved %g DIPs from text and %g DIPs from an empty row", textStep, blankStep)
			}
		})
	}
}

func TestLiveReaderInputStaysOnCaretBaseline(t *testing.T) {
	for _, source := range []string{"> ni\n> 你好\n\n", "你好\n\n"} {
		t.Run(source, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			start := len(source)
			st.Select(start, start)
			tt.Frame()
			before, ok := st.Rect(start)
			if !ok {
				t.Fatal("empty input row has no layout")
			}
			imeBefore, ok := tt.TextCaret()
			if !ok {
				t.Fatal("input method has no caret")
			}
			check := func(text string) {
				t.Helper()
				if got := st.Buffer.String(); got != source+text || st.Cursor() != start+len(text) {
					t.Fatalf("input = %q at %d, want %q at %d", got, st.Cursor(), source+text, start+len(text))
				}
				at, ok := st.Rect(start)
				head, headOK := st.Rect(st.Cursor())
				if !ok || !headOK || abs(at.X-before.X) > 1 || abs(at.Y-before.Y) > 1 || abs(head.Y-before.Y) > 1 {
					t.Errorf("input origin and caret moved from (%g, %g) to (%g, %g) and (%g, %g)", before.X, before.Y, at.X, at.Y, head.X, head.Y)
				}
				if ime, ok := tt.TextCaret(); !ok || abs(ime.Y-imeBefore.Y) > 1 {
					t.Errorf("input method caret moved vertically from %g to %g", imeBefore.Y, ime.Y)
				}
			}
			tt.Compose("n", 1)
			check("n")
			tt.Compose("ni", 2)
			check("ni")
			tt.Type("你")
			tt.Advance(150 * time.Millisecond)
			check("你")
		})
	}
}

func TestLiveReaderDeleteRemovesEmptyQuoteContinuation(t *testing.T) {
	const quote = "> 你好\n> 你好"
	const following = "\n\n后文"
	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	} {
		t.Run(key.name, func(t *testing.T) {
			a, tt := openLiveReader(t, quote+following)
			st := a.ActiveTab().Editor
			st.Select(len(quote), len(quote))
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			continued := quote + "\n> " + following
			if got := st.Buffer.String(); got != continued {
				t.Fatalf("Enter continued the quote as %q, want %q", got, continued)
			}
			tt.Key(0, key.code)
			if got, want := st.Buffer.String(), quote+following; got != want || st.Cursor() != len(quote) {
				t.Fatalf("%s on an empty quote continuation = %q at %d, want %q at %d", key.name, got, st.Cursor(), want, len(quote))
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != continued {
				t.Errorf("Undo restored %q, want %q", got, continued)
			}
		})
	}
}

func TestLiveReaderBackspaceReturnsToQuoteInOneStep(t *testing.T) {
	const quote = "> f"
	const following = "\n\n后续段落"
	for _, rest := range []string{"", following} {
		name := "end of document"
		if rest != "" {
			name = "before another paragraph"
		}
		t.Run(name, func(t *testing.T) {
			source := quote + rest
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(len(quote), len(quote))
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			tt.Key(0, ui.KeyEnter)
			exited := quote + "\n\n" + rest
			if got := st.Buffer.String(); got != exited || st.Cursor() != len(quote)+2 {
				t.Fatalf("exiting quote = %q at %d, want %q at %d", got, st.Cursor(), exited, len(quote)+2)
			}
			tt.Key(0, ui.KeyBackspace)
			if got := st.Buffer.String(); got != source || st.Cursor() != len(quote) {
				t.Fatalf("Backspace after quote = %q at %d, want %q at %d", got, st.Cursor(), source, len(quote))
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != exited {
				t.Errorf("undoing Backspace restored %q, want %q", got, exited)
			}
		})
	}
}

func TestLiveReaderSingleEmptyQuoteExitsInPlace(t *testing.T) {
	const before = "前文\n\n"
	const after = "\n\n后文"
	a, tt := openLiveReader(t, before+">  "+after)
	st := a.ActiveTab().Editor
	inside := len(before + ">  ")
	st.Select(inside, inside)
	tt.Frame()
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
		tt.Key(0, key)
		if got := st.Cursor(); got != inside {
			t.Errorf("key %v moved the caret out of the empty quote to %d", key, got)
			st.Select(inside, inside)
			tt.Frame()
		}
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	outside, placed := st.Rect(0)
	if !ok || !placed {
		t.Fatal("the preceding line is outside the editor")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + outside.X, Y: field.Bounds.Y + outside.Y + outside.H/2})
	if got := st.Cursor(); got != inside {
		t.Errorf("clicking the preceding line moved the caret out of the empty quote to %d", got)
		st.Select(inside, inside)
		tt.Frame()
	}
	version := st.Buffer.Version()
	tt.Key(0, ui.KeyEnter)
	if got, want := st.Buffer.String(), before+after; got != want || st.Cursor() != len(before) {
		t.Fatalf("Enter in the empty quote = %q at %d, want %q at %d", got, st.Cursor(), want, len(before))
	}
	if st.Buffer.Version() != version+1 {
		t.Error("exiting an empty quote should be one edit")
	}
	if _, ok := liveReplacementAt(st, len(before)); ok {
		t.Error("empty quote still renders after Enter")
	}
	tt.Type("正文")
	if got, want := st.Buffer.String(), before+"正文"+after; got != want {
		t.Errorf("typing after exiting the quote = %q, want %q", got, want)
	}
}

func TestLiveReaderCodeBlocksRenderOnlyAfterFenceEnter(t *testing.T) {
	t.Run("two backticks", func(t *testing.T) {
		a, tt := openLiveReader(t, "\n")
		tt.Type("`")
		tt.Type("`")
		tt.Key(0, ui.KeyEnter)
		st := a.ActiveTab().Editor
		if got := st.Buffer.String(); got != "``\n\n" {
			t.Fatalf("two backticks and Enter = %q", got)
		}
		if blocks := st.Blocks(); len(blocks) != 1 {
			t.Fatalf("two backticks made code block blocks=%+v", blocks)
		}
	})

	t.Run("three backticks", func(t *testing.T) {
		a, tt := openLiveReader(t, "\n")
		tt.Type("`")
		tt.Type("`")
		tt.Type("`")
		tt.Key(0, ui.KeyEnter)
		st := a.ActiveTab().Editor
		if got := st.Buffer.String(); got != "```\n\n" {
			t.Fatalf("three backticks and Enter = %q", got)
		}
		if blocks := st.Blocks(); len(blocks) != 1 {
			t.Fatalf("an unclosed fence made a code block: %+v", blocks)
		}
		tt.Type("code")
		tt.Key(0, ui.KeyEnter)
		tt.Type("```")
		if got := st.Buffer.String(); got != "```\ncode\n```\n" {
			t.Fatalf("closed code block = %q", got)
		}
		if blocks := st.Blocks(); len(blocks) != 3 {
			t.Fatalf("a closed fence made unexpected code blocks: %+v", blocks)
		}
	})
}

func TestLiveReaderTildePairDoesNotBecomeCodeBlock(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	tt.Type("~")
	tt.Type("~")
	if got := st.Buffer.String(); got != "~~\n" {
		t.Fatalf("typing two tildes = %q, want %q", got, "~~\n")
	}
	if blocks := st.Blocks(); len(blocks) != 1 {
		t.Fatalf("a tilde pair made a code block: %+v", blocks)
	}
	tt.Type("文本")
	tt.Type("~")
	tt.Type("~")
	if got := st.Buffer.String(); got != "~~文本~~\n" {
		t.Fatalf("typing strikethrough = %q, want %q", got, "~~文本~~\n")
	}
	if blocks := st.Blocks(); len(blocks) != 1 {
		t.Fatalf("strikethrough made a code block: %+v", blocks)
	}
}

func TestLiveReaderBacktickAfterBacktickDoesNotPair(t *testing.T) {
	a, tt := openLiveReader(t, "`\n")
	st := a.ActiveTab().Editor
	st.Select(1, 1)
	tt.Frame()
	tt.Type("`")
	if got := st.Buffer.String(); got != "``\n" {
		t.Fatalf("typing a backtick after one = %q, want no closing pair", got)
	}
	if got := st.Cursor(); got != 2 {
		t.Fatalf("caret after adjacent backticks = %d, want 2", got)
	}
}

func TestLiveReaderCodeBlockStaysRenderedWithCaretInside(t *testing.T) {
	const source = "```\ncode\n```\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "code")
	st.Select(at, at)
	tt.Frame()
	if _, ok := liveReplacementAt(st, 0); !ok {
		t.Fatal("opening fence is displayed while the caret is inside the code body")
	}
	if _, ok := liveReplacementAt(st, at); ok {
		t.Fatal("editable code body is covered by a replacement")
	}
}

func TestLiveReaderCodeAndMermaidHaveNoLeftDragRail(t *testing.T) {
	const source = "正文\n\n```go\nfirst()\n```\n\n```mermaid\ngraph LR\n  A --> B\n```\n"
	_, tt := openLiveReader(t, source)
	if _, ok := tt.Find("拖动代码块"); ok {
		t.Fatal("code block or Mermaid diagram still shows the left drag rail")
	}
}

func TestLiveReaderDeleteRemovesOnlyEmptyCodeBlock(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	} {
		t.Run("empty_"+tc.name, func(t *testing.T) {
			const source = "```\n\n```\n后续\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(st.Buffer.Snapshot().LineStart(1), st.Buffer.Snapshot().LineStart(1))
			tt.Frame()
			// Single press does not delete the empty code block.
			tt.Key(0, tc.key)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("single %s deleted empty code block: %q", tc.name, got)
			}
			// Slow second press (>500ms) only re-arms without deleting.
			tt.Advance(600 * time.Millisecond)
			tt.Key(0, tc.key)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("slow second %s deleted empty code block: %q", tc.name, got)
			}
			// Rapid second press removes the empty code block.
			tt.Advance(100 * time.Millisecond)
			tt.Key(0, tc.key)
			if got := st.Buffer.String(); got != "后续\n" {
				t.Fatalf("rapid double %s on empty code block = %q, want %q", tc.name, got, "后续\n")
			}
		})
	}

	t.Run("surrounded_by_blank_lines", func(t *testing.T) {
		const source = "前文\n\n```\n\n```\n\n```go\nok()\n```\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(st.Buffer.Snapshot().LineStart(3), st.Buffer.Snapshot().LineStart(3))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Advance(100 * time.Millisecond)
		tt.Key(0, ui.KeyBackspace)
		const want = "前文\n\n```go\nok()\n```\n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("deleting surrounded empty code block = %q, want %q", got, want)
		}
		if got, wantCaret := st.Cursor(), len("前文\n"); got != wantCaret {
			t.Errorf("caret after deleting surrounded empty code block = %d, want %d", got, wantCaret)
		}
	})

	t.Run("nonempty", func(t *testing.T) {
		const source = "```\ncode\n```\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "code")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyDelete)
		tt.Key(0, ui.KeyDelete)
		if got := st.Buffer.String(); got == "" {
			t.Fatal("Delete removed a nonempty code block")
		}
		if blocks := st.Blocks(); len(blocks) < 2 {
			t.Fatal("nonempty code block disappeared")
		}
	})
}

func TestLiveReaderRendersExtendedBlocksWithoutChangingSource(t *testing.T) {
	const source = "Opening text.\n\n" +
		"![diagram](plot.png)\n\n" +
		"$$\nx^2\n$$\n\n" +
		"```mermaid\ngraph LR; A --> B\n```\n\n" +
		"Reference [^one].\n\n[^one]: footnote content\n\n" +
		"<details>\n<summary>details title</summary>\n\nHTML body\n\n</details>\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	for _, text := range []string{"![diagram]", "x^2", "graph LR", "[^one]:", "<details>", "HTML body"} {
		at := strings.Index(source, text)
		rendered := false
		for _, replacement := range st.Replacements() {
			if replacement.Start <= at && at < replacement.End {
				rendered = true
				break
			}
		}
		if !rendered {
			t.Errorf("inactive %q is still displayed as source", text)
		}
	}
	at := strings.Index(source, "graph LR")
	st.Select(at, at)
	tt.Frame()
	covered := false
	for _, replacement := range st.Replacements() {
		if replacement.Start <= at && at < replacement.End {
			covered = true
			break
		}
	}
	if !covered {
		t.Fatal("active Mermaid source line was revealed")
	}
	if st.Buffer.String() != source {
		t.Fatal("extended rendering changed document source")
	}
	tt.Key(0, ui.KeyUp)
	if got := st.Buffer.Snapshot().Line(st.CursorPos().Line); got != "```mermaid" {
		t.Errorf("up from Mermaid source reached %q, want its opening fence", got)
	}
}

func TestLiveReaderRendersQuoteAndBoldCodeInList(t *testing.T) {
	const source = "开头\n\n> 第一段\n>\n> **第二段**\n\n- **用 `sig_atomic_t` 声明变量：**正文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	hidden := func(at int) bool {
		for _, r := range st.Replacements() {
			if r.Start <= at && at < r.End {
				return true
			}
		}
		return false
	}
	for _, text := range []string{"> 第一", ">\n", "> **第二", "**用", "**正文", "`sig_atomic_t`"} {
		if at := strings.Index(source, text); !hidden(at) {
			t.Errorf("inactive syntax %q is visible", text)
		}
	}
	first := strings.Index(source, "第一段")
	st.Select(first, first)
	tt.Frame()
	for _, text := range []string{"> 第一", ">\n", "> **第二"} {
		if !hidden(strings.Index(source, text)) {
			t.Fatalf("carrying the caret inside a quote revealed %q", text)
		}
	}
	at := strings.Index(source, "第二段")
	st.Select(at, at)
	tt.Frame()
	for _, line := range []int{2, 3, 4} {
		style, ok := liveLineStyle(st, line)
		if !ok || style.Color != markdownTheme().QuoteText {
			t.Fatalf("quote line %d is not muted", line)
		}
	}
	bold := strings.Index(source, "**第二段**")
	if !hidden(bold) || !hidden(bold+len("**第二段**")-2) {
		t.Fatal("the caret sentence exposed its bold markers")
	}

	item := strings.Index(source, "声明变量")
	st.Select(item, item)
	tt.Frame()
	open, close := strings.Index(source, "**用"), strings.Index(source, "正文")-2
	if !hidden(open) || !hidden(close) {
		t.Fatal("the caret text exposed its surrounding bold and code syntax")
	}
	if !hidden(strings.Index(source, "`sig_atomic_t`")) {
		t.Fatal("code outside the caret text should stay rendered")
	}
}

func TestLiveReaderQuoteIndentsAndMutesEveryVisualRow(t *testing.T) {
	const before = "正文\n\n> "
	quote := strings.Repeat("中", 85)
	const lazy = "省略标记的引用行"
	const marked = "**显式续行**"
	source := before + quote + "\n" + lazy + "\n> " + marked + "\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	caret := func(at int) ui.Rect {
		t.Helper()
		r, ok := st.Rect(at)
		if !ok {
			t.Fatalf("text at byte %d has no layout", at)
		}
		return r
	}
	body := caret(0)
	first := caret(len(before))
	var wrapped ui.Rect
	wantWrap := len(before)
	for i := range quote {
		if r := caret(len(before) + i); r.Y > first.Y {
			wrapped, wantWrap = r, len(before)+i
			break
		}
	}
	if wantWrap == len(before) {
		t.Fatal("the quote did not wrap")
	}
	if first.X <= body.X+10 {
		t.Errorf("quote start = %g, want an indent after %g", first.X, body.X)
	}
	img := tt.Image()
	want := mioraLightUITheme.Resolve(markdownTheme().QuoteText)
	for _, row := range []ui.Rect{first, wrapped, caret(strings.Index(source, lazy)), caret(strings.Index(source, marked) + 2)} {
		if abs(row.X-first.X) > 1 {
			t.Errorf("quote row at Y=%g starts at X=%g, want X=%g", row.Y, row.X, first.X)
		}
		bounds := image.Rect(int(field.Bounds.X+row.X), int(field.Bounds.Y+row.Y), int(field.Bounds.X+row.X+55), int(field.Bounds.Y+row.Y+row.H)).Intersect(img.Bounds())
		muted := false
		for y := bounds.Min.Y; y < bounds.Max.Y && !muted; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if c := img.RGBAAt(x, y); c.R == want.R && c.G == want.G && c.B == want.B {
					muted = true
					break
				}
			}
		}
		if !muted {
			t.Errorf("quote row at Y=%g did not paint with the quote text color", row.Y)
		}
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + first.X, Y: field.Bounds.Y + wrapped.Y + wrapped.H/2})
	if got := st.Cursor(); got != wantWrap {
		t.Errorf("clicking the start of a wrapped quote row = %d, want %d", got, wantWrap)
	}
}

func TestLiveReaderTypingOnQuoteSeparator(t *testing.T) {
	const quote = "> **提示**\n> > 内层 `code`\n> 引用结束\n"
	const following = "\n正文 [链接](https://example.com) 和 $x^2$\n\n```go\nprintln(1)\n```\n"
	const original = quote + following
	for _, input := range []struct {
		name     string
		typeText func(*ui.Tester)
	}{
		{"typing", func(tt *ui.Tester) { tt.Type("新") }},
		{"paste", func(tt *ui.Tester) { tt.SetClipboard("新"); tt.Key(ui.Cmd, ui.KeyV) }},
		{"IME", func(tt *ui.Tester) { tt.Compose("x", 1); tt.Compose("xin", 3); tt.Type("新") }},
	} {
		t.Run(input.name, func(t *testing.T) {
			a, tt := openLiveReader(t, original)
			st := a.ActiveTab().Editor
			st.Select(len(quote), len(quote))
			tt.Frame()
			input.typeText(tt)
			const inserted = quote + "\n新" + following
			const after = len(quote + "\n新")
			if got := st.Buffer.String(); got != inserted || st.Cursor() != after {
				t.Fatalf("typing left %q at %d, want %q at %d", got, st.Cursor(), inserted, after)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != original || st.Cursor() != len(quote) {
				t.Fatalf("undo left %q at %d, want original at %d", got, st.Cursor(), len(quote))
			}
			tt.Key(ui.Cmd, ui.KeyY)
			if got := st.Buffer.String(); got != inserted || st.Cursor() != after {
				t.Fatalf("redo left %q at %d, want %q at %d", got, st.Cursor(), inserted, after)
			}
		})
	}
	t.Run("cancel composition", func(t *testing.T) {
		a, tt := openLiveReader(t, original)
		st := a.ActiveTab().Editor
		st.Select(len(quote), len(quote))
		tt.Frame()
		tt.Compose("x", 1)
		tt.Compose("xin", 3)
		tt.Compose("", 0)
		if got := st.Buffer.String(); got != original || st.Cursor() != len(quote) || st.Buffer.CanUndo() {
			t.Fatalf("cancelling left %q at %d with undo %t, want original at %d", got, st.Cursor(), st.Buffer.CanUndo(), len(quote))
		}
	})
}

func TestLiveReaderAlertTitleWhileEditingMixedQuote(t *testing.T) {
	const before = "段落\n\n> "
	const marker = "[!WARNING]"
	const after = "\n> **保留** [链接](https://example.com)\n> > `x` 加上 $x^2$\n\n结尾"
	a, tt := openLiveReader(t, before+marker+after)
	st := a.ActiveTab().Editor
	at := len(before)
	replacement, ok := liveReplacementAt(st, at)
	if !ok || replacement.End != at+len(marker) || replacement.Text != "Warning" || replacement.Color != markdownTheme().Alerts[parser.AlertWarning-1] {
		t.Fatalf("alert title replacement = %+v", replacement)
	}
	st.Select(at+3, at+3)
	tt.Frame()
	if _, ok := liveReplacementAt(st, at); ok || st.Cursor() != at+3 {
		t.Fatalf("editing the alert marker left a replacement or moved the caret to %d", st.Cursor())
	}
	tt.Type("X")
	if got := st.Buffer.String(); got != before+"[!WXARNING]"+after {
		t.Fatalf("editing the alert marker changed adjacent content: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	st.Select(0, 0)
	tt.Frame()
	if replacement, ok := liveReplacementAt(st, at); !ok || replacement.Text != "Warning" {
		t.Fatalf("undo did not restore the alert title: %+v", replacement)
	}
}

func TestLiveReaderDeleteRemovesOnlyEmptyQuote(t *testing.T) {
	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"delete", ui.KeyDelete},
		{"backspace", ui.KeyBackspace},
	} {
		t.Run(key.name, func(t *testing.T) {
			const before = "- 的\n"
			const after = "\n就以cpp为例\n"
			const source = before + "> " + after
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(len(before+"> "), len(before+"> "))
			tt.Frame()
			tt.Key(0, key.code)
			if got := st.Buffer.String(); got != before+after || st.Cursor() != len(before) {
				t.Fatalf("deleting the empty quote = %q at %d, want %q at %d", got, st.Cursor(), before+after, len(before))
			}
			if _, exists := liveReplacementAt(st, len(before)); exists {
				t.Error("the quote is still rendered")
			}
			tt.Type("正文")
			if got, want := st.Buffer.String(), before+"正文"+after; got != want {
				t.Errorf("typing after deletion = %q, want %q", got, want)
			}
		})
	}

	for _, key := range []ui.Key{ui.KeyDelete, ui.KeyBackspace} {
		t.Run("nonempty "+strconv.Itoa(int(key)), func(t *testing.T) {
			const source = "> 需要保留\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(len("> "), len("> "))
			tt.Frame()
			tt.Key(0, key)
			if got := st.Buffer.String(); got != source {
				t.Fatalf("Delete removed a nonempty quote: %q", got)
			}
		})
	}
}

func TestLiveReaderDeleteAtQuoteLineStart(t *testing.T) {
	keys := []struct {
		name string
		code ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	}

	t.Run("non_first_line_merges_into_previous", func(t *testing.T) {
		cases := []struct {
			name      string
			source    string
			caretAt   string
			want      string
			wantCaret int
		}{
			{
				name:      "empty_previous_quote_line",
				source:    "> \n> 本地随机数生成器",
				caretAt:   "本地",
				want:      "> 本地随机数生成器",
				wantCaret: len("> "),
			},
			{
				name:      "text_previous_quote_line",
				source:    "> 第一行\n> 本地随机数生成器",
				caretAt:   "本地",
				want:      "> 第一行本地随机数生成器",
				wantCaret: len("> 第一行"),
			},
			{
				name:      "bare_quote_gap_above",
				source:    "> 第一行\n>\n> 本地随机数生成器",
				caretAt:   "本地",
				want:      "> 第一行\n> 本地随机数生成器",
				wantCaret: len("> 第一行\n> "),
			},
		}
		for _, tc := range cases {
			for _, key := range keys {
				t.Run(tc.name+"/"+key.name, func(t *testing.T) {
					a, tt := openLiveReader(t, tc.source)
					st := a.ActiveTab().Editor
					at := strings.Index(tc.source, tc.caretAt)
					st.Select(at, at)
					tt.Frame()
					tt.Key(0, key.code)
					if got := st.Buffer.String(); got != tc.want || st.Cursor() != tc.wantCaret {
						t.Fatalf("%s = %q at %d, want %q at %d", key.name, got, st.Cursor(), tc.want, tc.wantCaret)
					}
				})
			}
		}
	})

	t.Run("first_line_requires_rapid_double_delete", func(t *testing.T) {
		const source = "> 本地随机数生成器\n"
		for _, key := range keys {
			t.Run(key.name, func(t *testing.T) {
				a, tt := openLiveReader(t, source)
				st := a.ActiveTab().Editor
				st.Select(len("> "), len("> "))
				tt.Frame()

				tt.Key(0, key.code)
				if got := st.Buffer.String(); got != source {
					t.Fatalf("single %s unwrapped quote: %q", key.name, got)
				}

				tt.Advance(600 * time.Millisecond)
				tt.Key(0, key.code)
				if got := st.Buffer.String(); got != source {
					t.Fatalf("slow second %s unwrapped quote: %q", key.name, got)
				}

				tt.Advance(100 * time.Millisecond)
				tt.Key(0, key.code)
				if got, want := st.Buffer.String(), "本地随机数生成器\n"; got != want || st.Cursor() != 0 {
					t.Fatalf("rapid double %s = %q at %d, want %q at 0", key.name, got, st.Cursor(), want)
				}
				if style, ok := liveLineStyle(st, 0); ok && style.Color == markdownTheme().QuoteText {
					t.Fatal("unwrapped line still styled as quote")
				}

				tt.Key(ui.Cmd, ui.KeyZ)
				if got := st.Buffer.String(); got != source {
					t.Fatalf("undo left %q, want %q", got, source)
				}
			})
		}
	})

	t.Run("merge_to_first_line_does_not_arm_unwrap", func(t *testing.T) {
		const source = "> \n> 本地随机数生成器"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "本地")
		st.Select(at, at)
		tt.Frame()

		tt.Key(0, ui.KeyBackspace)
		const merged = "> 本地随机数生成器"
		if got := st.Buffer.String(); got != merged || st.Cursor() != len("> ") {
			t.Fatalf("first backspace = %q at %d, want %q at %d", got, st.Cursor(), merged, len("> "))
		}

		tt.Advance(100 * time.Millisecond)
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != merged {
			t.Fatalf("second backspace immediately unwrapped quote: %q", got)
		}

		tt.Advance(100 * time.Millisecond)
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), "本地随机数生成器"; got != want || st.Cursor() != 0 {
			t.Fatalf("third backspace = %q at %d, want %q at 0", got, st.Cursor(), want)
		}
	})

	t.Run("nested_and_alert_boundaries", func(t *testing.T) {
		a, tt := openLiveReader(t, "> > 内层\n")
		st := a.ActiveTab().Editor
		st.Select(len("> > "), len("> > "))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Advance(100 * time.Millisecond)
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), "> 内层\n"; got != want || st.Cursor() != len("> ") {
			t.Fatalf("nested quote double backspace = %q at %d, want %q at %d", got, st.Cursor(), want, len("> "))
		}

		const alert = "> [!NOTE]\n> 内容\n"
		a, tt = openLiveReader(t, alert)
		st = a.ActiveTab().Editor
		at := strings.Index(alert, "内容")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != alert {
			t.Fatalf("backspace merged into alert header: %q", got)
		}
	})
}

func TestLiveReaderQuoteNewlineKeepsFullCaretHeight(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{"before_text_quote_line", "> 预主密钥：第一行\n> 第二行"},
		{"before_empty_quote_line", "> 预主密钥：第一行\n> "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			end0 := st.Buffer.Snapshot().LineEnd(0)
			st.Select(end0, end0)
			tt.Frame()
			beforeRect, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("caret before Enter has no layout")
			}

			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			afterRect, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("caret after Enter has no layout")
			}
			if abs(afterRect.H-beforeRect.H) > 0.5 {
				t.Fatalf("caret height after Enter = %g, want %g", afterRect.H, beforeRect.H)
			}
			row0 := st.LineTop(1) - st.LineTop(0)
			row1 := st.LineTop(2) - st.LineTop(1)
			if math.Abs(row1-row0) > 1 {
				t.Fatalf("new quote line height = %g, want %g", row1, row0)
			}

			tt.Type("a")
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			clearedRect, ok := st.Rect(st.Cursor())
			if !ok || abs(clearedRect.H-beforeRect.H) > 0.5 {
				t.Fatalf("caret height after clearing typed text = %g (ok=%v), want %g", clearedRect.H, ok, beforeRect.H)
			}
		})
	}
}

func TestLiveReaderBackspaceRemovesEmptyQuoteBlock(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		at     int
	}{
		{"single empty quote", "> ", len("> ")},
		{"multiple empty quote lines", "> \n> \n", len("> ")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(tc.at, tc.at)
			tt.Frame()
			tt.Key(0, ui.KeyBackspace)
			if got := st.Buffer.String(); got != "" || st.Cursor() != 0 {
				t.Fatalf("Backspace on empty quote = %q at %d, want empty at 0", got, st.Cursor())
			}
		})
	}
}

func TestLiveReaderCompactsParagraphSeparators(t *testing.T) {
	const source = "第一段\n\n第二段\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	normal := st.LineTop(1) - st.LineTop(0)
	separator := st.LineTop(2) - st.LineTop(1)
	if separator >= normal*0.7 {
		t.Fatalf("paragraph separator = %g, normal line = %g", separator, normal)
	}
	tt.Frame()
}

func TestLiveReaderDeleteAcrossBlankSeparatorMergesParagraph(t *testing.T) {
	cases := []struct {
		name      string
		source    string
		caret     int
		key       ui.Key
		want      string
		wantCaret int
	}{
		{
			name:      "backspace_after_nested_list",
			source:    "2. 建立隧道\n\t- 外层握手：\n\n伪装身份：内容\n",
			caret:     strings.Index("2. 建立隧道\n\t- 外层握手：\n\n伪装身份：内容\n", "伪装"),
			key:       ui.KeyBackspace,
			want:      "2. 建立隧道\n\t- 外层握手：伪装身份：内容\n",
			wantCaret: len("2. 建立隧道\n\t- 外层握手："),
		},
		{
			name:      "backspace_between_paragraphs",
			source:    "第一段\n\n第二段\n",
			caret:     len("第一段\n\n"),
			key:       ui.KeyBackspace,
			want:      "第一段第二段\n",
			wantCaret: len("第一段"),
		},
		{
			name:      "backspace_at_leading_bold_marker",
			source:    "第一段\n\n**第二段**\n",
			caret:     len("第一段\n\n**"),
			key:       ui.KeyBackspace,
			want:      "第一段**第二段**\n",
			wantCaret: len("第一段"),
		},
		{
			name:      "forward_delete_between_paragraphs",
			source:    "第一段\n\n第二段\n",
			caret:     len("第一段"),
			key:       ui.KeyDelete,
			want:      "第一段第二段\n",
			wantCaret: len("第一段"),
		},
		{
			name:      "multiple_blank_lines_removes_one_row",
			source:    "第一段\n\n\n第二段\n",
			caret:     len("第一段\n\n\n"),
			key:       ui.KeyBackspace,
			want:      "第一段\n\n第二段\n",
			wantCaret: len("第一段\n\n"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(tc.caret, tc.caret)
			tt.Frame()
			tt.Key(0, tc.key)
			if got := st.Buffer.String(); got != tc.want || st.Cursor() != tc.wantCaret {
				t.Fatalf("%v = %q at %d, want %q at %d", tc.key, got, st.Cursor(), tc.want, tc.wantCaret)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != tc.source {
				t.Fatalf("undo = %q, want %q", got, tc.source)
			}
		})
	}

	t.Run("does_not_merge_into_code_block", func(t *testing.T) {
		const source = "```go\nalpha\n```\n\nAfter\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "After")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); strings.Contains(got, "```After") {
			t.Fatalf("backspace merged prose into closing code fence: %q", got)
		}
	})
}

func TestLiveReaderShowsOneEditableBlankRowAfterList(t *testing.T) {
	const source = "5. **特殊情况强制放内存**\n\n   - 变量取了地址，必须放在内存里\n\n\n\n用一段c语言代码来走一遍：\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	snap := st.Buffer.Snapshot()
	const first, blank, body = 3, 4, 6
	wantLine := func(line int) {
		t.Helper()
		if got := st.CursorPos().Line; got != line {
			t.Fatalf("caret is on line %d, want %d", got, line)
		}
	}
	endOfList := snap.LineEnd(first - 1)
	st.Select(endOfList, endOfList)
	tt.Frame()
	assertGap := func() {
		t.Helper()
		gap := st.LineTop(body) - st.LineTop(first)
		row := st.LineTop(first) - st.LineTop(first-1)
		if math.Abs(gap-row) > 1 {
			t.Errorf("list-to-paragraph gap is %g, want one blank row (%g)", gap, row)
		}
	}
	assertGap()
	for _, line := range []int{blank, body} {
		tt.Key(0, ui.KeyDown)
		wantLine(line)
	}
	tt.Key(0, ui.KeyUp)
	wantLine(blank)
	tt.Key(0, ui.KeyLeft)
	wantLine(first - 1)
	tt.Key(0, ui.KeyRight)
	wantLine(blank)
	st.Select(snap.LineStart(body), snap.LineStart(body))
	tt.Frame()

	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	at, x := snap.LineStart(blank), field.Bounds.X+st.TextX()
	y := (st.LineTop(blank)+st.LineTop(blank+1))/2 - st.ScrollY()
	before := st.LineTop(body)
	tt.ClickAt(ui.Point{X: x + 40, Y: field.Bounds.Y + float32(y)})
	wantLine(blank)
	if got := st.LineTop(body); got != before {
		t.Errorf("clicking shifted the following paragraph from %g to %g", before, got)
	}
	tt.Type("新段落")
	if got, want := st.Buffer.String(), source[:at]+"新段落"+source[at:]; got != want {
		t.Fatalf("typing produced %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if st.Buffer.String() != source || st.Cursor() != at {
		t.Fatalf("undo left %q at %d, want original at %d", st.Buffer.String(), st.Cursor(), at)
	}
	assertGap()
}

func TestLiveReaderKeepsBoldConcealedAtClosingParenthesis(t *testing.T) {
	const source = "- **低半区(用户空间, 128TB)**:\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	hidden := func(at int) bool {
		for _, r := range st.Replacements() {
			if r.Start <= at && at < r.End {
				return true
			}
		}
		return false
	}

	at := strings.Index(source, ")") + 1
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	caret, placed := st.Rect(at)
	if !ok || !placed {
		t.Fatal("bold text is outside the live editor")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + caret.X, Y: field.Bounds.Y + caret.Y + caret.H/2})
	tt.Frame()
	if !hidden(strings.Index(source, "**")) || !hidden(strings.LastIndex(source, "**")) {
		t.Fatal("caret after the closing parenthesis exposed the bold markers")
	}
	if !hidden(strings.Index(source, "-")) {
		t.Fatal("list marker should stay rendered")
	}
}

func TestLiveReaderListPrefixIsAtomic(t *testing.T) {
	for _, marker := range []string{"-", "12."} {
		t.Run(marker, func(t *testing.T) {
			source := marker + " 内容\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			body := len(marker) + 1
			if got := st.Cursor(); got != body {
				t.Errorf("initial caret = %d, want %d after the list marker", got, body)
			}
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			prefix, placed := st.Rect(0)
			if !ok || !placed {
				t.Fatal("list item is outside the editor")
			}
			tt.ClickAt(ui.Point{X: field.Bounds.X + prefix.X + 1, Y: field.Bounds.Y + prefix.Y + prefix.H/2})
			if got := st.Cursor(); got != body {
				t.Errorf("clicking the marker landed at %d, want %d", got, body)
			}
			st.Select(body, body)
			tt.Key(0, ui.KeyLeft)
			if got := st.Cursor(); got != body {
				t.Errorf("left arrow landed at %d, want %d", got, body)
			}
			st.Select(body, body)
			tt.Key(0, ui.KeyBackspace)
			if got := st.Buffer.String(); got != "内容\n" {
				t.Errorf("backspace at marker boundary produced %q, want the body only", got)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := st.Buffer.String(); got != source {
				t.Errorf("undo produced %q, want %q", got, source)
			}
		})
	}
}

func TestLiveReaderCaretSkipsNestedListIndent(t *testing.T) {
	for _, test := range []struct {
		name, source string
		line         int
	}{
		{"unordered", "- 一级\n\t- 二级\n\t\t- 三级\n", 2},
		{"ordered", "1. 一级\n\t1. 二级\n\t\t1. 三级\n", 2},
		{"empty unordered", "- 一级\n\t- 二级\n\t\t- 三级\n\t\t\t- \n", 3},
		{"empty ordered", "1. 一级\n\t1. 二级\n\t\t1. 三级\n\t\t\t1. \n", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, tt := openLiveReader(t, test.source)
			st := a.ActiveTab().Editor
			snap := st.Buffer.Snapshot()
			start := snap.LineStart(test.line)
			body := start + len(strings.TrimSuffix(snap.Line(test.line), "三级"))
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			prefix, placed := st.Rect(start)
			if !ok || !placed {
				t.Fatal("nested item is outside the editor")
			}
			tt.ClickAt(ui.Point{X: field.Bounds.X + prefix.X - 4, Y: field.Bounds.Y + prefix.Y + prefix.H/2})
			if got := st.Cursor(); got != body {
				t.Errorf("indent click landed at %d, want %d", got, body)
			}
			for _, key := range []ui.Key{ui.KeyHome, ui.KeyLeft} {
				st.Select(body, body)
				tt.Key(0, key)
				if got := st.Cursor(); got != body {
					t.Errorf("key %v landed at %d, want %d", key, got, body)
				}
			}
			st.Select(snap.LineEnd(test.line-1), snap.LineEnd(test.line-1))
			tt.Key(0, ui.KeyRight)
			if got := st.Cursor(); got != body {
				t.Errorf("right arrow from previous item landed at %d, want %d", got, body)
			}
			if got := st.Buffer.String(); got != test.source {
				t.Errorf("navigation changed Markdown to %q", got)
			}
		})
	}
}

func TestLiveReaderHeadingUsesPreviewTypography(t *testing.T) {
	const source = "正文\n\n## 标题\n\n下一段\n"
	a, _ := openLiveReader(t, source)
	th := markdownTheme()
	want := th.Headings[1]
	for _, line := range a.ActiveTab().Editor.LineStyles() {
		if line.Line == 2 {
			if expected := th.FontSize * want.Size; line.Font.Size != expected || line.Font.Weight != int(want.Weight) {
				t.Errorf("heading font = %+v, want preview size %v and weight %v", line.Font, expected, want.Weight)
			}
			return
		}
	}
	t.Fatal("heading has no rendered style")
}

func TestLiveReaderEnterCreatesTableFromPipeRow(t *testing.T) {
	a, tt := openLiveReader(t, "")
	st := a.ActiveTab().Editor
	const header = "|1|1|"
	tt.Type(header)
	if len(liveTableCells(tt)) != 0 {
		t.Fatal("the pipe row rendered as a table before Enter")
	}
	tt.Key(0, ui.KeyEnter)
	const prefix = header + "\n| --- | --- |\n|"
	if got, want := st.Buffer.String(), prefix+" | |"; got != want {
		t.Fatalf("table created as %q, want %q", got, want)
	}
	if got := st.Cursor(); got != len(prefix) {
		t.Fatalf("caret after table creation = %d, want the first body cell at %d", got, len(prefix))
	}
	cells := liveTableCells(tt)
	if len(cells) != 4 {
		t.Fatalf("found %d cells, want two headers and two empty body cells", len(cells))
	}
	if want := cells[1].Bounds.Y + cells[1].Bounds.H; abs(cells[3].Bounds.Y-want) > 1 || abs(cells[3].Bounds.X-cells[1].Bounds.X) > 1 {
		t.Errorf("second blank cell at %v is not directly below the second header at %v", cells[3].Bounds, cells[1].Bounds)
	}
	tt.Type("内容")
	if got, want := st.Buffer.String(), prefix+"内容 | |"; got != want {
		t.Errorf("typing in the first cell produced %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != header {
		t.Errorf("undoing the cell edit and table creation restored %q, want %q", got, header)
	}
}

func TestLiveReaderTableCreationPreservesFollowingProse(t *testing.T) {
	const header = `|左\|右|1|`
	const after = "\n后续正文"
	a, tt := openLiveReader(t, header+after)
	st := a.ActiveTab().Editor
	st.Select(len(header), len(header))
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if got, want := st.Buffer.String(), header+"\n| --- | --- |\n| | |\n"+after; got != want {
		t.Errorf("table before prose = %q, want %q", got, want)
	}
	if got, want := st.Cursor(), strings.Index(st.Buffer.String(), "| | |")+1; got != want {
		t.Errorf("caret after table creation = %d, want %d", got, want)
	}
}

func TestLiveReaderTableRowShortcuts(t *testing.T) {
	const header = "| 左 | 右 |\n| :--- | ---: |"
	const body = "\n| 甲 | 乙 |"
	const after = "\n\n后文"
	a, tt := openLiveReader(t, header+body+after)
	st := a.ActiveTab().Editor
	at := strings.Index(header, "右")
	st.Select(at, at)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	const empty = "\n| | |"
	if got, want := st.Buffer.String(), header+empty+body+after; got != want || st.Cursor() != len(header+"\n| |") {
		t.Fatalf("inserting below the header = %q at %d, want %q at the right cell", got, st.Cursor(), want)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackspace)
	if got, want := st.Buffer.String(), header+body+after; got != want || st.Cursor() != strings.Index(want, "乙") {
		t.Fatalf("deleting the inserted row = %q at %d, want %q at the next right cell", got, st.Cursor(), want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got, want := st.Buffer.String(), header+empty+body+after; got != want {
		t.Errorf("undo after row deletion restored %q, want %q", got, want)
	}
}

func TestLiveReaderTableHeaderOnlySurvivesRowShortcut(t *testing.T) {
	const source = "| 左 | 右 |\n| :--- | ---: |\n\n后文\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(strings.Index(source, "右"), strings.Index(source, "右"))
	tt.Frame()
	for _, key := range []ui.Key{ui.KeyDelete, ui.KeyBackspace} {
		tt.Key(ui.Cmd|ui.Shift, key)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("Cmd+Shift+%v removed a header-only table: %q", key, got)
		}
	}
	if len(liveTableCells(tt)) != 2 {
		t.Error("header-only table is no longer rendered")
	}
}

func TestLiveReaderDeleteTableHeaderPromotesFirstBodyRow(t *testing.T) {
	const source = "| 左 | 右 |\n| :--- | ---: |\n| 甲 | 乙 |\n| 丙 | 丁 |"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "右")
	st.Select(at, at)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyDelete)
	const want = "| 甲 | 乙 |\n| :--- | ---: |\n| 丙 | 丁 |"
	if got := st.Buffer.String(); got != want || st.Cursor() != strings.Index(want, "乙") {
		t.Fatalf("deleting the header = %q at %d, want %q at the promoted right cell", got, st.Cursor(), want)
	}
	const last = "| 丙 | 丁 |"
	at = strings.Index(want, "丁")
	st.Select(at, at)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackspace)
	if got, want := st.Buffer.String(), strings.TrimSuffix(want, "\n"+last); got != want {
		t.Errorf("deleting the final body row = %q, want %q", got, want)
	}
}

func TestLiveReaderTableUsesLiveGridMetrics(t *testing.T) {
	const source = "正文\n\n| A | 2 | 3 |\n| :--- | ---: | :---: |\n| B | 9 | 4 |\n"
	a, tt := openLiveReader(t, source)
	a.ActiveTab().Editor.Select(0, 0)
	tt.Frame()
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	header := liveTableCells(tt)[:3]
	var tableWidth float32
	for _, cell := range header {
		tableWidth += cell.Bounds.W
	}
	if want := field.Bounds.W - 12; abs(tableWidth-want) > 1 {
		t.Errorf("table width = %g, want the live editor text width %g", tableWidth, want)
	}

	th := markdownTheme()
	line := th.FontSize * th.LineHeight
	padY := float32(math.Round(float64(line * 0.2)))
	wantH := float32(math.Ceil(float64(th.FontSize*th.LineHeight + 2*padY)))
	for _, cell := range header {
		if abs(cell.Bounds.H-wantH) > 1 {
			t.Errorf("table row height = %g, want %g", cell.Bounds.H, wantH)
		}
	}
}

func TestLiveReaderTablePreservesColumnAlignment(t *testing.T) {
	const source = "| 左 | 中 | 右 |\n| :--- | :---: | ---: |\n| A | B | C |\n"
	p := liveProjection{doc: parser.New(mdxmd.PreviewExtensions)}
	p.read(editor.NewBuffer(source).Snapshot())
	if len(p.tables) != 1 || len(p.tables[0]) != 2 {
		t.Fatalf("table projection = %+v, want one table with two rows", p.tables)
	}
	want := []parser.Align{parser.AlignLeft, parser.AlignCenter, parser.AlignRight}
	for _, row := range p.tables[0] {
		for column, cell := range row.cells {
			if cell.align != want[column] {
				t.Errorf("column %d alignment = %v, want %v", column, cell.align, want[column])
			}
		}
	}
}

func TestLiveReaderTableCopyCellText(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n| **Alpha** | Bravo |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "Alpha") + 2
	st.Select(at, at)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "Alpha" {
		t.Fatalf("copying a cell copied %q, want its rendered text", got)
	}
}

func TestLiveReaderTablePasteCopiedCellKeepsStructure(t *testing.T) {
	const source = "| Left | Right |\n| --- | --- |\n| Alpha | Bravo |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	alpha, bravo := strings.Index(source, "Alpha"), strings.Index(source, "Bravo")
	st.Select(alpha+2, alpha+2)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	st.Select(bravo, bravo+len("Bravo"))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	want := strings.Replace(source, "Bravo", "Alpha", 1)
	if got := st.Buffer.String(); got != want {
		t.Fatalf("pasting a copied cell = %q, want %q", got, want)
	}
}

func TestLiveReaderCmdClickOpensLink(t *testing.T) {
	const source = "# Title\n\n[链接](https://example.com)\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	r, ok := st.Rect(strings.Index(source, "链接") + 1)
	if !ok {
		t.Fatal("link is not shown")
	}
	field, _ := tt.AccessByRole(ui.RoleTextField, "")
	point := ui.Point{X: field.Bounds.X + r.X + 5, Y: field.Bounds.Y + r.Y + r.H/2}
	head := st.Selection().Head
	tt.HoldModifiers(ui.Cmd)
	tt.ClickAt(point)
	tt.HoldModifiers(0)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com" {
		t.Fatalf("Cmd+click opened %q, want the link's URL", got)
	}
	if got := st.Selection().Head; got != head {
		t.Errorf("Cmd+click moved the caret to %d, want %d", got, head)
	}
	if rep, ok := liveReplacementAt(st, strings.Index(source, "[")); !ok || rep.Text != "" {
		t.Errorf("Cmd+click revealed the link source: %+v, found=%v", rep, ok)
	}
	tt.ClickAt(point)
	tt.Frame()
	if rep, ok := liveReplacementAt(st, strings.Index(source, "[")); !ok || rep.Text != "" {
		t.Errorf("plain click revealed the link source: %+v, found=%v", rep, ok)
	}
}

func TestLiveReaderCmdHoverHighlightsOnlyLinks(t *testing.T) {
	const source = "plain [链接](https://example.com) tail\n"
	a, tt := openLiveReader(t, source)
	tt.Advance(250 * time.Millisecond)
	ed := a.ActiveTab().Editor
	edBox, ok := tt.Find("Code editor")
	if !ok {
		t.Fatal("editor box not found")
	}
	rectFor := func(text string) ui.Rect {
		at := strings.Index(source, text)
		ra, okA := ed.Rect(at)
		rb, okB := ed.Rect(at + len(text))
		if !okA || !okB {
			t.Fatalf("failed to locate %q", text)
		}
		return ui.Rect{X: edBox.X + ra.X, Y: edBox.Y + ra.Y, W: rb.X - ra.X, H: ra.H}
	}
	// 区分链接蓝色（#389BFF / #2563EB）与 Windows ClearType 文本边缘青色子像素
	isBlue := func(c color.RGBA) bool { return c.B > 150 && c.R < 130 && int(c.B)-int(c.G) > 50 }
	countBlue := func(r ui.Rect) int {
		img := tt.Image()
		n := 0
		x0, y0 := max(0, int(r.X)), max(0, int(r.Y))
		x1, y1 := min(img.Bounds().Max.X, int(r.X+r.W)), min(img.Bounds().Max.Y, int(r.Y+r.H))
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if isBlue(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	plain := rectFor("plain")
	link := rectFor("链接")
	plainBelow := ui.Rect{X: plain.X, Y: plain.Y + plain.H - 4, W: plain.W, H: 8}
	linkBelow := ui.Rect{X: link.X, Y: link.Y + link.H - 4, W: link.W, H: 8}
	baselinePlain := countBlue(plain)
	baselinePlainBelow := countBlue(plainBelow)
	baselineBlue := countBlue(linkBelow)

	tt.HoldModifiers(ui.Cmd)
	tt.MoveTo(ui.Point{X: plain.X + plain.W/2, Y: plain.Y + plain.H/2})
	tt.Frame()
	tt.Frame()
	if n := countBlue(plain); n != baselinePlain {
		t.Fatalf("non-link text turned blue on Cmd+hover: %d -> %d px", baselinePlain, n)
	}
	if n := countBlue(plainBelow); n != baselinePlainBelow {
		t.Fatalf("non-link text got underlined on Cmd+hover: %d -> %d px", baselinePlainBelow, n)
	}

	tt.MoveTo(ui.Point{X: link.X + link.W/2, Y: link.Y + link.H/2})
	tt.Frame()
	tt.Frame()
	if n := countBlue(linkBelow); n < baselineBlue+10 {
		t.Fatalf("link underline missing on Cmd+hover: %d extra px", n-baselineBlue)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	tt.Frame()
	if n := countBlue(linkBelow); n != baselineBlue {
		t.Fatalf("link underline stayed after releasing Cmd: %d extra px", n-baselineBlue)
	}
}

func TestLiveReaderImageBlockClickPlacesCursor(t *testing.T) {
	const source = "# Title\n\n![图](missing.png)\n\nAfter\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	field, _ := tt.AccessByRole(ui.RoleTextField, "")
	top, bottom := st.LineTop(2), st.LineTop(4)
	tt.ClickAt(ui.Point{X: field.Bounds.X + 300, Y: field.Bounds.Y + float32(top+(bottom-top)/2)})
	if line := st.Buffer.Snapshot().LineOf(st.Cursor()); line != 2 {
		t.Fatalf("clicking the image block placed the caret on line %d, want line 2", line)
	}
}

func TestLiveReaderImageNextLineKeepsImage(t *testing.T) {
	t.Run("typing below blank line keeps image", func(t *testing.T) {
		const source = "![图](missing.png)\n\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		at := len("![图](missing.png)\n")
		st.Select(at, at)
		tt.Frame()
		before, ok := st.Rect(at)
		if !ok {
			t.Fatal("caret below image is not laid out")
		}
		tt.Type("hello")
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if got, want := st.Buffer.String(), "![图](missing.png)\nhello\n"; got != want {
			t.Fatalf("source = %q, want %q", got, want)
		}
		after, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("caret after typing is not laid out")
		}
		if abs(after.Y-before.Y) > 0.5 {
			t.Fatalf("caret jumped from Y=%g to Y=%g after typing below image", before.Y, after.Y)
		}
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	})
	t.Run("text directly after image line keeps image", func(t *testing.T) {
		const source = "![图](missing.png)\nhello\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		placeholder, ok := tt.Find("图片加载失败 · 图")
		if !ok {
			t.Fatal("image block is missing when text follows on the next line")
		}
		field, _ := tt.AccessByRole(ui.RoleTextField, "")
		r, ok := st.Rect(strings.Index(source, "hello"))
		if !ok {
			t.Fatal("text below image is not laid out")
		}
		if got := field.Bounds.Y + r.Y; got < placeholder.Y+placeholder.H-1 {
			t.Fatalf("text below image overlaps the image: text Y=%g, image bottom=%g", got, placeholder.Y+placeholder.H)
		}
	})
	t.Run("typing directly below image keeps image", func(t *testing.T) {
		const source = "![图](missing.png)\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		at := len(source)
		st.Select(at, at)
		tt.Frame()
		before, ok := st.Rect(at)
		if !ok {
			t.Fatal("caret below image is not laid out")
		}
		tt.Type("hello")
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if got, want := st.Buffer.String(), "![图](missing.png)\nhello"; got != want {
			t.Fatalf("source = %q, want %q", got, want)
		}
		after, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("caret after typing is not laid out")
		}
		if abs(after.Y-before.Y) > 0.5 {
			t.Fatalf("caret jumped from Y=%g to Y=%g after typing below image", before.Y, after.Y)
		}
		waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
		if rep, ok := liveReplacementAt(st, 0); !ok || rep.Start != 0 || rep.End < len("![图](missing.png)") {
			t.Fatalf("image source was revealed after typing below it: %+v, found=%v", rep, ok)
		}
	})
}

func TestLiveReaderTypingBelowTableKeepsCaretPosition(t *testing.T) {
	const source = "![图](missing.png)\n\n| A | B |\n| --- | --- |\n| C | D |\n\n\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	at := st.Buffer.Snapshot().LineStart(6)
	st.Select(at, at)
	tt.Frame()
	before, ok := st.Rect(at)
	if !ok {
		t.Fatal("caret below table is not laid out")
	}
	tt.Type("a")
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	after, ok := st.Rect(st.Cursor())
	if !ok {
		t.Fatal("caret after typing is not laid out")
	}
	if abs(after.Y-before.Y) > 0.5 {
		t.Fatalf("caret jumped from Y=%g to Y=%g after typing below table", before.Y, after.Y)
	}
}

func TestLiveReaderFailedImagePlaceholderKeepsWidth(t *testing.T) {
	const source = "![图](http://127.0.0.1:1/missing.png)\n"
	_, tt := openLiveReader(t, source)
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
	r, ok := tt.Find("图片加载失败 · 图")
	if !ok {
		t.Fatal("failed image placeholder is not shown")
	}
	if r.W < 150 || r.H < 40 {
		t.Fatalf("failed image placeholder is %gx%g, want a horizontal placeholder", r.W, r.H)
	}
	if err := tt.Click("重试加载图片"); err != nil {
		t.Fatalf("retry button is unreachable: %v", err)
	}
	waitApp(t, tt, func() bool { return tt.HasText("图片加载失败 · 图") })
}

func TestLiveReaderPlainTableCellKeepsTypographyWhenClicked(t *testing.T) {
	const body = "普通文字 WiWi 123"
	const header = "表头文字 WiWi 123"
	const source = "正文\n\n| " + header + " | 左 |\n| ---: | --- |\n| " + body + " | 右 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.CursorShape = editor.CursorNone

	for _, tc := range []struct {
		text string
		cell int
	}{
		{body, 2},
		{header, 0},
	} {
		t.Run(tc.text, func(t *testing.T) {
			st.Select(0, 0)
			tt.Frame()
			cell := liveTableCells(tt)[tc.cell].Bounds
			before := tt.Image()
			tt.ClickAt(ui.Point{X: cell.X + cell.W - 60, Y: cell.Y + cell.H/2})
			tt.Frame()
			start := strings.Index(source, tc.text)
			if got := st.Cursor(); got < start || got > start+len(tc.text) {
				t.Fatalf("click placed the caret at %d, outside %q", got, tc.text)
			}
			after := tt.Image()
			minX, maxX := int(math.Ceil(float64(cell.X)))+2, int(cell.X+cell.W)-2
			minY, maxY := int(math.Ceil(float64(cell.Y)))+2, int(cell.Y+cell.H)-2
			changed := 0
			for y := minY; y < maxY; y++ {
				for x := minX; x < maxX; x++ {
					if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
						changed++
					}
				}
			}
			if changed != 0 {
				t.Errorf("clicking changed %d pixels within the cell", changed)
			}
		})
	}
}

func TestLiveReaderTableHeaderClickKeepsInlineCaretAndStyle(t *testing.T) {
	const source = "正文\n\n| 左边 | 右边 |\n| --- | --- |\n| 含义 | 单元 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(0, 0)
	tt.Frame()

	text, ok := tt.Find("左边")
	if !ok {
		t.Fatal("rendered table header is outside the editor")
	}
	th := markdownTheme()
	wordWidth := ui.ShapeText("左边", style.Of(
		style.Font(th.Font),
		style.FontSize(th.FontSize),
		style.FontWeight(th.StrongWeight),
		style.LineHeight(th.LineHeight),
		style.LetterSpacing(markdownLetterSpacing),
	), 0).Width
	tt.ClickAt(ui.Point{X: text.X + wordWidth/2, Y: text.Y + text.H/2})
	tt.Frame()

	want := strings.Index(source, "左边") + len("左")
	if got := st.Cursor(); got != want {
		t.Errorf("clicked table header caret = %d, want %d between 左 and 边", got, want)
	}

	var header editor.Font
	for _, style := range st.LineStyles() {
		if style.Line == 2 {
			header = style.Font
			break
		}
	}
	if want := int(th.StrongWeight); header.Weight != want {
		t.Errorf("active table header weight = %d, want %d", header.Weight, want)
	}
}

func TestLiveReaderFormattedTableCellEditsWithoutRevealingSource(t *testing.T) {
	const source = "正文\n\n| **粗体** | 右 |\n| --- | --- |\n| 甲 | 乙 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(0, 0)
	tt.Frame()

	text, ok := tt.Find("粗体")
	if !ok {
		t.Fatal("rendered bold cell is outside the editor")
	}
	th := markdownTheme()
	wordWidth := ui.ShapeText("粗体", style.Of(
		style.Font(th.Font),
		style.FontSize(th.FontSize),
		style.FontWeight(th.StrongWeight),
		style.LineHeight(th.LineHeight),
		style.LetterSpacing(markdownLetterSpacing),
	), 0).Width
	tt.ClickAt(ui.Point{X: text.X + wordWidth/2, Y: text.Y + text.H/2})
	tt.Frame()

	start := strings.Index(source, "**粗体**")
	if got, want := st.Cursor(), start+len("**粗"); got != want {
		t.Fatalf("clicked bold cell caret = %d, want %d inside the rendered word", got, want)
	}
	tt.Type("X")
	if got, want := st.Buffer.String(), strings.Replace(source, "**粗体**", "**粗X体**", 1); got != want {
		t.Fatalf("editing bold cell = %q, want %q", got, want)
	}
	tt.Frame()
	for _, replacement := range st.Replacements() {
		if replacement.Start <= start && start < replacement.End {
			if replacement.Editable == nil || spansPlainText(replacement.Editable.Spans) != "粗X体" {
				t.Fatalf("active bold cell still shows its Markdown source: %+v", replacement)
			}
			return
		}
	}
	t.Fatal("active bold cell has no rendered replacement")
}

func TestLiveReaderTableLayoutStaysStableWhenCellHasCaret(t *testing.T) {
	const source = "正文\n\n| 类型 | 常见写法 | **含义** |\n| --- | --- | --- |\n| 寄存器 | `rax`, `rbx`, `rdi` | CPU 内部的超快临时变量 |\n| 内存 | `[rbp - 4]` | 带方括号，表示去该地址取数据 |\n| 立即数 | `10`, `0x1f` | 写死的常量数字 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(0, 0)
	tt.Frame()

	before := liveTableCells(tt)
	if len(before) != 12 {
		t.Fatalf("table has %d accessible cells, want 12", len(before))
	}

	at := strings.Index(source, "**含义**")
	caret, placed := st.Rect(at)
	field, focused := tt.AccessByRole(ui.RoleTextField, "")
	if !placed || !focused {
		t.Fatal("table header is outside the editor")
	}
	tt.ClickAt(ui.Point{
		X: field.Bounds.X + caret.X + caret.W/2,
		Y: field.Bounds.Y + caret.Y + caret.H/2,
	})
	tt.Frame()

	after := liveTableCells(tt)
	if len(after) != len(before) {
		t.Fatalf("active cell left table with %d accessible cells, want %d rendered cells", len(after), len(before))
	}
	for i := range before {
		want, got := before[i].Bounds, after[i].Bounds
		if abs(want.X-got.X) > 1 || abs(want.Y-got.Y) > 1 ||
			abs(want.W-got.W) > 1 || abs(want.H-got.H) > 1 {
			t.Fatalf("table cell %d moved from %+v to %+v when it got the caret", i, want, got)
		}
	}

	var active *editor.Replacement
	for _, replacement := range st.Replacements() {
		if replacement.Start <= at && at < replacement.End {
			active = &replacement
			break
		}
	}
	if active == nil || active.Editable == nil {
		t.Fatal("active table cell is not rendered as editable rich text")
	}
	if got := spansPlainText(active.Editable.Spans); got != "含义" {
		t.Fatalf("active table cell renders %q, want the Markdown syntax hidden", got)
	}
}

func TestLiveReaderActiveTableCellKeepsRightAlignment(t *testing.T) {
	const source = "正文\n\n| 左 | 中 | **右** |\n| --- | --- | ---: |\n| A | B | C |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(0, 0)
	tt.Frame()

	before := liveTableCells(tt)
	if len(before) != 6 {
		t.Fatalf("table has %d accessible cells, want 6", len(before))
	}
	at := strings.Index(source, "**右**")
	caret, placed := st.Rect(at)
	field, focused := tt.AccessByRole(ui.RoleTextField, "")
	if !placed || !focused {
		t.Fatal("table header is outside the editor")
	}
	tt.ClickAt(ui.Point{
		X: field.Bounds.X + caret.X + caret.W/2,
		Y: field.Bounds.Y + caret.Y + caret.H/2,
	})
	tt.Frame()

	end, placed := st.Rect(at + len("**右**"))
	if !placed {
		t.Fatal("active table header source is outside the editor")
	}
	th := markdownTheme()
	line := th.FontSize * th.LineHeight
	padX := float32(math.Round(float64(line * 0.4)))
	wantRight := before[2].Bounds.X + before[2].Bounds.W - padX
	gotRight := field.Bounds.X + end.X
	if abs(gotRight-wantRight) > 1 {
		t.Errorf("active header source right edge = %g, want %g", gotRight, wantRight)
	}
}

func TestLiveReaderTableDrawsSharedCellBorders(t *testing.T) {
	const source = "正文\n\n| 类型 | 常见写法 | 含义 |\n| --- | --- | --- |\n| 寄存器 | `rax`, `rbx`, `rdi` | CPU 内部的超快临时变量 |\n| 内存 | `[rbp - 4]` | 带方括号，表示去该地址取数据 |\n| 立即数 | `10`, `0x1f` | 写死的常量数字 |\n"
	a, tt := openLiveReader(t, source)
	a.ActiveTab().Editor.Select(0, 0)
	tt.Frame()

	cells := liveTableCells(tt)
	if len(cells) != 12 {
		t.Fatalf("table has %d accessible cells, want 12", len(cells))
	}
	var header []ui.AccessInfo
	for _, cell := range cells {
		if cell.Bounds.Y == cells[0].Bounds.Y {
			header = append(header, cell)
		}
	}
	if len(header) != 3 {
		t.Fatalf("header has %d cells, want 3", len(header))
	}

	img := tt.Image()
	for col := 1; col < len(header); col++ {
		x := int(header[col].Bounds.X)
		y := int(header[col].Bounds.Y + header[col].Bounds.H/2)
		if !hasBorderAround(img, x, y, true) {
			t.Errorf("column %d has no visible border at (%d,%d)", col, x, y)
		}
	}

	first := cells[0].Bounds
	y := int(cells[3].Bounds.Y)
	x := int(first.X + first.W/2)
	if !hasBorderAround(img, x, y, false) {
		t.Errorf("header and first body row have no visible border at (%d,%d)", x, y)
	}

	at := strings.Index(source, "含义")
	a.ActiveTab().Editor.Select(at, at)
	tt.Frame()
	img = tt.Image()
	headerCell := header[2].Bounds
	if !isTableCellHeader(img, int(headerCell.X+10), int(headerCell.Y+headerCell.H-8)) {
		t.Error("active table header did not keep its inset background")
	}
}

func liveTableCells(tt *ui.Tester) []ui.AccessInfo {
	var cells []ui.AccessInfo
	for _, node := range tt.AccessAll() {
		if node.Name != "编辑表格单元格" || node.Bounds.W <= 0 || node.Bounds.H <= 0 {
			continue
		}
		if node.Role != ui.RoleCell && node.Role != ui.RoleColumnHeader {
			continue
		}
		cells = append(cells, node)
	}
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].Bounds.Y != cells[j].Bounds.Y {
			return cells[i].Bounds.Y < cells[j].Bounds.Y
		}
		return cells[i].Bounds.X < cells[j].Bounds.X
	})
	return cells
}

func hasBorderAround(img *image.RGBA, x, y int, vertical bool) bool {
	border := func(x, y int) bool {
		if x < 0 || y < 0 || x >= img.Bounds().Max.X || y >= img.Bounds().Max.Y {
			return false
		}
		c := img.RGBAAt(x, y)
		return c.R < 242 && c.G < 242 && c.B < 245
	}
	if vertical {
		for dx := -1; dx <= 1; dx++ {
			if border(x+dx, y) {
				return true
			}
		}
		return false
	}
	for dy := -1; dy <= 1; dy++ {
		if border(x, y+dy) {
			return true
		}
	}
	return false
}

func isTableCellHeader(img *image.RGBA, x, y int) bool {
	if x < 0 || y < 0 || x >= img.Bounds().Max.X || y >= img.Bounds().Max.Y {
		return false
	}
	c := img.RGBAAt(x, y)
	return c.R >= 243 && c.R <= 251 && c.G >= 243 && c.G <= 251 && c.B >= 244 && c.B <= 252
}

func liveReplacementAt(st *editor.State, at int) (editor.Replacement, bool) {
	for _, replacement := range st.Replacements() {
		if replacement.Start <= at && at < replacement.End {
			return replacement, true
		}
	}
	return editor.Replacement{}, false
}

func liveLineStyle(st *editor.State, line int) (editor.LineStyle, bool) {
	for _, style := range st.LineStyles() {
		if style.Line == line {
			return style, true
		}
	}
	return editor.LineStyle{}, false
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestLiveReaderNestedQuoteDepth(t *testing.T) {
	const source = "> 一层\n> > 二层\n> > > 三层\n"
	a, _ := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
	live.projection.read(st.Buffer.Snapshot())

	for line, want := range []int{1, 2, 3} {
		quote, ok := live.projection.quoteAt(line)
		if !ok || quote.depth != want {
			t.Errorf("line %d quote = %+v, want depth %d", line, quote, want)
		}
		if got := live.projection.quoteDepths[line]; got != want {
			t.Errorf("line %d quote depth = %d, want %d", line, got, want)
		}
		start := st.Buffer.Snapshot().LineStart(line)
		hidden := false
		for _, mark := range live.projection.markers {
			if mark.Start == start && mark.End > start {
				hidden = true
				break
			}
		}
		if !hidden {
			t.Errorf("line %d quote marker is not hidden", line)
		}
	}
}

func TestLiveReaderEscapedPunctuationHidesBackslash(t *testing.T) {
	const source = "\\*不是斜体\\* \\[不是链接\\] \\`不是代码\\` \\# 不是标题\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Frame()
	for _, escaped := range []string{"\\*", "\\[", "\\`", "\\#"} {
		at := strings.Index(source, escaped)
		if at < 0 {
			t.Fatalf("missing escape %q", escaped)
		}
		if replacement, ok := liveReplacementAt(st, at); !ok || replacement.Text != "" {
			t.Errorf("%q rendered as %+v, found=%v", escaped, replacement, ok)
		}
	}
	for _, escaped := range []string{"\\*", "\\[", "\\`", "\\#"} {
		at := strings.Index(source, escaped)
		st.Select(at+1, at+1)
		tt.Frame()
		if replacement, ok := liveReplacementAt(st, at); !ok || replacement.Text != "" {
			t.Errorf("%q was exposed while the caret was in it: %+v", escaped, replacement)
		}
	}
}

func TestLiveReaderInlineMathKeepsFormula(t *testing.T) {
	const source = "行内公式 \\(x+y\\) 结尾\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Frame()
	at := strings.Index(source, `\(`)
	rep, ok := liveReplacementAt(st, at)
	if !ok || rep.Start != at || rep.End != at+len(`\(x+y\)`) || rep.Width <= 0 {
		t.Errorf("inline math rendered as %+v, found=%v", rep, ok)
	}
}

func TestLiveReaderTaskListUsesSingleCheckbox(t *testing.T) {
	const source = "- [ ] 未完成\n- [x] 已完成\n"
	_, tt := openLiveReader(t, source)
	if got := countAccessRole(tt, ui.RoleCheckBox, ""); got != 2 {
		t.Errorf("task checkboxes = %d, want 2", got)
	}
	if _, ok := tt.Find("无序列表圆点"); ok {
		t.Error("task items still render an outer bullet")
	}
}

func TestLiveReaderNestedListMarkers(t *testing.T) {
	const source = "- 一层\n  - 二层\n    - 三层\n      - 四层\n\n1. 一层\n   1. 二层\n      1. 三层\n         1. 四层\n"
	_, tt := openLiveReader(t, source)
	for _, label := range []string{
		"无序列表圆点",
		"无序列表空心圆点",
		"无序列表方块点",
		"无序列表空心方块点",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing unordered marker %q", label)
		}
	}
	for _, label := range []string{
		"拖动有序列表项 1.",
		"拖动有序列表项 a.",
		"拖动有序列表项 i.",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("missing ordered marker %q", label)
		}
	}
}

func TestLiveReaderListMarkersRequireLineStart(t *testing.T) {
	const source = "1. - foo\n- 1. bar\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Frame()
	for _, at := range []int{strings.Index(source, "- foo"), strings.Index(source, "1. bar")} {
		if rep, ok := liveReplacementAt(st, at); ok {
			t.Errorf("marker at %d rendered as %+v, want literal text", at, rep)
		}
	}
	if rep, ok := liveReplacementAt(st, 0); !ok || rep.Label != "拖动有序列表项 1." {
		t.Errorf("line-start ordered marker = %+v, found=%v", rep, ok)
	}
	if rep, ok := liveReplacementAt(st, strings.Index(source, "- 1. bar")); !ok || rep.Label != "拖动无序列表项" {
		t.Errorf("line-start unordered marker = %+v, found=%v", rep, ok)
	}
}

func TestLiveReaderTopLevelListDisallowsLeadingSpace(t *testing.T) {
	t.Run("indented_top_level_stays_plain_text", func(t *testing.T) {
		for _, tc := range []struct {
			name, source string
			markerOffset int
		}{
			{"unordered_one_space", " - 列表项\n", 1},
			{"ordered_one_space", " 1. 列表项\n", 1},
			{"empty_unordered_one_space", " - \n", 1},
			{"empty_ordered_one_space", " 1. \n", 1},
			{"indented_parent_and_child", " - 父项\n   - 子项\n", strings.Index(" - 父项\n   - 子项\n", "- 子项")},
			{"quoted_extra_space", ">  - 引用内空格列表\n", len(">  ")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a, tt := openLiveReader(t, tc.source)
				st := a.ActiveTab().Editor
				tt.Frame()
				if rep, ok := liveReplacementAt(st, tc.markerOffset); ok {
					t.Fatalf("%s rendered marker at %d as %+v, want literal text", tc.name, tc.markerOffset, rep)
				}
				if _, ok := tt.Find("无序列表圆点"); ok {
					t.Fatalf("%s unexpectedly rendered unordered bullet", tc.name)
				}
				if _, ok := tt.Find("拖动有序列表项 1."); ok {
					t.Fatalf("%s unexpectedly rendered ordered badge", tc.name)
				}
			})
		}
	})

	t.Run("enter_on_unrendered_indented_marker_inserts_plain_newline", func(t *testing.T) {
		for _, source := range []string{" - 内容", " 1. 内容"} {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(len(source), len(source))
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			if got, want := st.Buffer.String(), source+"\n"; got != want {
				t.Fatalf("Enter on %q = %q, want %q", source, got, want)
			}
		}
	})

	t.Run("tab_from_line_start_nests_under_previous_item", func(t *testing.T) {
		const source = "4. Finished\n- 发信号\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "发信号")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		if got, want := st.Buffer.String(), "4. Finished\n\t- 发信号\n"; got != want {
			t.Fatalf("Tab at list item = %q, want %q", got, want)
		}
		if _, ok := tt.Find("无序列表空心圆点"); !ok {
			t.Fatal("tabbed item did not render as nested depth-1 bullet")
		}
	})

	t.Run("one_space_below_ordered_item_stays_plain_text", func(t *testing.T) {
		const source = "4. Finished\n - 发信号\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		tt.Frame()
		at := strings.Index(source, "- 发信号")
		if rep, ok := liveReplacementAt(st, at); ok {
			t.Fatalf("one-space marker below ordered item rendered as %+v", rep)
		}
		if _, ok := tt.Find("无序列表圆点"); ok {
			t.Fatal("one-space marker below ordered item rendered unordered bullet")
		}
	})

	t.Run("tab_does_not_indent_under_unrendered_indented_item", func(t *testing.T) {
		const source = " - 假父级\n- 正常项\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "正常项")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("Tab indented under unrendered item: %q", got)
		}
	})
}

func TestLiveReaderOrderedListSourceRenumbering(t *testing.T) {
	t.Run("typing_one_dot_space_updates_source_and_nested_lists", func(t *testing.T) {
		const base = "1. 第一项\n\n"
		a, tt := openLiveReader(t, base)
		st := a.ActiveTab().Editor
		st.Select(len(base), len(base))
		tt.Frame()

		tt.Type("1.")
		tt.Type(" ")
		if got, want := st.Buffer.String(), "1. 第一项\n\n2. "; got != want || st.Cursor() != len(want) {
			t.Fatalf("typing 1. space = %q at %d, want %q at %d", got, st.Cursor(), want, len(want))
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got, want := st.Buffer.String(), "1. 第一项\n\n1."; got != want {
			t.Fatalf("single undo after typing 1. space = %q, want %q", got, want)
		}
		tt.Type(" ")
		tt.Type("第二项")

		// Nested ordered list under item 2: typing "\t1. " after "\t1. 子项一" renumbers to "\t2. ".
		const nested = "1. 第一项\n\n2. 第二项\n\n\t1. 子项一\n\n\t1."
		a2, tt2 := openLiveReader(t, nested)
		st2 := a2.ActiveTab().Editor
		st2.Select(len(nested), len(nested))
		tt2.Frame()
		tt2.Type(" ")
		const wantNested = "1. 第一项\n\n2. 第二项\n\n\t1. 子项一\n\n\t2. "
		if got := st2.Buffer.String(); got != wantNested || st2.Cursor() != len(wantNested) {
			t.Fatalf("nested 1. space = %q at %d, want %q at %d", got, st2.Cursor(), wantNested, len(wantNested))
		}

		// Returning to outer level after nested list renumbers "1. " to "3. ".
		tt2.Type("子项二")
		tt2.Key(0, ui.KeyEnter)
		tt2.Key(0, ui.KeyEnter)
		tt2.Key(0, ui.KeyEnter)
		tt2.Type("1.")
		tt2.Type(" ")
		if got := st2.Buffer.String(); !strings.HasSuffix(got, "\n3. ") {
			t.Fatalf("outer 1. space after nested list = %q, want suffix %q", got, "\n3. ")
		}
	})

	t.Run("enter_in_middle_renumbers_following_items", func(t *testing.T) {
		const source = "1. 甲\n2. 乙\n3. 丙\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		end0 := st.Buffer.Snapshot().LineEnd(0)
		st.Select(end0, end0)
		tt.Frame()

		tt.Key(0, ui.KeyEnter)
		const inserted = "1. 甲\n2. \n3. 乙\n4. 丙\n"
		if got := st.Buffer.String(); got != inserted {
			t.Fatalf("Enter in middle = %q, want %q", got, inserted)
		}

		tt.Key(0, ui.KeyEnter)
		const exited = "1. 甲\n\n2. 乙\n3. 丙\n"
		if got := st.Buffer.String(); got != exited {
			t.Fatalf("second Enter clearing empty item = %q, want %q", got, exited)
		}

		tt.Key(ui.Cmd, ui.KeyZ)
		if got := st.Buffer.String(); got != inserted {
			t.Fatalf("first undo = %q, want %q", got, inserted)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("second undo = %q, want %q", got, source)
		}
	})

	t.Run("tab_and_unindent_renumber_both_lists", func(t *testing.T) {
		const source = "1. 甲\n2. 乙\n3. 丙\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "乙")
		st.Select(at, at)
		tt.Frame()

		tt.Key(0, ui.KeyTab)
		const tabbed = "1. 甲\n\t1. 乙\n2. 丙\n"
		if got := st.Buffer.String(); got != tabbed {
			t.Fatalf("Tab in ordered list = %q, want %q", got, tabbed)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("undo after Tab = %q, want %q", got, source)
		}

		const nested = "1. 甲\n\t1. 乙\n\t2. 丙\n2. 丁\n"
		a2, tt2 := openLiveReader(t, nested)
		st2 := a2.ActiveTab().Editor
		at2 := strings.Index(nested, "乙")
		st2.Select(at2, at2)
		tt2.Frame()

		tt2.Key(ui.Shift, ui.KeyTab)
		const unindented = "1. 甲\n2. 乙\n\t1. 丙\n3. 丁\n"
		if got := st2.Buffer.String(); got != unindented {
			t.Fatalf("Shift+Tab in nested ordered list = %q, want %q", got, unindented)
		}
		tt2.Key(ui.Cmd, ui.KeyZ)
		if got := st2.Buffer.String(); got != nested {
			t.Fatalf("undo after Shift+Tab = %q, want %q", got, nested)
		}

		// Tab on an empty item below a space-indented nested list renumbers to next sibling.
		const spaced = "3. 验证与密钥交换：\n   1. 客户端验证证书\n   2. 客户端生成预主密钥\n"
		a3, tt3 := openLiveReader(t, spaced)
		st3 := a3.ActiveTab().Editor
		st3.Select(len(spaced), len(spaced))
		tt3.Frame()
		tt3.Type("1.")
		tt3.Type(" ")
		tt3.Key(0, ui.KeyTab)
		if got, want := st3.Buffer.String(), spaced+"\t3. "; got != want {
			t.Fatalf("Tab on empty item after space-indented nested list = %q, want %q", got, want)
		}

		// Multi-line selection Tab / Shift+Tab indents and renumbers both nested and outer lists.
		const multi = "3. 验证与密钥交换：\n4. 客户端验证证书\n5. 客户端生成预主密钥\n6. 双方算出密钥\n7. 结束\n"
		a4, tt4 := openLiveReader(t, multi)
		st4 := a4.ActiveTab().Editor
		snap4 := st4.Buffer.Snapshot()
		st4.Select(snap4.LineStart(1), snap4.LineEnd(3))
		tt4.Frame()
		tt4.Key(0, ui.KeyTab)
		got4 := st4.Buffer.String()
		for _, wantLine := range []string{"1. 客户端验证证书", "2. 客户端生成预主密钥", "3. 双方算出密钥", "\n4. 结束\n"} {
			if !strings.Contains(got4, wantLine) {
				t.Fatalf("multi-line Tab = %q, missing %q", got4, wantLine)
			}
		}
		tt4.Key(ui.Shift, ui.KeyTab)
		if got := st4.Buffer.String(); got != multi {
			t.Fatalf("multi-line Shift+Tab = %q, want %q", got, multi)
		}
		tt4.Key(ui.Cmd, ui.KeyZ)
		if got := st4.Buffer.String(); got != got4 {
			t.Fatalf("undo after multi-line Shift+Tab = %q, want %q", got, got4)
		}
	})

	t.Run("delete_renumbers_and_preserves_custom_start", func(t *testing.T) {
		const source = "1. 甲\n2. 乙\n3. 丙\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "乙")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), "1. 甲\n乙\n2. 丙\n"; got != want {
			t.Fatalf("Backspace removing item 2 marker = %q, want %q", got, want)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("undo after Backspace = %q, want %q", got, source)
		}

		// Deleting first item preserves the list's starting number (1 or custom 5),
		// and removing the first item of a nested list keeps remaining sub-items valid.
		for _, tc := range []struct {
			name, src, want string
			delLine         int
		}{
			{"start_1", "1. 甲\n2. 乙\n3. 丙\n", "1. 乙\n2. 丙\n", 0},
			{"custom_start_5", "5. 甲\n6. 乙\n7. 丙\n", "5. 乙\n6. 丙\n", 0},
			{"nested_first_item", "1. 甲\n\t1. 乙\n\t2. 丙\n\t3. 丁\n", "1. 甲\n\t1. 丙\n\t2. 丁\n", 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a, tt := openLiveReader(t, tc.src)
				st := a.ActiveTab().Editor
				snap := st.Buffer.Snapshot()
				st.Select(snap.LineStart(tc.delLine), snap.LineStart(tc.delLine+1))
				tt.Frame()
				tt.Key(0, ui.KeyBackspace)
				if got := st.Buffer.String(); got != tc.want {
					t.Fatalf("deleting item %d = %q, want %q", tc.delLine, got, tc.want)
				}
				tt.Key(ui.Cmd, ui.KeyZ)
				if got := st.Buffer.String(); got != tc.src {
					t.Fatalf("undo after deleting item = %q, want %q", got, tc.src)
				}
			})
		}
	})

	t.Run("drag_reorder_renumbers_ordered_list", func(t *testing.T) {
		const source = "1. 甲\n2. 乙\n3. 丙\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		badge, ok := tt.Find("拖动有序列表项 1.")
		if !ok {
			t.Fatal("ordered-list badge is missing")
		}
		field, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("live editor is missing")
		}
		target, placed := st.Rect(strings.Index(source, "丙"))
		if !placed {
			t.Fatal("drop target is outside the editor")
		}
		to := ui.Point{X: field.Bounds.X + target.X + 12, Y: field.Bounds.Y + target.Y + target.H/2}
		tt.Drag(badge.Center(), to)
		if got, want := st.Buffer.String(), "1. 丙\n2. 乙\n3. 甲\n"; got != want {
			t.Fatalf("drag reorder = %q, want %q", got, want)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("undo after drag reorder = %q, want %q", got, source)
		}
	})

	t.Run("untouched_lists_and_file_open_stay_unmodified", func(t *testing.T) {
		const source = "1. 列表一甲\n1. 列表一乙\n\n中间正文\n\n1. 列表二甲\n1. 列表二乙\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		if st.Buffer.Modified() {
			t.Fatal("opening a file with unnumbered ordered lists modified the buffer")
		}
		end1 := st.Buffer.Snapshot().LineEnd(1)
		st.Select(end1, end1)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		const want = "1. 列表一甲\n2. 列表一乙\n3. \n\n中间正文\n\n1. 列表二甲\n1. 列表二乙\n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("editing first list = %q, want %q", got, want)
		}
	})

	t.Run("insert_above_nested_level2_and_level3_renumbers_following", func(t *testing.T) {
		assertOrderedLabels := func(t *testing.T, st *editor.State, want []string) {
			t.Helper()
			live := newLiveReader(st, &previewRenderCtx{th: markdownTheme()})
			live.projection.read(st.Buffer.Snapshot())
			var ordered []liveMarker
			for _, mark := range live.projection.markers {
				if mark.has(markerOrdered) {
					ordered = append(ordered, mark)
				}
			}
			sort.Slice(ordered, func(i, j int) bool { return ordered[i].Start < ordered[j].Start })
			var got []string
			for _, mark := range ordered {
				got = append(got, live.projection.extraOf(mark).displayLabel)
			}
			if len(got) != len(want) {
				t.Fatalf("ordered labels = %v, want %v (buffer=%q)", got, want, st.Buffer.String())
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("ordered labels = %v, want %v (buffer=%q)", got, want, st.Buffer.String())
				}
			}
		}

		// Level 2: Enter on parent + Tab inserts a new a. above existing a./b.
		const l2 = "1. 外层一\n\t1. 旧a\n\t2. 旧b\n"
		a, tt := openLiveReader(t, l2)
		st := a.ActiveTab().Editor
		st.Select(st.Buffer.Snapshot().LineEnd(0), st.Buffer.Snapshot().LineEnd(0))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Key(0, ui.KeyTab)
		if got, want := st.Buffer.String(), "1. 外层一\n\t1. \n\t2. 旧a\n\t3. 旧b\n"; got != want {
			t.Fatalf("L2 Enter+Tab above a. = %q, want %q", got, want)
		}
		assertOrderedLabels(t, st, []string{"1.", "a.", "b.", "c."})

		// Backspace unindenting the empty a. restores old a./b. numbering.
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), "1. 外层一\n2. \n\t1. 旧a\n\t2. 旧b\n"; got != want {
			t.Fatalf("L2 Backspace after Enter+Tab = %q, want %q", got, want)
		}
		// Re-indent and type text into the new a.
		tt.Key(0, ui.KeyTab)
		tt.Type("新a")
		if got, want := st.Buffer.String(), "1. 外层一\n\t1. 新a\n\t2. 旧a\n\t3. 旧b\n"; got != want {
			t.Fatalf("L2 typing into new a. = %q, want %q", got, want)
		}
		assertOrderedLabels(t, st, []string{"1.", "a.", "b.", "c."})

		// Level 2 loose list: Enter on parent + Tab above loose a./b.
		const l2Loose = "1. 外层一\n\n\t1. 旧a\n\n\t2. 旧b\n"
		a2, tt2 := openLiveReader(t, l2Loose)
		st2 := a2.ActiveTab().Editor
		st2.Select(st2.Buffer.Snapshot().LineEnd(0), st2.Buffer.Snapshot().LineEnd(0))
		tt2.Frame()
		tt2.Key(0, ui.KeyEnter)
		tt2.Key(0, ui.KeyTab)
		if got, want := st2.Buffer.String(), "1. 外层一\n\t1. \n\n\t2. 旧a\n\n\t3. 旧b\n"; got != want {
			t.Fatalf("L2 loose Enter+Tab above a. = %q, want %q", got, want)
		}
		assertOrderedLabels(t, st2, []string{"1.", "a.", "b.", "c."})

		// Level 2: Enter at start of existing a.
		a3, tt3 := openLiveReader(t, l2)
		st3 := a3.ActiveTab().Editor
		atA := st3.Buffer.Snapshot().LineStart(1) + len("\t1. ")
		st3.Select(atA, atA)
		tt3.Frame()
		tt3.Key(0, ui.KeyEnter)
		if got, want := st3.Buffer.String(), "1. 外层一\n\t1. \n\t2. 旧a\n\t3. 旧b\n"; got != want {
			t.Fatalf("L2 Enter at start of a. = %q, want %q", got, want)
		}
		assertOrderedLabels(t, st3, []string{"1.", "a.", "b.", "c."})
		tt3.Key(ui.Cmd, ui.KeyZ)
		if got := st3.Buffer.String(); got != l2 {
			t.Fatalf("undo after L2 Enter at start of a. = %q, want %q", got, l2)
		}

		// Level 3: Enter on a. + Tab inserts new i. above existing i./ii.
		const l3 = "1. 外层一\n\t1. 二级a\n\t\t1. 三级i\n\t\t2. 三级ii\n"
		a4, tt4 := openLiveReader(t, l3)
		st4 := a4.ActiveTab().Editor
		st4.Select(st4.Buffer.Snapshot().LineEnd(1), st4.Buffer.Snapshot().LineEnd(1))
		tt4.Frame()
		tt4.Key(0, ui.KeyEnter)
		tt4.Key(0, ui.KeyTab)
		if got, want := st4.Buffer.String(), "1. 外层一\n\t1. 二级a\n\t\t1. \n\t\t2. 三级i\n\t\t3. 三级ii\n"; got != want {
			t.Fatalf("L3 Enter+Tab above i. = %q, want %q", got, want)
		}
		assertOrderedLabels(t, st4, []string{"1.", "a.", "i.", "ii.", "iii."})

		// Typing first character into an existing empty nested item promotes & renumbers.
		const preEmpty = "1. 外层一\n\t1. \n\t1. 旧a\n\t2. 旧b\n"
		a5, tt5 := openLiveReader(t, preEmpty)
		st5 := a5.ActiveTab().Editor
		atEmpty := st5.Buffer.Snapshot().LineEnd(1)
		st5.Select(atEmpty, atEmpty)
		tt5.Frame()
		tt5.Type("新")
		if got, want := st5.Buffer.String(), "1. 外层一\n\t1. 新\n\t2. 旧a\n\t3. 旧b\n"; got != want {
			t.Fatalf("typing first char into empty nested item = %q, want %q", got, want)
		}
	})
}

func TestLiveReaderListTabIndentsAndBackspaceUnindents(t *testing.T) {
	const source = "- 一\n- 二\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "- 二") + 2
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != "- 一\n\t- 二\n" {
		t.Fatalf("Tab in a list = %q, want a tab before the second marker", got)
	}
	if got := st.Cursor(); got != at+1 {
		t.Errorf("caret after Tab = %d, want %d", got, at+1)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace in a list = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != at {
		t.Errorf("caret after Backspace = %d, want %d", got, at)
	}
}

func TestLiveReaderListTabKeepsFirstTopLevelItem(t *testing.T) {
	const source = "- 一\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	st.Select(2, 2)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Tab on a first top-level item = %q, want %q", got, source)
	}
}

func TestLiveReaderListTabKeepsFirstNestedItem(t *testing.T) {
	const source = "- 父\n  - 子\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "- 子") + 2
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Tab on a first nested item = %q, want %q", got, source)
	}
}

func TestLiveReaderOrderedListTabIndentsAndBackspaceUnindents(t *testing.T) {
	const source = "1. 一\n2. 二\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "2. 二") + 3
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != "1. 一\n\t1. 二\n" {
		t.Fatalf("Tab in an ordered list = %q, want a nested list that starts at 1", got)
	}
	if got := st.Cursor(); got != at+1 {
		t.Errorf("caret after Tab = %d, want %d", got, at+1)
	}
	live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
	live.projection.read(st.Buffer.Snapshot())
	nested := false
	for _, mark := range live.projection.markers {
		if mark.has(markerOrdered) && live.projection.extraOf(mark).depth == 1 {
			nested = true
		}
	}
	if !nested {
		t.Error("tabbed ordered item is not a nested list")
	}
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace in an ordered list = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != at {
		t.Errorf("caret after Backspace = %d, want %d", got, at)
	}
}

func TestLiveReaderNestedListTabIndentsDeeper(t *testing.T) {
	const source = "- 父\n  - 子一\n  - 子二\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "- 子二") + 2
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != "- 父\n  - 子一\n\t  - 子二\n" {
		t.Fatalf("Tab in a nested list = %q, want a tab before the nested marker", got)
	}
	if got := st.Cursor(); got != at+1 {
		t.Errorf("caret after Tab = %d, want %d", got, at+1)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace in a nested list = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != at {
		t.Errorf("caret after Backspace = %d, want %d", got, at)
	}
}

func TestLiveReaderOrderedListTabRenumbersTwoDigits(t *testing.T) {
	const source = "9. 九\n10. 十\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "10. 十") + 4
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := st.Buffer.String(); got != "9. 九\n\t1. 十\n" {
		t.Fatalf("Tab in an ordered list = %q, want the nested list to start at 1", got)
	}
	if got := st.Cursor(); got != at {
		t.Errorf("caret after Tab = %d, want %d", got, at)
	}
	tt.Key(0, ui.KeyBackspace)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Backspace in an ordered list = %q, want %q", got, source)
	}
	if got := st.Cursor(); got != at {
		t.Errorf("caret after Backspace = %d, want %d", got, at)
	}
}

func TestLiveReaderListTabCyclesMarkersAndVisualIndent(t *testing.T) {
	t.Run("unordered_4_level_cycle", func(t *testing.T) {
		const source = "- 一\n- 二\n- 三\n- 四\n- 五\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		tabLine := func(needle string, count int) {
			for range count {
				cur := st.Buffer.String()
				at := strings.Index(cur, needle)
				st.Select(at, at)
				tt.Frame()
				tt.Key(0, ui.KeyTab)
			}
		}
		tabLine("二", 1)
		tabLine("三", 2)
		tabLine("四", 3)
		tabLine("五", 4)
		tt.Frame()

		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(st.Buffer.Snapshot())
		var depths []int
		for _, mark := range live.projection.markers {
			if mark.has(markerUnordered) {
				depths = append(depths, live.projection.extraOf(mark).depth)
			}
		}
		wantDepths := []int{0, 1, 2, 3, 4}
		if len(depths) != len(wantDepths) {
			t.Fatalf("unordered depths = %v, want %v", depths, wantDepths)
		}
		for i, want := range wantDepths {
			if depths[i] != want {
				t.Errorf("line %d depth = %d, want %d", i, depths[i], want)
			}
		}
		for _, label := range []string{"无序列表圆点", "无序列表空心圆点", "无序列表方块点", "无序列表空心方块点"} {
			if _, ok := tt.Find(label); !ok {
				t.Errorf("missing bullet style %q", label)
			}
		}
		// Visual indent should step cleanly (~25px per level), not ~7px.
		cur := st.Buffer.String()
		r0, ok0 := st.Rect(strings.Index(cur, "一"))
		r1, ok1 := st.Rect(strings.Index(cur, "二"))
		if !ok0 || !ok1 || r1.X-r0.X < 20 {
			t.Errorf("level 1 visual indent = %.1fpx, want >= 20px", r1.X-r0.X)
		}
	})

	t.Run("ordered_3_level_cycle_and_shift_tab", func(t *testing.T) {
		const source = "1. 一\n2. 二\n3. 三\n4. 四\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		tabLine := func(needle string, count int) {
			for range count {
				cur := st.Buffer.String()
				at := strings.Index(cur, needle)
				st.Select(at, at)
				tt.Frame()
				tt.Key(0, ui.KeyTab)
			}
		}
		tabLine("二", 1)
		tabLine("三", 2)
		tabLine("四", 3)
		tt.Frame()

		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(st.Buffer.Snapshot())
		var labels []string
		for _, mark := range live.projection.markers {
			if mark.has(markerOrdered) {
				labels = append(labels, live.projection.extraOf(mark).displayLabel)
			}
		}
		wantLabels := []string{"1.", "a.", "i.", "1."}
		if len(labels) != len(wantLabels) {
			t.Fatalf("ordered labels = %v, want %v", labels, wantLabels)
		}
		for i, want := range wantLabels {
			if labels[i] != want {
				t.Errorf("ordered level %d label = %q, want %q", i, labels[i], want)
			}
		}

		// Shift+Tab unindents from anywhere on the item line.
		cur := st.Buffer.String()
		endOfFour := strings.Index(cur, "四") + len("四")
		st.Select(endOfFour, endOfFour)
		tt.Frame()
		tt.Key(ui.Shift, ui.KeyTab)
		if got := st.Buffer.String(); !strings.Contains(got, "\t\t2. 四") {
			t.Fatalf("Shift+Tab on depth-3 ordered item = %q, want depth-2 item", got)
		}
	})

	t.Run("mixed_list_and_space_unindent", func(t *testing.T) {
		const source = "1. 父项\n- 子项\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "子项")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		if got := st.Buffer.String(); got != "1. 父项\n\t- 子项\n" {
			t.Fatalf("Tab nesting unordered under ordered = %q", got)
		}

		const spaceSrc = "- 父\n  - 子\n"
		a2, tt2 := openLiveReader(t, spaceSrc)
		st2 := a2.ActiveTab().Editor
		at2 := strings.Index(spaceSrc, "子")
		st2.Select(at2, at2)
		tt2.Frame()
		tt2.Key(0, ui.KeyBackspace)
		if got := st2.Buffer.String(); got != "- 父\n- 子\n" {
			t.Fatalf("Backspace unindenting space-indented list = %q, want %q", got, "- 父\n- 子\n")
		}
	})

	t.Run("rapid_tabs_without_frames_and_down_navigation", func(t *testing.T) {
		const source = "- 一级项\n- 二级项\n- 三级项\n- 四级项\n- 五级项\n\n1. 一级项\n2. 二级项\n3. 三级项\n4. 四级项\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "二级项")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyTab)
		const want = "- 一级项\n\t- 二级项\n\t\t- 三级项\n\t\t\t- 四级项\n\t\t\t\t- 五级项\n\n1. 一级项\n\t1. 二级项\n\t\t1. 三级项\n\t\t\t1. 四级项\n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("rapid Tab + Down sequence =\n%q\nwant:\n%q", got, want)
		}
	})
}

func TestLiveReaderListTabKeepsEmptyItemsNested(t *testing.T) {
	t.Run("unordered", func(t *testing.T) {
		const source = "- 一\n\t- 二\n\t\t- 三\n\t\t- \n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(len(source)-1, len(source)-1)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		const want = "- 一\n\t- 二\n\t\t- 三\n\t\t\t- \n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("Tab on empty nested item = %q, want %q", got, want)
		}
		tt.Frame()

		snap := st.Buffer.Snapshot()
		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(snap)
		var mark *liveMarker
		for i := range live.projection.markers {
			candidate := &live.projection.markers[i]
			if candidate.has(markerUnordered) && snap.LineOf(candidate.Start) == 3 {
				mark = candidate
				break
			}
		}
		if mark == nil {
			t.Fatal("empty nested item has no list marker after Tab")
		}
		if ex := live.projection.extraOf(*mark); ex == nil || ex.depth != 3 || !mark.has(markerSynthetic) {
			t.Fatalf("empty nested marker = %+v, want synthetic depth 3", *mark)
		}
		if _, ok := tt.Find("无序列表空心方块点"); !ok {
			t.Error("depth-3 unordered item does not render the hollow square bullet")
		}
		style3, ok := liveLineStyle(st, 3)
		if !ok || style3.Navigation.Skip {
			t.Fatalf("empty nested item style = %+v, ok=%v", style3, ok)
		}
		style2, _ := liveLineStyle(st, 2)
		if style3.Inset <= style2.Inset {
			t.Errorf("empty nested inset = %.1f, want deeper than %.1f", style3.Inset, style2.Inset)
		}
		if style2.LineHeight == markdownTheme().LineHeight {
			t.Error("previous list item was misread as a Setext heading")
		}
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("Backspace on empty nested item = %q, want %q", got, source)
		}
	})

	t.Run("ordered", func(t *testing.T) {
		const source = "1. 甲\n\t1. 乙\n\t\t1. 丙\n\t\t2. \n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(len(source)-1, len(source)-1)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		const want = "1. 甲\n\t1. 乙\n\t\t1. 丙\n\t\t\t1. \n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("Tab on empty ordered item = %q, want %q", got, want)
		}
		tt.Frame()

		snap := st.Buffer.Snapshot()
		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(snap)
		var mark *liveMarker
		for i := range live.projection.markers {
			candidate := &live.projection.markers[i]
			if candidate.has(markerOrdered) && snap.LineOf(candidate.Start) == 3 {
				mark = candidate
				break
			}
		}
		if mark == nil {
			t.Fatal("empty ordered item has no list marker after Tab")
		}
		if ex := live.projection.extraOf(*mark); ex == nil || ex.depth != 3 || ex.displayLabel != "1." || !mark.has(markerSynthetic) {
			t.Fatalf("empty ordered marker = %+v, want synthetic depth 3 label 1.", *mark)
		}
		if _, ok := tt.Find("拖动有序列表项 1."); !ok {
			t.Error("depth-3 ordered item does not render the numeric label")
		}
		style3, ok := liveLineStyle(st, 3)
		if !ok || style3.Navigation.Skip {
			t.Fatalf("empty ordered item style = %+v, ok=%v", style3, ok)
		}
		style2, _ := liveLineStyle(st, 2)
		if style3.Inset <= style2.Inset {
			t.Errorf("empty ordered inset = %.1f, want deeper than %.1f", style3.Inset, style2.Inset)
		}
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != source {
			t.Fatalf("Backspace on empty ordered item = %q, want %q", got, source)
		}
	})

	t.Run("cycle_continues_at_next_depth", func(t *testing.T) {
		const unordered = "- 一\n\t- 二\n\t\t- 三\n\t\t\t- 四\n\t\t\t- \n"
		a, tt := openLiveReader(t, unordered)
		st := a.ActiveTab().Editor
		st.Select(len(unordered)-1, len(unordered)-1)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		snap := st.Buffer.Snapshot()
		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(snap)
		found := false
		for _, mark := range live.projection.markers {
			if mark.has(markerUnordered) && snap.LineOf(mark.Start) == 4 {
				found = true
				if ex := live.projection.extraOf(mark); ex == nil || ex.depth != 4 {
					t.Errorf("depth-4 unordered item depth = %+v, want 4", ex)
				}
			}
		}
		if !found {
			t.Fatal("empty unordered item lost its marker at depth 4")
		}

		const ordered = "1. 甲\n\t1. 乙\n\t\t1. 丙\n\t\t\t1. 丁\n\t\t\t1. \n"
		a2, tt2 := openLiveReader(t, ordered)
		st2 := a2.ActiveTab().Editor
		st2.Select(len(ordered)-1, len(ordered)-1)
		tt2.Frame()
		tt2.Key(0, ui.KeyTab)
		tt2.Frame()
		snap2 := st2.Buffer.Snapshot()
		live2 := newLiveReader(a2.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live2.projection.read(snap2)
		found = false
		for _, mark := range live2.projection.markers {
			if mark.has(markerOrdered) && snap2.LineOf(mark.Start) == 4 {
				found = true
				if ex := live2.projection.extraOf(mark); ex == nil || ex.depth != 4 || ex.displayLabel != "a." {
					t.Errorf("depth-4 ordered marker = %+v, want depth 4 label a.", ex)
				}
			}
		}
		if !found {
			t.Fatal("empty ordered item lost its marker at depth 4")
		}
	})

	t.Run("synthetic_sibling_can_indent", func(t *testing.T) {
		const source = "1. 甲\n\t1. 乙\n\t\t1. 丙\n\t\t\t1. \n\t\t\t1. \n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.LastIndex(source, "1. ") + 2
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		const want = "1. 甲\n\t1. 乙\n\t\t1. 丙\n\t\t\t1. \n\t\t\t\t1. \n"
		if got := st.Buffer.String(); got != want {
			t.Fatalf("Tab on synthetic sibling = %q, want %q", got, want)
		}
		tt.Frame()
		snap := st.Buffer.Snapshot()
		live := newLiveReader(a.ActiveTab().Editor, &previewRenderCtx{th: markdownTheme()})
		live.projection.read(snap)
		found := false
		for _, mark := range live.projection.markers {
			if mark.has(markerOrdered) && snap.LineOf(mark.Start) == 4 {
				found = true
				if ex := live.projection.extraOf(mark); ex == nil || ex.depth != 4 || ex.displayLabel != "a." {
					t.Errorf("synthetic sibling marker = %+v, want depth 4 label a.", ex)
				}
			}
		}
		if !found {
			t.Fatal("indented synthetic sibling lost its marker")
		}
	})
}

func TestLiveReaderHeadingLadder(t *testing.T) {
	const source = "# 一\n## 二\n### 三\n#### 四\n##### 五\n###### 六\n"
	a, _ := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	th := markdownTheme()
	for line := 0; line < 6; line++ {
		style, ok := liveLineStyle(st, line)
		if !ok {
			t.Fatalf("heading line %d has no style", line)
		}
		if style.Font.Size <= th.FontSize {
			t.Errorf("heading %d size = %g, want larger than body", line+1, style.Font.Size)
		}
		if line > 0 {
			previous, _ := liveLineStyle(st, line-1)
			if style.Font.Size >= previous.Font.Size {
				t.Errorf("heading %d size = %g, want below heading %d size %g", line+1, style.Font.Size, line, previous.Font.Size)
			}
		}
	}
}

func TestLiveReaderDeleteRemovesAllHeadingHashes(t *testing.T) {
	for level := 1; level <= 6; level++ {
		source := strings.Repeat("#", level) + " 标题\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(0, 0)
		tt.Frame()
		tt.Key(0, ui.KeyDelete)
		if got, want := st.Buffer.String(), "标题\n"; got != want {
			t.Fatalf("Delete at H%d heading start = %q, want %q", level, got, want)
		}
		if got, want := st.Cursor(), 0; got != want {
			t.Errorf("caret after deleting H%d hashes = %d, want %d", level, got, want)
		}
		if style, ok := liveLineStyle(st, 0); ok && style.Font.Size > markdownTheme().FontSize {
			t.Fatalf("heading style survived deleting H%d hashes: %+v", level, style)
		}
	}
}

func TestLiveReaderHeadingDeleteAtVisibleTextStart(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  ui.Key
	}{
		{"macOS delete", ui.KeyBackspace},
		{"forward delete", ui.KeyDelete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const source = "## 你好\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("live editor is missing")
			}
			text, placed := st.Rect(strings.Index(source, "你"))
			if !placed {
				t.Fatal("heading text is outside the editor")
			}
			tt.ClickAt(ui.Point{X: field.Bounds.X + text.X + 1, Y: field.Bounds.Y + text.Y + text.H/2})
			if got, want := st.Cursor(), strings.Index(source, "你"); got != want {
				t.Fatalf("caret after clicking heading text = %d, want %d", got, want)
			}
			tt.Key(0, tc.key)
			if got, want := st.Buffer.String(), "你好\n"; got != want {
				t.Fatalf("delete at heading start = %q, want %q", got, want)
			}
			if got, want := st.Cursor(), strings.Index("你好\n", "你"); got != want {
				t.Errorf("caret after delete = %d, want %d", got, want)
			}
			if style, ok := liveLineStyle(st, 0); ok && style.Font.Size > markdownTheme().FontSize {
				t.Errorf("heading style survived delete: %+v", style)
			}
		})
	}
}

func TestLiveReaderHeadingDeleteAtFormattedTextStart(t *testing.T) {
	const source = "## **你好**\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	text, placed := st.Rect(strings.Index(source, "你"))
	if !placed {
		t.Fatal("heading text is outside the editor")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + text.X + 1, Y: field.Bounds.Y + text.Y + text.H/2})
	if got, want := st.Cursor(), strings.Index(source, "你"); got != want {
		t.Fatalf("caret after clicking formatted heading text = %d, want %d", got, want)
	}
	tt.Key(0, ui.KeyBackspace)
	if got, want := st.Buffer.String(), "**你好**\n"; got != want {
		t.Fatalf("delete at formatted heading start = %q, want %q", got, want)
	}
	if got, want := st.Cursor(), strings.Index("**你好**\n", "你"); got != want {
		t.Errorf("caret after delete = %d, want %d", got, want)
	}
}

func TestLiveReaderHeadingDeleteClearsIndent(t *testing.T) {
	for _, source := range []string{"  ## 你好\n", "   ##   你好\n", "##\t你好\n"} {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		field, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("live editor is missing")
		}
		text, placed := st.Rect(strings.Index(source, "你"))
		if !placed {
			t.Fatal("heading text is outside the editor")
		}
		tt.ClickAt(ui.Point{X: field.Bounds.X + text.X + 1, Y: field.Bounds.Y + text.Y + text.H/2})
		tt.Key(0, ui.KeyDelete)
		if got, want := st.Buffer.String(), "你好\n"; got != want {
			t.Fatalf("deleting indented heading %q = %q, want %q", source, got, want)
		}
		if got := st.Cursor(); got != 0 {
			t.Errorf("caret after deleting indented heading %q = %d, want 0", source, got)
		}
	}
}

func TestLiveReaderHeadingDeleteInsideTextKeepsHeading(t *testing.T) {
	const source = "## 你好\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "好")
	st.Select(at, at)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	if got, want := st.Buffer.String(), "## 你\n"; got != want {
		t.Fatalf("delete inside heading text = %q, want %q", got, want)
	}
	if style, ok := liveLineStyle(st, 0); !ok || style.Font.Size != liveHeading(markdownTheme(), 0, 2).Font.Size {
		t.Errorf("heading style after deleting text = %+v, want H2", style)
	}
}

func TestLiveReaderHeadingLeftEdgeTypingKeepsHeading(t *testing.T) {
	th := markdownTheme()

	t.Run("left_arrow_and_ime_across_h1_to_h6", func(t *testing.T) {
		for level := 1; level <= 6; level++ {
			prefix := strings.Repeat("#", level) + " "
			source := "# Vless\n\n" + prefix + "概念\n"
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			afterFirstRune := strings.Index(source, "念")
			st.Select(afterFirstRune, afterFirstRune)
			tt.Frame()

			tt.Key(0, ui.KeyLeft)
			wantCaret := strings.Index(source, "概念")
			if got := st.Cursor(); got != wantCaret {
				t.Fatalf("H%d Left to heading start = %d, want %d", level, got, wantCaret)
			}

			tt.Compose("jianyao", len("jianyao"))
			tt.Type("简要")
			want := "# Vless\n\n" + prefix + "简要概念\n"
			if got := st.Buffer.String(); got != want {
				t.Fatalf("H%d typing at left edge = %q, want %q", level, got, want)
			}
			if style, ok := liveLineStyle(st, 2); !ok || style.Font.Size != liveHeading(th, 2, level).Font.Size {
				t.Fatalf("H%d heading style lost after typing: %+v", level, style)
			}

			// Moving left past the heading start still reaches the previous line.
			st.Select(wantCaret, wantCaret)
			tt.Frame()
			tt.Key(0, ui.KeyLeft)
			if got, wantPrev := st.Cursor(), len("# Vless"); got != wantPrev {
				t.Fatalf("H%d second Left = %d, want previous line end %d", level, got, wantPrev)
			}
		}
	})

	t.Run("home_and_selection_preserve_heading_prefix", func(t *testing.T) {
		const source = "## 概念\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		st.Select(strings.Index(source, "念"), strings.Index(source, "念"))
		tt.Frame()

		tt.Key(0, ui.KeyHome)
		tt.Type("简要")
		if got, want := st.Buffer.String(), "## 简要概念\n"; got != want {
			t.Fatalf("typing after Home = %q, want %q", got, want)
		}

		st.Select(strings.Index(st.Buffer.String(), "概念"), strings.Index(st.Buffer.String(), "概念"))
		tt.Frame()
		tt.Key(ui.Shift, ui.KeyHome)
		tt.Type("核心")
		if got, want := st.Buffer.String(), "## 核心概念\n"; got != want {
			t.Fatalf("replacing Shift+Home selection = %q, want %q", got, want)
		}

		st.Select(strings.Index(st.Buffer.String(), "心"), strings.Index(st.Buffer.String(), "心"))
		tt.Frame()
		tt.Key(ui.Shift, ui.KeyLeft)
		tt.Type("简")
		if got, want := st.Buffer.String(), "## 简心概念\n"; got != want {
			t.Fatalf("replacing Shift+Left selection = %q, want %q", got, want)
		}
	})

	t.Run("empty_indented_quoted_and_formatted_headings", func(t *testing.T) {
		for _, tc := range []struct {
			name, source, typed, want string
		}{
			{"empty", "## \n", "概念", "## 概念\n"},
			{"indented", "  ## 概念\n", "简要", "  ## 简要概念\n"},
			{"quoted", "> ## 概念\n", "简要", "> ## 简要概念\n"},
			{"formatted", "## **概念**\n", "简要", "## 简要**概念**\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a, tt := openLiveReader(t, tc.source)
				st := a.ActiveTab().Editor
				st.Select(0, 0)
				tt.Frame()
				tt.Type(tc.typed)
				if got := st.Buffer.String(); got != tc.want {
					t.Fatalf("typing at start of %s heading = %q, want %q", tc.name, got, tc.want)
				}
				if style, ok := liveLineStyle(st, 0); !ok || style.Font.Size != liveHeading(th, 0, 2).Font.Size {
					t.Fatalf("%s heading style lost after typing: %+v", tc.name, style)
				}
			})
		}
	})

	t.Run("left_arrow_then_delete_still_removes_hashes", func(t *testing.T) {
		for _, key := range []ui.Key{ui.KeyBackspace, ui.KeyDelete} {
			for level := 1; level <= 6; level++ {
				source := strings.Repeat("#", level) + " 概念\n"
				a, tt := openLiveReader(t, source)
				st := a.ActiveTab().Editor
				st.Select(strings.Index(source, "念"), strings.Index(source, "念"))
				tt.Frame()
				tt.Key(0, ui.KeyLeft)
				tt.Key(0, key)
				if got, want := st.Buffer.String(), "概念\n"; got != want {
					t.Fatalf("key %v after Left on H%d = %q, want %q", key, level, got, want)
				}
				if got := st.Cursor(); got != 0 {
					t.Fatalf("caret after key %v on H%d = %d, want 0", key, level, got)
				}
			}
		}
	})

	t.Run("trailing_space_and_backspace_at_heading_end", func(t *testing.T) {
		const source = "## TLS\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		end := len("## TLS")
		st.Select(end, end)
		tt.Frame()
		beforeRect, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("heading caret before space has no layout")
		}

		tt.Type(" ")
		tt.Frame()
		if got, want := st.Buffer.String(), "## TLS \n"; got != want || st.Cursor() != end+1 {
			t.Fatalf("typing space at heading end = %q at %d, want %q at %d", got, st.Cursor(), want, end+1)
		}
		if rep, hidden := liveReplacementAt(st, end); hidden {
			t.Fatalf("trailing space in heading was hidden by %+v", rep)
		}
		afterRect, ok := st.Rect(st.Cursor())
		if !ok || afterRect.X <= beforeRect.X {
			t.Fatalf("caret did not advance after space in heading: before=%g after=%g (ok=%v)", beforeRect.X, afterRect.X, ok)
		}

		tt.Key(0, ui.KeyBackspace)
		tt.Key(0, ui.KeyBackspace)
		if got, want := st.Buffer.String(), "## TL\n"; got != want {
			t.Fatalf("backspace at heading trailing space = %q, want %q", got, want)
		}

		// Closing ATX hashes remain hidden.
		a2, tt2 := openLiveReader(t, "## TLS ##\n")
		st2 := a2.ActiveTab().Editor
		tt2.Frame()
		if _, hidden := liveReplacementAt(st2, len("## TLS")); !hidden {
			t.Fatal("closing ATX heading hashes were not hidden")
		}
	})
}

func TestLiveReaderFormatShortcuts(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
		key                ui.Key
	}{
		{"bold", "alpha beta\n", "**alpha** beta\n", ui.KeyB},
		{"italic", "alpha beta\n", "*alpha* beta\n", ui.KeyI},
		{"strike", "alpha beta\n", "~~alpha~~ beta\n", ui.KeyU},
		{"code", "alpha beta\n", "`alpha` beta\n", ui.KeyE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(0, 5)
			tt.Frame()
			tt.Key(ui.Cmd, tc.key)
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("Cmd+%s = %q, want %q", tc.name, got, tc.want)
			}
			tt.Key(ui.Cmd, tc.key)
			if got := st.Buffer.String(); got != tc.source {
				t.Fatalf("second Cmd+%s = %q, want %q", tc.name, got, tc.source)
			}
		})
	}
}

func TestLiveReaderFormatShortcutsSkipCodeBlocks(t *testing.T) {
	const source = "```go\nalpha beta\n```\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	start := strings.Index(source, "alpha")
	st.Select(start, start+len("alpha beta"))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	if got := st.Buffer.String(); got != source {
		t.Fatalf("Cmd+B inside a code block = %q, want %q", got, source)
	}
}

func TestLiveReaderControlItalicAndInlineCode(t *testing.T) {
	a, tt := openLiveReader(t, "alpha beta\n")
	st := a.ActiveTab().Editor
	st.Select(0, len("alpha"))
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyI)
	if got := st.Buffer.String(); got != "*alpha* beta\n" {
		t.Fatalf("Ctrl+I = %q, want italic", got)
	}
	tt.Advance(150 * time.Millisecond)
	if button, ok := tt.AccessByRole(ui.RoleButton, "斜体"); !ok || !button.Checked {
		t.Fatalf("italic button is not active: %+v", button)
	}
	if button, ok := tt.AccessByRole(ui.RoleButton, "加粗"); !ok || button.Checked {
		t.Fatalf("bold button is active or missing: %+v", button)
	}
	tt.Key(ui.Ctrl, ui.KeyI)
	tt.Key(ui.Ctrl, ui.KeyE)
	if got := st.Buffer.String(); got != "`alpha` beta\n" {
		t.Fatalf("Ctrl+E = %q, want inline code", got)
	}
}

func TestLiveReaderFormatShortcutsOnExistingFormatting(t *testing.T) {
	t.Run("partial selection", func(t *testing.T) {
		a, tt := openLiveReader(t, "**alpha** beta\n")
		st := a.ActiveTab().Editor
		st.Select(3, 4)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyB)
		if got := st.Buffer.String(); got != "alpha beta\n" {
			t.Fatalf("Cmd+B on part of bold = %q", got)
		}
	})
	t.Run("collapsed caret", func(t *testing.T) {
		a, tt := openLiveReader(t, "**alpha** beta\n")
		st := a.ActiveTab().Editor
		st.Select(4, 4)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyB)
		if got := st.Buffer.String(); got != "**alpha** beta\n" || st.Cursor() != 4 {
			t.Fatalf("Cmd+B inside bold changed source or caret: %q at %d", got, st.Cursor())
		}
	})
	t.Run("stacked italic", func(t *testing.T) {
		a, tt := openLiveReader(t, "***alpha*** beta\n")
		st := a.ActiveTab().Editor
		st.Select(3, 8)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyI)
		if got := st.Buffer.String(); got != "**alpha** beta\n" {
			t.Fatalf("Cmd+I inside bold italic = %q", got)
		}
	})
}

func TestLiveReaderFormatToggleWithNestedBoldAndStrike(t *testing.T) {
	cases := []struct {
		name, source, want string
		start, end         int
		key                ui.Key
	}{
		{"remove bold from strike", "~~**alpha**~~ beta\n", "~~alpha~~ beta\n", 4, 13, ui.KeyB},
		{"remove strike from bold", "**~~alpha~~** beta\n", "**alpha** beta\n", 4, 13, ui.KeyU},
		{"add bold inside strike", "~~alpha~~ beta\n", "~~**alpha**~~ beta\n", 2, 9, ui.KeyB},
		{"add strike inside bold", "**alpha** beta\n", "**~~alpha~~** beta\n", 2, 9, ui.KeyU},
		{"merge bold across selection", "**alpha** beta\n", "**alpha beta**\n", 2, 14, ui.KeyB},
		{"cjk nested bold", "这是~~**重要**~~内容\n", "这是~~重要~~内容\n", 10, 20, ui.KeyB},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			st.Select(tc.start, tc.end)
			tt.Frame()
			tt.Key(ui.Cmd, tc.key)
			tt.Frame()
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("toggle = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLiveReaderCodeBlockEnterAndShiftEnter(t *testing.T) {
	for _, tc := range []struct {
		name, source, want, caretPrefix string
		mods                            ui.Modifiers
	}{
		{"exit before prose", "```go\nalpha\n```\nAfter", "```go\nalpha\n```\n\nAfter", "```go\nalpha\n```\n", 0},
		{"exit reuses blank", "```\nalpha\n```\n\nAfter", "```\nalpha\n```\n\nAfter", "```\nalpha\n```\n", 0},
		{"exit at end", "```\nalpha\n```", "```\nalpha\n```\n", "```\nalpha\n```\n", 0},
		{"newline inside", "```\n  alpha\n```", "```\n  al\n  pha\n```", "```\n  al\n  ", ui.Shift},
		{"newline inside quote", "> ```\n>   alpha\n> ```", "> ```\n>   al\n>   pha\n> ```", "> ```\n>   al\n>   ", ui.Shift},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, tc.source)
			st := a.ActiveTab().Editor
			at := strings.Index(tc.source, "alpha") + len("al")
			st.Select(at, at)
			tt.Frame()
			tt.Key(tc.mods, ui.KeyEnter)
			if got := st.Buffer.String(); got != tc.want || st.Cursor() != len(tc.caretPrefix) {
				t.Fatalf("source = %q, caret = %d, want %q at %d", got, st.Cursor(), tc.want, len(tc.caretPrefix))
			}
		})
	}
}

func TestLiveReaderInsertContextMenu(t *testing.T) {
	const before = "前文\n\n"
	const after = "后文\n"
	const source = "前文后文\n\n右键位置\n"
	const remaining = "\n右键位置\n"
	table := "|  |  |\n| --- | --- |\n" + emptyLiveTableRow(2)
	def := settings.Default()
	for _, tc := range []struct {
		label  string
		action settings.ActionID
		want   string
	}{
		{"无序列表", settings.ActionUnorderedList, "前文\n- \n" + after},
		{"有序列表", settings.ActionOrderedList, "前文\n1. \n" + after},
		{"任务列表", settings.ActionTaskList, "前文\n- [ ] \n" + after},
		{"表格", settings.ActionTable, before + table + "\n\n" + after},
		{"代码块", settings.ActionCodeBlock, before + "```\n\n```\n\n" + after},
		{"公式块", settings.ActionMathBlock, before + "$$\n\n$$\n\n" + after},
		{"图片", settings.ActionImage, before + "![]()\n\n" + after},
		{"引用块", settings.ActionBlockquote, "前文\n> \n" + after},
		{"水平分割线", settings.ActionHorizontalRule, before + "---\n\n" + after},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(len("前文"), len("前文"))
			tt.Frame()
			field, ok := tt.AccessByRole(ui.RoleTextField, "")
			if !ok {
				t.Fatal("live editor is missing")
			}
			caret, placed := st.Rect(st.Buffer.Snapshot().LineEnd(2))
			if !placed {
				t.Fatal("right-click line has no layout")
			}
			tt.RightClickAt(ui.Point{
				X: field.Bounds.X + caret.X + 40,
				Y: field.Bounds.Y + caret.Y + caret.H/2,
			})
			tt.Advance(250 * time.Millisecond)
			assertDrawnMenu(t, tt, []string{
				"无序列表", "有序列表", "任务列表", "表格", "代码块", "公式块", "图片", "引用块", "水平分割线",
			})
			if mods, key, hasShortcut := parseShortcut(def.Shortcut(tc.action)); hasShortcut {
				row, ok := tt.AccessByRole(ui.RoleMenuItem, tc.label)
				hint, shown := tt.Find(ui.ShortcutText(mods, key))
				if !ok || !shown || !row.Bounds.Contains(hint.Center()) {
					t.Fatalf("insert %s is missing shortcut hint %q", tc.label, ui.ShortcutText(mods, key))
				}
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			if got, want := st.Buffer.String(), tc.want+remaining; got != want {
				t.Fatalf("inserting %s = %q, want %q", tc.label, got, want)
			}
			if tc.action == settings.ActionImage {
				wantCaret := len(before + "![](")
				if got := st.Cursor(); got != wantCaret {
					t.Fatalf("image caret = %d, want %d", got, wantCaret)
				}
				if rep, hidden := liveReplacementAt(st, wantCaret-1); hidden {
					t.Fatalf("new image source should remain visible while editing URL, got replacement %+v", rep)
				}
			}
			if _, open := tt.AccessByRole(ui.RoleMenu, ""); open {
				t.Fatal("insert menu stayed open")
			}
		})
	}
}

func TestLiveReaderQuickCreateDefaultShortcuts(t *testing.T) {
	const before, after = "前文\n\n", "后文\n"
	table := "|  |  |\n| --- | --- |\n" + emptyLiveTableRow(2)
	def := settings.Default()
	for _, tc := range []struct {
		name   string
		action settings.ActionID
		want   string
	}{
		{"code block", settings.ActionCodeBlock, before + "\n```\n\n```\n\n" + after},
		{"math block", settings.ActionMathBlock, before + "\n$$\n\n$$\n\n" + after},
		{"table", settings.ActionTable, before + "\n" + table + "\n\n" + after},
		{"horizontal rule", settings.ActionHorizontalRule, before + "\n---\n\n" + after},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, before+after)
			st := a.ActiveTab().Editor
			at := st.Buffer.Snapshot().LineStart(1)
			st.Select(at, at)
			tt.Frame()
			mods, key, ok := parseShortcut(def.Shortcut(tc.action))
			if !ok {
				t.Fatalf("action %q has no default shortcut", tc.action)
			}
			tt.Key(mods, key)
			if got := st.Buffer.String(); got != tc.want {
				t.Fatalf("shortcut for %s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}

	t.Run("image source typing and render on leave", func(t *testing.T) {
		a, tt := openLiveReader(t, before+after)
		st := a.ActiveTab().Editor
		at := st.Buffer.Snapshot().LineStart(1)
		st.Select(at, at)
		tt.Frame()
		mods, key, ok := parseShortcut(def.Shortcut(settings.ActionImage))
		if !ok {
			t.Fatal("image action has no default shortcut")
		}
		tt.Key(mods, key)
		tt.Frame()
		if got, want := st.Buffer.String(), before+"\n![]()\n\n"+after; got != want {
			t.Fatalf("image shortcut = %q, want %q", got, want)
		}
		wantCaret := len(before + "\n![](")
		if got := st.Cursor(); got != wantCaret {
			t.Fatalf("image caret = %d, want %d", got, wantCaret)
		}
		// Type URL directly into the empty parentheses; source stays visible while editing.
		tt.Type("pic.png")
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
		if got, want := st.Buffer.String(), before+"\n![](pic.png)\n\n"+after; got != want {
			t.Fatalf("after typing url = %q, want %q", got, want)
		}
		if rep, hidden := liveReplacementAt(st, len(before+"\n")); hidden {
			t.Fatalf("image source disappeared while typing URL: %+v", rep)
		}
		if st.CursorShape == editor.CursorNone {
			t.Fatal("caret disappeared while typing image URL")
		}
		// Moving caret to another line renders the image block.
		st.Select(0, 0)
		tt.Frame()
		if rep, hidden := liveReplacementAt(st, len(before+"\n")); !hidden || rep.End < len(before+"\n![](pic.png)") {
			t.Fatalf("image did not render after leaving the line: rep=%+v, hidden=%v", rep, hidden)
		}
	})
}

func TestLiveReaderPastesClipboardImage(t *testing.T) {
	const before, selected, after = "前文", "替换", "后文"
	a, tt := openLiveReader(t, before+selected+after+"\n")
	st := a.ActiveTab().Editor
	path := a.ActiveTab().Path
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, encoded.Bytes()))))
	st.Select(len(before), len(before)+len(selected))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	source := st.Buffer.String()
	const open = before + "\n\n" + `<img src="`
	const close = `" alt="图片">` + "\n\n" + after + "\n"
	rel, ok := strings.CutPrefix(source, open)
	if !ok {
		t.Fatalf("pasted image source = %q", source)
	}
	rel, ok = strings.CutSuffix(rel, close)
	if !ok {
		t.Fatalf("pasted image is not closed: %q", source)
	}
	if !strings.HasPrefix(rel, "assets/") {
		t.Fatalf("pasted image path = %q, want an assets path", rel)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), filepath.FromSlash(rel))); err != nil {
		t.Fatalf("pasted image file: %v", err)
	}
	waitApp(t, tt, func() bool {
		_, ok := tt.AccessByRole(ui.RoleImage, "图片")
		return ok
	})
}

func TestLiveReaderPastesCopiedImageFile(t *testing.T) {
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	path := a.ActiveTab().Path
	source := filepath.Join(t.TempDir(), "photo.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	encoded := buf.Bytes()
	if err := os.WriteFile(source, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := transfer.FileData(source)
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(data)
	tt.Key(ui.Cmd, ui.KeyV)
	sourceText := st.Buffer.String()
	const open = `<img src="`
	if !strings.HasPrefix(sourceText, open) {
		t.Fatalf("pasted file source = %q", sourceText)
	}
	closeAt := strings.Index(sourceText[len(open):], `" alt="图片">`)
	if closeAt < 0 {
		t.Fatalf("pasted file image is not closed: %q", sourceText)
	}
	rel := sourceText[len(open) : len(open)+closeAt]
	if !strings.HasPrefix(rel, "assets/") || filepath.Ext(rel) != ".png" {
		t.Fatalf("pasted file path = %q, want a png under assets", rel)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(path), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("pasted file image: %v", err)
	}
	if !bytes.Equal(got, encoded) {
		t.Errorf("pasted file image bytes differ from the copied file")
	}
}

func TestLiveReaderPastesLongMarkdown(t *testing.T) {
	source := "# 长文标题\n\n" + strings.Repeat("正文段落，包含 **加粗** 和 `代码`。\n\n", 30) +
		"| 左 | 右 |\n| --- | --- |\n| 甲 | 乙 |\n"
	a, tt := openLiveReader(t, "\n")
	st := a.ActiveTab().Editor
	tt.SetClipboard(source)
	tt.Key(ui.Cmd, ui.KeyV)
	if got := strings.TrimRight(st.Buffer.String(), "\n"); got != strings.TrimRight(source, "\n") {
		t.Fatalf("pasted Markdown = %q, want %q", got, source)
	}
	tt.Advance(250 * time.Millisecond)
	if style, ok := liveLineStyle(st, 0); !ok || style.Font.Size <= markdownTheme().FontSize {
		t.Error("pasted Markdown heading did not render")
	}
	bold := strings.Index(source, "**")
	covered := false
	for _, replacement := range st.Replacements() {
		if replacement.Start <= bold && bold < replacement.End {
			covered = true
			break
		}
	}
	if !covered {
		t.Error("pasted Markdown bold markers were not concealed")
	}
}

func TestLiveTaskListClickTogglesState(t *testing.T) {
	const source = "- [ ] 未完成任务\n> - [x] 引用内已完成\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	collectBoxes := func() (centers []ui.Point, checked []bool) {
		for _, node := range tt.AccessAll() {
			if node.Role == ui.RoleCheckBox {
				centers = append(centers, node.Bounds.Center())
				checked = append(checked, node.Checked)
			}
		}
		return centers, checked
	}
	centers, checked := collectBoxes()
	if len(centers) != 2 {
		t.Fatalf("checkbox count = %d, want 2", len(centers))
	}
	if checked[0] || !checked[1] {
		t.Fatalf("initial states = %v, want [false true]", checked)
	}
	tt.ClickAt(centers[0])
	tt.Advance(50 * time.Millisecond)
	if got, want := st.Buffer.String(), "- [x] 未完成任务\n> - [x] 引用内已完成\n"; got != want {
		t.Fatalf("after checking first = %q, want %q", got, want)
	}
	centers, checked = collectBoxes()
	if len(checked) != 2 || !checked[0] {
		t.Fatalf("first checkbox state after click = %v", checked)
	}
	tt.ClickAt(centers[1])
	tt.Advance(50 * time.Millisecond)
	if got, want := st.Buffer.String(), "- [x] 未完成任务\n> - [ ] 引用内已完成\n"; got != want {
		t.Fatalf("after unchecking quoted = %q, want %q", got, want)
	}
	tt.ClickAt(centers[0])
	tt.Advance(50 * time.Millisecond)
	if got, want := st.Buffer.String(), "- [ ] 未完成任务\n> - [ ] 引用内已完成\n"; got != want {
		t.Fatalf("after unchecking first = %q, want %q", got, want)
	}
}

func TestLiveReaderStructuralUndoRestoresCaret(t *testing.T) {
	t.Run("heading hash delete", func(t *testing.T) {
		const source = "---\ntitle: test\n---\n\n# 标题甲\n\n> [!WARNING]\n> 警告\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "标题甲")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := st.Buffer.String(); got != strings.Replace(source, "# 标题甲", "标题甲", 1) {
			t.Fatalf("after heading backspace = %q", got)
		}
		elsewhere := strings.Index(st.Buffer.String(), "警告")
		st.Select(elsewhere, elsewhere)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyZ)
		if st.Buffer.String() != source || st.Cursor() != at {
			t.Fatalf("undo heading delete = %q at %d, want original at %d", st.Buffer.String(), st.Cursor(), at)
		}
		st.Select(elsewhere, elsewhere)
		tt.Key(ui.Cmd, ui.KeyY)
		wantAt := at - len("# ")
		if st.Cursor() != wantAt {
			t.Fatalf("redo heading delete caret = %d, want %d", st.Cursor(), wantAt)
		}
	})

	t.Run("list indent and unindent", func(t *testing.T) {
		const source = "---\ntitle: test\n---\n\n1. 一级\n   2. 二级\n\n尾段\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "二级")
		st.Select(at, at)
		tt.Frame()
		tt.Key(ui.Shift, ui.KeyTab)
		unindented := st.Buffer.String()
		afterUnindent := st.Cursor()
		if unindented == source {
			t.Fatal("Shift+Tab did not unindent list item")
		}
		elsewhere := strings.Index(unindented, "尾段")
		st.Select(elsewhere, elsewhere)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyZ)
		if st.Buffer.String() != source || st.Cursor() != at {
			t.Fatalf("undo list unindent = %q at %d, want original at %d", st.Buffer.String(), st.Cursor(), at)
		}
		st.Select(elsewhere, elsewhere)
		tt.Key(ui.Cmd, ui.KeyY)
		if st.Buffer.String() != unindented || st.Cursor() != afterUnindent {
			t.Fatalf("redo list unindent = %q at %d, want %q at %d", st.Buffer.String(), st.Cursor(), unindented, afterUnindent)
		}
	})

	t.Run("table exit on enter", func(t *testing.T) {
		const source = "---\ntitle: test\n---\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n尾段\n"
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.Index(source, "1")
		st.Select(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		entered := st.Buffer.String()
		afterEnter := st.Cursor()
		if entered == source {
			t.Fatal("Enter on last table row did not create editable line below")
		}
		elsewhere := strings.Index(entered, "尾段")
		st.Select(elsewhere, elsewhere)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyZ)
		if st.Buffer.String() != source || st.Cursor() != at {
			t.Fatalf("undo table enter = %q at %d, want original at %d", st.Buffer.String(), st.Cursor(), at)
		}
		st.Select(elsewhere, elsewhere)
		tt.Key(ui.Cmd, ui.KeyY)
		if st.Buffer.String() != entered || st.Cursor() != afterEnter {
			t.Fatalf("redo table enter = %q at %d, want %q at %d", st.Buffer.String(), st.Cursor(), entered, afterEnter)
		}
	})
}

func TestLiveReaderTypingOnHTMLBlockSeparator(t *testing.T) {
	const htmlBlock = "<table>\n<tr><td>甲</td></tr>\n</table>\n"
	const following = "\n后文\n"
	const original = htmlBlock + following
	a, tt := openLiveReader(t, original)
	st := a.ActiveTab().Editor
	st.Select(len(htmlBlock), len(htmlBlock))
	tt.Frame()
	tt.Type("新")
	const want = htmlBlock + "\n新" + following
	if got := st.Buffer.String(); got != want || st.Cursor() != len(htmlBlock+"\n新") {
		t.Fatalf("typing after HTML table = %q at %d, want %q at %d", got, st.Cursor(), want, len(htmlBlock+"\n新"))
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := st.Buffer.String(); got != original || st.Cursor() != len(htmlBlock) {
		t.Fatalf("undo after HTML table = %q at %d, want original at %d", got, st.Cursor(), len(htmlBlock))
	}
}

func TestLiveReaderHeadingInlineMathScalesAndConsecutiveBlocksKeepGap(t *testing.T) {
	const source = "# 标题 $O(n)$\n\n正文 $O(n)$\n\n<table>\n<tr><td>A</td></tr>\n</table>\n\n![缺失](missing.png)\n"
	a, _ := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	hAt := strings.Index(source, "$O(n)$")
	pAt := strings.LastIndex(source, "$O(n)$")
	hRep, hOK := liveReplacementAt(st, hAt)
	pRep, pOK := liveReplacementAt(st, pAt)
	if !hOK || !pOK {
		t.Fatalf("inline math replacements missing: heading=%t body=%t", hOK, pOK)
	}
	if hRep.Width <= pRep.Width*1.4 {
		t.Fatalf("heading inline math width = %g, body = %g; expected heading math to scale up", hRep.Width, pRep.Width)
	}
	snap := st.Buffer.Snapshot()
	blankLine := snap.LineOf(strings.Index(source, "![缺失]")) - 1
	for _, ls := range st.LineStyles() {
		if ls.Line == blankLine && ls.LineHeight <= liveCollapsedLineHeight*2 {
			t.Fatalf("blank line %d between HTML table and image collapsed to %g", blankLine, ls.LineHeight)
		}
	}
}

func TestLiveReaderEmptyQuoteDeleteUndoKeepsCaretPosition(t *testing.T) {
	const source = "## 程序运行前需要经历的“翻译”阶段\n\n- 的\n\n> \n\n> \n\n就以cpp为例\n"
	for _, key := range []struct {
		name string
		code ui.Key
	}{
		{"backspace", ui.KeyBackspace},
		{"delete", ui.KeyDelete},
	} {
		t.Run(key.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			at := strings.LastIndex(source, "> ") + len("> ")
			st.Select(at, at)
			tt.Frame()
			before, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("initial caret has no layout")
			}

			tt.Key(0, key.code)
			tt.Frame()
			afterDelete, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("caret after delete has no layout")
			}
			if abs(afterDelete.Y-before.Y) > 0.5 {
				t.Fatalf("delete shifted caret vertically from %g to %g", before.Y, afterDelete.Y)
			}
			if ls, ok := liveLineStyle(st, 5); !ok || !ls.Navigation.Skip || ls.LineHeight != liveQuoteGapHeight {
				t.Fatalf("separator after delete = %+v (ok=%v), want skipped height %g", ls, ok, liveQuoteGapHeight)
			}

			tt.Key(ui.Cmd, ui.KeyZ)
			tt.Frame()
			afterUndo, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("caret after undo has no layout")
			}
			if got := st.Buffer.String(); got != source || st.Cursor() != at {
				t.Fatalf("undo left %q at %d, want %q at %d", got, st.Cursor(), source, at)
			}
			if abs(afterUndo.X-before.X) > 0.5 || abs(afterUndo.Y-before.Y) > 0.5 {
				t.Fatalf("undo shifted caret from (%g, %g) to (%g, %g)", before.X, before.Y, afterUndo.X, afterUndo.Y)
			}
			if ls, ok := liveLineStyle(st, 5); !ok || !ls.Navigation.Skip || ls.LineHeight != liveQuoteGapHeight {
				t.Fatalf("separator after undo = %+v (ok=%v), want skipped height %g", ls, ok, liveQuoteGapHeight)
			}

			tt.Key(0, key.code)
			tt.Key(0, key.code)
			tt.Key(ui.Cmd, ui.KeyZ)
			tt.Key(ui.Cmd, ui.KeyZ)
			tt.Frame()
			afterDoubleUndo, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("caret after double undo has no layout")
			}
			if got := st.Buffer.String(); got != source || st.Cursor() != at {
				t.Fatalf("double undo left %q at %d, want %q at %d", got, st.Cursor(), source, at)
			}
			if abs(afterDoubleUndo.X-before.X) > 0.5 || abs(afterDoubleUndo.Y-before.Y) > 0.5 {
				t.Fatalf("double undo shifted caret from (%g, %g) to (%g, %g)", before.X, before.Y, afterDoubleUndo.X, afterDoubleUndo.Y)
			}
		})
	}

	t.Run("chain delete across skipped separator to list item", func(t *testing.T) {
		a, tt := openLiveReader(t, source)
		st := a.ActiveTab().Editor
		at := strings.LastIndex(source, "> ") + len("> ")
		st.Select(at, at)
		tt.Frame()
		startRect, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("initial caret has no layout")
		}

		// Delete second empty quote -> lands on first empty quote.
		tt.Key(0, ui.KeyBackspace)
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		firstQuoteCaret := strings.Index(source, "> ") + len("> ")
		if st.Cursor() != firstQuoteCaret {
			t.Fatalf("after deleting second quote caret = %d, want %d", st.Cursor(), firstQuoteCaret)
		}
		firstQuoteRect, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("first quote caret has no layout")
		}

		// First delete on first quote clears "> " in place.
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		clearedRect, ok := st.Rect(st.Cursor())
		if !ok || abs(clearedRect.Y-firstQuoteRect.Y) > 0.5 {
			t.Fatalf("clearing first quote shifted caret vertically from %g to %g (ok=%v)", firstQuoteRect.Y, clearedRect.Y, ok)
		}

		// Second delete jumps directly across the skipped separator onto "- 的".
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		const wantAfterChain = "## 程序运行前需要经历的“翻译”阶段\n\n- 的\n\n就以cpp为例\n"
		wantListEnd := strings.Index(wantAfterChain, "- 的") + len("- 的")
		if got := st.Buffer.String(); got != wantAfterChain || st.Cursor() != wantListEnd {
			t.Fatalf("second backspace left %q at %d, want %q at %d", got, st.Cursor(), wantAfterChain, wantListEnd)
		}

		// Undo step 1 returns to the cleared blank line at its exact Y.
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		undoClearedRect, ok := st.Rect(st.Cursor())
		if !ok || abs(undoClearedRect.Y-clearedRect.Y) > 0.5 {
			t.Fatalf("undo to cleared line shifted caret vertically from %g to %g (ok=%v)", clearedRect.Y, undoClearedRect.Y, ok)
		}

		// Remaining undos restore the exact original document and caret rect.
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		restoredRect, ok := st.Rect(st.Cursor())
		if got := st.Buffer.String(); got != source || st.Cursor() != at {
			t.Fatalf("full undo left %q at %d, want %q at %d", got, st.Cursor(), source, at)
		}
		if !ok || abs(restoredRect.X-startRect.X) > 0.5 || abs(restoredRect.Y-startRect.Y) > 0.5 {
			t.Fatalf("full undo shifted caret from (%g, %g) to (%g, %g) (ok=%v)", startRect.X, startRect.Y, restoredRect.X, restoredRect.Y, ok)
		}
	})

	t.Run("paragraph between separators", func(t *testing.T) {
		const para = "第一段\n\n中\n\n第三段\n"
		a, tt := openLiveReader(t, para)
		st := a.ActiveTab().Editor
		at := strings.Index(para, "中") + len("中")
		st.Select(at, at)
		tt.Frame()
		before, ok := st.Rect(st.Cursor())
		if !ok {
			t.Fatal("initial paragraph caret has no layout")
		}
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		afterDelete, ok := st.Rect(st.Cursor())
		if !ok || abs(afterDelete.Y-before.Y) > 0.5 {
			t.Fatalf("clearing paragraph shifted caret vertically from %g to %g (ok=%v)", before.Y, afterDelete.Y, ok)
		}
		// Second backspace skips the separator and lands on "第一段".
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		const wantJoined = "第一段\n\n第三段\n"
		if got := st.Buffer.String(); got != wantJoined || st.Cursor() != len("第一段") {
			t.Fatalf("second backspace on cleared paragraph = %q at %d, want %q at %d", got, st.Cursor(), wantJoined, len("第一段"))
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		afterUndo, ok := st.Rect(st.Cursor())
		if got := st.Buffer.String(); got != para || st.Cursor() != at {
			t.Fatalf("undo paragraph left %q at %d, want %q at %d", got, st.Cursor(), para, at)
		}
		if !ok || abs(afterUndo.X-before.X) > 0.5 || abs(afterUndo.Y-before.Y) > 0.5 {
			t.Fatalf("undo paragraph shifted caret from (%g, %g) to (%g, %g) (ok=%v)", before.X, before.Y, afterUndo.X, afterUndo.Y, ok)
		}
	})
}

func TestLiveReaderClearingFinalParagraphKeepsCaretBaseline(t *testing.T) {
	const prefix = "隐私风险\n\n"
	const source = prefix + "**接入网络**"
	for _, tc := range []struct {
		name string
		key  ui.Key
		at   int
	}{
		{"backspace", ui.KeyBackspace, len(source) - len("**")},
		{"delete", ui.KeyDelete, len(prefix) + len("**")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			st.Select(tc.at, tc.at)
			tt.Frame()
			before, ok := st.Rect(st.Cursor())
			if !ok {
				t.Fatal("missing caret before deletion")
			}
			for range "接入网络" {
				tt.Key(0, tc.key)
			}
			tt.Advance(200 * time.Millisecond)
			if got := st.Buffer.String(); got != prefix || st.Cursor() != len(prefix) {
				t.Fatalf("clearing the last paragraph left %q at %d", got, st.Cursor())
			}
			after, ok := st.Rect(st.Cursor())
			if !ok || abs(before.Y-after.Y) > 0.5 {
				t.Fatalf("caret moved vertically from %g to %g (visible=%t)", before.Y, after.Y, ok)
			}
		})
	}
}

func TestLiveReaderInlineCodeBackgroundsStayAlignedDuringDeferredEdits(t *testing.T) {
	const source = "- **搬运**：`mov` 赋值；`push` / `pop` 压栈与出栈；`lea` 取地址\n" +
		"- **计算**：`add` 加；`sub` 减；`xor` 异或(常见 `xor eax, eax` 用来清零)\n" +
		"- **跳转**：`cmp` 比较两个值；`jmp` 无条件跳；`je` / `jne` 相等或不等时跳；`call` / `ret` 调用或返回函数。\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	at := strings.Index(source, "赋值") + len("赋值")
	st.Select(at, at)
	tt.Frame()

	rest := []string{"push", "pop", "lea", "add", "sub", "xor", "xor eax, eax", "cmp", "jmp", "je", "jne", "call", "ret"}
	spanTexts := func() []string {
		snap := st.Buffer.Snapshot()
		bgs := st.TextBackgrounds()
		got := make([]string, len(bgs))
		for i, b := range bgs {
			got[i] = snap.Slice(b.Start, b.End)
		}
		return got
	}
	assertSpans := func(step string, want []string) {
		t.Helper()
		immediate := st.TextBackgrounds()
		if got := spanTexts(); !slices.Equal(got, want) {
			t.Fatalf("%s immediate code backgrounds = %q, want %q", step, got, want)
		}
		tt.Advance(150 * time.Millisecond)
		if settled := st.TextBackgrounds(); !slices.Equal(immediate, settled) {
			t.Fatalf("%s code backgrounds shifted after debounce:\nimmediate=%+v\nsettled=%+v", step, immediate, settled)
		}
	}

	// Delete "值" and "赋" (deferred plain edits) and space.
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete 值", append([]string{"mov"}, rest...))
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete 赋", append([]string{"mov"}, rest...))
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete space", append([]string{"mov"}, rest...))

	// Step into `mov` and delete/type inside the inline code span.
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete v", append([]string{"mo"}, rest...))
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete o", append([]string{"m"}, rest...))
	tt.Type("x")
	assertSpans("type x", append([]string{"mx"}, rest...))

	// Remove the remaining code span entirely.
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	assertSpans("delete code span", rest)
}

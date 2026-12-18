package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLiveMathBlockClickOpensEditableSourcePopover(t *testing.T) {
	const before = "上方正文\n\n"
	const mathSrc = "$$\nE = mc^2\n$$"
	const after = "\n\n后续正文\n"
	a, tt := openLiveReader(t, before+mathSrc+after)
	st := a.ActiveTab().Editor

	block, ok := tt.AccessByRole(ui.RoleButton, "数学公式")
	if !ok {
		t.Fatal("rendered math block is missing")
	}
	tt.ClickAt(block.Bounds.Center())
	tt.Advance(200 * time.Millisecond)

	field, ok := tt.AccessByRole(ui.RoleTextField, "公式源码")
	if !ok || field.ReadOnly || field.Value != mathSrc {
		t.Fatalf("math source popover field = %+v, want editable %q", field, mathSrc)
	}
	if field.Focused || st.Focused() {
		t.Errorf("opening math source should not show a blinking caret: fieldFocused=%v editorFocused=%v", field.Focused, st.Focused())
	}
	if field.Bounds.Y < block.Bounds.Y+block.Bounds.H {
		t.Errorf("math source popover did not expand below math block: block=%+v field=%+v", block.Bounds, field.Bounds)
	}

	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("$$")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("a^2 + b^2 = c^2")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("$$")
	tt.Key(0, ui.KeyEnter)

	want := before + "$$\na^2 + b^2 = c^2\n$$" + after
	waitApp(t, tt, func() bool { return st.Buffer.String() == want })
	if _, open := tt.AccessByRole(ui.RoleTextField, "公式源码"); open {
		t.Fatal("Enter did not close the math source popover")
	}
}

func TestLiveEmptyMathBlockIsVisibleAndEditable(t *testing.T) {
	const before = "前文\n\n"
	const after = "后文\n"
	a, tt := openLiveReader(t, before+after)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}
	caret, placed := st.Rect(st.Buffer.Snapshot().LineStart(1))
	if !placed {
		t.Fatal("blank line has no layout")
	}
	tt.RightClickAt(ui.Point{
		X: field.Bounds.X + caret.X + 40,
		Y: field.Bounds.Y + caret.Y + caret.H/2,
	})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("公式块"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)

	placeholder, ok := tt.Find("点击输入数学公式")
	if !ok || placeholder.W <= 0 || placeholder.H <= 0 {
		t.Fatalf("empty math block placeholder not visible: found=%v rect=%+v", ok, placeholder)
	}
	srcField, ok := tt.AccessByRole(ui.RoleTextField, "公式源码")
	if !ok || !srcField.Focused || srcField.Value != "$$\n\n$$" {
		t.Fatalf("quick-created math source field = %+v, want focused field with empty math fences", srcField)
	}
	tt.Type("x + y = z")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)

	if got := st.Buffer.String(); !strings.Contains(got, "$$\nx + y = z\n$$") {
		t.Fatalf("edited empty math block = %q", got)
	}
	tt.Type("续写")
	if got := st.Buffer.String(); !strings.Contains(got, "$$\nx + y = z\n$$\n续写") {
		t.Fatalf("typing after closing math source changed the formula or missed the next line: %q", got)
	}
}

func TestLiveNewFormulaCloseRestoresProseFocus(t *testing.T) {
	for _, dismiss := range []string{"Escape", "点击公式", "点击空白处"} {
		t.Run(dismiss, func(t *testing.T) {
			const before = "前文"
			a, tt := openLiveReader(t, before)
			st := a.ActiveTab().Editor
			st.Select(len(before), len(before))
			tt.Frame()
			field, _ := tt.AccessByRole(ui.RoleTextField, "")
			caret, _ := st.Rect(st.Cursor())
			tt.RightClickAt(ui.Point{X: field.Bounds.X + caret.X + 30, Y: field.Bounds.Y + caret.Center().Y})
			tt.Advance(250 * time.Millisecond)
			if err := tt.Click("公式块"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			switch dismiss {
			case "Escape":
				tt.Key(0, ui.KeyEscape)
			case "点击公式":
				formula, ok := tt.AccessByRole(ui.RoleButton, "数学公式")
				if !ok {
					t.Fatal("math preview is missing")
				}
				tt.ClickAt(formula.Bounds.Center())
			case "点击空白处":
				tt.ClickAt(ui.Point{X: field.Bounds.X + 25, Y: field.Bounds.Y + field.Bounds.H - 25})
			}
			tt.Advance(250 * time.Millisecond)
			tt.Type("续写")
			if got, want := st.Buffer.String(), before+"\n\n$$\n\n$$\n续写"; got != want {
				t.Fatalf("typing after %s = %q, want %q", dismiss, got, want)
			}
		})
	}
}

func TestLiveReaderTortureEdgeCases(t *testing.T) {
	const source = `Setext 一级标题
========

> ### 引用内标题

- 实体：&copy; &mdash;
- 前面<!-- 隐藏注释 -->后面

测试脚注[^1]。

[^1]: 第一段。

    - 列表项
`
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	if style, ok := liveLineStyle(st, 0); !ok || style.Font.Size <= markdownTheme().FontSize {
		t.Errorf("Setext heading line 0 not styled as heading: %+v, ok=%v", style, ok)
	}
	if style, ok := liveLineStyle(st, 3); !ok || style.Font.Size <= markdownTheme().FontSize {
		t.Errorf("quoted heading line 3 not styled as heading: %+v, ok=%v", style, ok)
	}
	if rep, ok := liveReplacementAt(st, strings.Index(source, "&copy;")); !ok || rep.Text != "©" {
		t.Errorf("&copy; replacement = %+v, ok=%v", rep, ok)
	}
	if rep, ok := liveReplacementAt(st, strings.Index(source, "&mdash;")); !ok || rep.Text != "—" {
		t.Errorf("&mdash; replacement = %+v, ok=%v", rep, ok)
	}
	if rep, ok := liveReplacementAt(st, strings.Index(source, "<!--")); !ok || rep.Text != "" {
		t.Errorf("HTML comment in list item not hidden: %+v, ok=%v", rep, ok)
	}
	if tt.HasText("前面后面") {
		t.Error("HTML comment list item should render inline rather than duplicate as a separate block")
	}
	// Footnote definitions stay live-editable so the caret moves freely inside them.
	at := strings.Index(source, "第一段") + len("第一")
	if _, covered := liveReplacementAt(st, at); covered {
		t.Fatal("footnote definition body is covered by an opaque replacement")
	}
	st.Select(at, at)
	tt.Frame()
	tt.Type("新")
	if got := st.Buffer.String(); !strings.Contains(got, "[^1]: 第一新段。") {
		t.Errorf("editing inside footnote definition failed: %q", got)
	}
}

func TestLiveReaderNonTextBlocksHideEditorCaretOnClick(t *testing.T) {
	const source = "---\ntitle: \"Meta\"\n---\n\n正文段落\n\n$$\n\n$$\n\n<details>\n<summary>折叠标题</summary>\n\n内部内容\n\n</details>\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	textOffset := strings.Index(source, "正文段落")

	focusProse := func() {
		st.Select(textOffset, textOffset)
		tt.Frame()
		field, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("live editor is missing")
		}
		r, ok := st.Rect(textOffset)
		if !ok {
			t.Fatal("prose caret has no layout")
		}
		tt.ClickAt(ui.Point{X: field.Bounds.X + r.X + 4, Y: field.Bounds.Y + r.Y + r.H/2})
		tt.Frame()
		if !st.Focused() {
			t.Fatal("clicking prose did not focus the editor")
		}
	}

	focusProse()
	fm, ok := tt.AccessByRole(ui.RoleDisclosure, "YAML Front Matter")
	if !ok {
		t.Fatal("YAML Front Matter disclosure is missing")
	}
	if fm.Bounds.H > 36 {
		t.Errorf("YAML Front Matter bar too tall: %.1fpx", fm.Bounds.H)
	}
	tt.ClickAt(fm.Bounds.Center())
	tt.Frame()
	if st.Focused() {
		t.Error("clicking YAML Front Matter left editor focused with caret visible")
	}
	// Clicking inside the expanded YAML Front Matter body must also keep the editor unfocused.
	tt.ClickAt(ui.Point{X: fm.Bounds.Center().X, Y: fm.Bounds.Y + fm.Bounds.H + 16})
	tt.Frame()
	if st.Focused() {
		t.Error("clicking expanded YAML Front Matter body refocused the editor")
	}

	focusProse()
	mathBlock, ok := tt.AccessByRole(ui.RoleButton, "数学公式")
	if !ok {
		t.Fatal("empty math block is missing")
	}
	tt.ClickAt(mathBlock.Bounds.Center())
	tt.Advance(200 * time.Millisecond)
	if st.Focused() {
		t.Error("clicking empty math block left editor focused with caret visible")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)

	focusProse()
	details, ok := tt.AccessByRole(ui.RoleDisclosure, "折叠标题")
	if !ok {
		t.Fatal("details disclosure is missing")
	}
	if details.Bounds.H > 36 {
		t.Errorf("details header bar too tall: %.1fpx", details.Bounds.H)
	}
	tt.ClickAt(details.Bounds.Center())
	tt.Frame()
	if st.Focused() {
		t.Error("clicking details disclosure left editor focused with caret visible")
	}
}

func TestLiveMermaidBlockClickOpensEditableSourcePopover(t *testing.T) {
	const before = "前文\n\n"
	const mermaidSrc = "```mermaid\ngraph LR\n  A --> B\n```"
	const after = "\n\n后文\n"
	a, tt := openLiveReader(t, before+mermaidSrc+after)
	st := a.ActiveTab().Editor

	block, ok := tt.AccessByRole(ui.RoleButton, "Mermaid 图表")
	if !ok {
		t.Fatal("rendered Mermaid block is missing")
	}
	tt.ClickAt(block.Bounds.Center())
	tt.Advance(200 * time.Millisecond)

	if st.Focused() {
		t.Error("clicking Mermaid block left editor focused with caret visible")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Mermaid 源码")
	if !ok || field.ReadOnly || field.Value != mermaidSrc {
		t.Fatalf("mermaid source popover field = %+v, want editable %q", field, mermaidSrc)
	}
	if field.Focused {
		t.Error("opening Mermaid source should not focus the text area before clicking")
	}
	if field.Bounds.Y < block.Bounds.Y+block.Bounds.H {
		t.Errorf("mermaid source popover did not expand below diagram: block=%+v field=%+v", block.Bounds, field.Bounds)
	}

	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("```mermaid")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("graph TD")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("  X --> Y")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("```")
	tt.Key(0, ui.KeyEnter)

	want := before + "```mermaid\ngraph TD\n  X --> Y\n```" + after
	waitApp(t, tt, func() bool { return st.Buffer.String() == want })
	if _, open := tt.AccessByRole(ui.RoleTextField, "Mermaid 源码"); open {
		t.Fatal("Enter did not close the Mermaid source popover")
	}
}

func TestLiveReaderCodeMathMermaidHideCaretOnClick(t *testing.T) {
	const source = "正文段落\n\n```go\nfmt.Println(1)\n```\n\n$$\nE = mc^2\n$$\n\n```mermaid\ngraph LR\n  A --> B\n```\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	proseOff := strings.Index(source, "正文段落")

	focusProse := func() {
		st.Select(proseOff, proseOff)
		tt.Frame()
		field, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatal("live editor is missing")
		}
		r, ok := st.Rect(proseOff)
		if !ok {
			t.Fatal("prose caret has no layout")
		}
		tt.ClickAt(ui.Point{X: field.Bounds.X + r.X + 4, Y: field.Bounds.Y + r.Y + r.H/2})
		tt.Frame()
		if !st.Focused() {
			t.Fatal("clicking prose did not focus the editor")
		}
	}

	focusProse()
	langBtn, ok := tt.AccessByRole(ui.RoleButton, "切换代码块语言")
	if !ok {
		t.Fatal("code block language trigger is missing")
	}
	// Clicking code block header empty area must blur the editor so no caret blinks.
	tt.ClickAt(ui.Point{X: langBtn.Bounds.X + langBtn.Bounds.W + 40, Y: langBtn.Bounds.Center().Y})
	tt.Frame()
	if st.Focused() {
		t.Error("clicking code block header left editor focused with blinking caret")
	}

	// Selection landing inside an opaque math or mermaid block must suppress stand-in caret.
	mathOff := strings.Index(source, "E = mc^2")
	st.Select(mathOff, mathOff)
	tt.Frame()
	if st.CursorShape != editor.CursorNone {
		t.Errorf("math block selection kept CursorShape = %v, want CursorNone", st.CursorShape)
	}
	mermaidOff := strings.Index(source, "graph LR")
	st.Select(mermaidOff, mermaidOff)
	tt.Frame()
	if st.CursorShape != editor.CursorNone {
		t.Errorf("mermaid block selection kept CursorShape = %v, want CursorNone", st.CursorShape)
	}
	// Returning to prose restores the normal bar caret.
	st.Select(proseOff, proseOff)
	tt.Frame()
	if st.CursorShape == editor.CursorNone {
		t.Error("returning to prose left editor cursor hidden")
	}
}

func TestLiveReaderNonEditableHoverShowsArrowCursor(t *testing.T) {
	const source = "---\ntitle: \"Meta\"\n---\n\n正文段落\n\n- [ ] 待办任务\n- 普通列表\n\n$$\nE = mc^2\n$$\n\n<details>\n<summary>折叠面板</summary>\n\n内部内容\n\n</details>\n\n```go\nfmt.Println(1)\n```\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatal("live editor is missing")
	}

	assertCursor := func(name string, pt ui.Point, want s.CursorShape) {
		t.Helper()
		tt.MoveTo(pt)
		if got := tt.Cursor(); got != want {
			t.Errorf("cursor over %s = %v, want %v", name, got, want)
		}
	}

	// Editable prose keeps text I-beam cursor.
	proseOff := strings.Index(source, "正文段落")
	if r, ok := st.Rect(proseOff); ok {
		assertCursor("prose", ui.Point{X: field.Bounds.X + r.X + 4, Y: field.Bounds.Y + r.Y + r.H/2}, s.CursorText)
	}

	for _, item := range []struct {
		name string
		role ui.AccessRole
		find string
	}{
		{"YAML Front Matter", ui.RoleDisclosure, "YAML Front Matter"},
		{"details disclosure", ui.RoleDisclosure, "折叠面板"},
		{"task checkbox", ui.RoleCheckBox, "任务列表项"},
		{"math block", ui.RoleButton, "数学公式"},
		{"code block language header", ui.RoleButton, "切换代码块语言"},
	} {
		node, ok := tt.AccessByRole(item.role, item.find)
		if !ok {
			t.Fatalf("%s (%q) is missing", item.name, item.find)
		}
		assertCursor(item.name, node.Bounds.Center(), s.CursorDefault)
	}

	// Editable code body line keeps text I-beam cursor.
	codeOff := strings.Index(source, "fmt.Println")
	if r, ok := st.Rect(codeOff); ok {
		assertCursor("code body", ui.Point{X: field.Bounds.X + r.X + 4, Y: field.Bounds.Y + r.Y + r.H/2}, s.CursorText)
	}
	// Editable table cell keeps text I-beam cursor.
	cell, ok := tt.AccessByRole(ui.RoleColumnHeader, "编辑表格单元格")
	if !ok {
		t.Fatal("editable table header cell is missing")
	}
	assertCursor("table cell", cell.Bounds.Center(), s.CursorText)
}

func TestLiveReaderDisclosureExpandCollapseMotion(t *testing.T) {
	const source = "---\ntitle: \"Meta\"\nauthor: \"Tester\"\nversion: 2\n---\n\n<details>\n<summary>折叠面板</summary>\n\n第一段说明\n\n第二段说明\n\n</details>\n\n底部锚点\n"
	a, tt := openLiveReader(t, source)
	st := a.ActiveTab().Editor
	anchorOff := strings.Index(source, "底部锚点")

	anchorY := func() float32 {
		r, ok := st.Rect(anchorOff)
		if !ok {
			t.Fatal("anchor line has no layout")
		}
		return r.Y
	}

	for _, label := range []string{"YAML Front Matter", "折叠面板"} {
		t.Run(label, func(t *testing.T) {
			disc, ok := tt.AccessByRole(ui.RoleDisclosure, label)
			if !ok {
				t.Fatalf("%s disclosure is missing", label)
			}
			collapsedY := anchorY()

			// Expand and sample mid-animation.
			tt.ClickAt(disc.Bounds.Center())
			tt.Advance(60 * time.Millisecond)
			midExpandY := anchorY()
			tt.Advance(250 * time.Millisecond)
			expandedY := anchorY()
			if !(midExpandY > collapsedY && midExpandY < expandedY) {
				t.Errorf("%s expand not animated: collapsed=%.1f mid=%.1f expanded=%.1f", label, collapsedY, midExpandY, expandedY)
			}

			// Collapse and sample mid-animation.
			disc, ok = tt.AccessByRole(ui.RoleDisclosure, label)
			if !ok {
				t.Fatalf("%s disclosure missing while open", label)
			}
			tt.ClickAt(disc.Bounds.Center())
			tt.Advance(60 * time.Millisecond)
			midCollapseY := anchorY()
			tt.Advance(250 * time.Millisecond)
			finalY := anchorY()
			if !(midCollapseY < expandedY && midCollapseY > finalY) {
				t.Errorf("%s collapse not animated: expanded=%.1f mid=%.1f final=%.1f", label, expandedY, midCollapseY, finalY)
			}
		})
	}
}

func TestLiveReaderBottomDeleteTwoStepForCodeMathMermaid(t *testing.T) {
	cases := []struct {
		name  string
		block string
	}{
		{"code", "```go\nfmt.Println(1)\n```"},
		{"math", "$$\nE = mc^2\n$$"},
		{"mermaid", "```mermaid\ngraph LR\n  A --> B\n```"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const before = "前文\n\n"
			const after = "\n\n后文\n"
			source := before + tc.block + after
			a, tt := openLiveReader(t, source)
			st := a.ActiveTab().Editor
			blockLine := 2
			if tc.name == "code" {
				blockLine++
			}
			blockTop := float32(st.LineTop(blockLine))
			proseCaret, _ := st.Rect(0)
			textInset := proseCaret.Y - float32(st.LineTop(0)-st.ScrollY())

			// Place caret on the empty line directly below the block.
			at := len(before) + len(tc.block) + 1
			st.Select(at, at)
			tt.Frame()
			beforeFrame := tt.Image()

			// 1st Backspace selects the whole block in blue and hides the caret.
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if st.Buffer.String() != source {
				t.Fatalf("first Backspace modified source: %q", st.Buffer.String())
			}
			if st.CursorShape != editor.CursorNone {
				t.Fatalf("first Backspace kept editor caret visible: %v", st.CursorShape)
			}
			selectedFrame := tt.Image()
			if selectedFrame == beforeFrame {
				t.Fatalf("first Backspace did not paint blue selection highlight around %s block", tc.name)
			}

			// Enter cancels the blue selection and restores the caret below the block.
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if st.Buffer.String() != source || st.Cursor() != at || st.CursorShape == editor.CursorNone {
				t.Fatalf("Enter did not cancel selection cleanly: buf=%q caret=%d shape=%v", st.Buffer.String(), st.Cursor(), st.CursorShape)
			}

			// Two Backspaces select then delete the entire block cleanly.
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if st.Buffer.String() != source || st.CursorShape != editor.CursorNone {
				t.Fatalf("re-selecting %s block failed: buf=%q shape=%v", tc.name, st.Buffer.String(), st.CursorShape)
			}
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			const want = "前文\n\n后文\n"
			if got := st.Buffer.String(); got != want {
				t.Fatalf("second Backspace left %q, want %q", got, want)
			}
			if st.Cursor() != len("前文\n") || st.CursorShape == editor.CursorNone {
				t.Fatalf("deleting %s left caret at %d with shape %v, want visible caret at the start of the blank line", tc.name, st.Cursor(), st.CursorShape)
			}
			if r, ok := st.Rect(st.Cursor()); !ok || abs(r.Y+float32(st.ScrollY())-textInset-blockTop) > 1 {
				t.Fatalf("caret after deleting %s = %v, want an editable line starting at %.1f", tc.name, r, blockTop)
			}
			st.Select(0, 0)
			tt.Key(ui.Cmd, ui.KeyZ)
			if st.Buffer.String() != source || st.Selection() != (editor.Selection{Anchor: at, Head: at}) {
				t.Fatalf("undo left %q with selection %+v, want caret below the restored block at %d", st.Buffer.String(), st.Selection(), at)
			}
			st.Select(0, 0)
			tt.Key(ui.Cmd, ui.KeyY)
			landing := len("前文\n")
			if st.Buffer.String() != want || st.Selection() != (editor.Selection{Anchor: landing, Head: landing}) {
				t.Fatalf("redo left %q with selection %+v, want caret on the empty line at %d", st.Buffer.String(), st.Selection(), landing)
			}
		})
	}
}

func TestLiveReaderDeletingFirstBlockKeepsCaretBeforeNextBlock(t *testing.T) {
	const code = "```\nalpha\n```\n"
	const math = "$$\nx + y\n$$\n"
	a, tt := openLiveReader(t, code+"\n"+math)
	st := a.ActiveTab().Editor
	st.Select(len(code), len(code))
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if st.Buffer.String() != "\n"+math || st.Cursor() != 0 || st.CursorShape == editor.CursorNone {
		t.Fatalf("deleting first block left source %q and caret %d with shape %v", st.Buffer.String(), st.Cursor(), st.CursorShape)
	}
	tt.Type("New")
	if got := st.Buffer.String(); got != "New\n"+math {
		t.Fatalf("typing after deletion produced %q", got)
	}
}

func TestLiveReaderDeletingLastBlockKeepsParagraphSeparation(t *testing.T) {
	const before = "前文\n\n"
	const math = "$$\nx + y\n$$\n"
	a, tt := openLiveReader(t, before+math)
	st := a.ActiveTab().Editor
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if st.Buffer.String() != before || st.Cursor() != len(before) || st.CursorShape == editor.CursorNone {
		t.Fatalf("deleting last block left source %q and caret %d with shape %v", st.Buffer.String(), st.Cursor(), st.CursorShape)
	}
	tt.Type("New")
	if got := st.Buffer.String(); got != before+"New" {
		t.Fatalf("typing after deletion produced %q", got)
	}
}

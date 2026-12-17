package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

type liveInsertMenuTarget struct {
	version      uint64
	anchor, head int
}

func (l *liveReader) insertMenuTargetAt(point ui.Point) (liveInsertMenuTarget, bool) {
	version := l.st.Buffer.Version()
	if !l.ready || version != l.version {
		return liveInsertMenuTarget{}, false
	}
	// 空白行没有字形，OffsetAt 会落空；按行命中，避免右键空白处失效
	snap := l.st.Buffer.Snapshot()
	line := min(max(0, l.lineAtY(point.Y)), snap.LineCount()-1)
	lineStart, lineEnd := snap.LineStart(line), snap.LineEnd(line)
	if l.inCode(lineStart) || l.inCode(lineEnd) || l.cellAt(lineStart).end != 0 {
		return liveInsertMenuTarget{}, false
	}
	if _, image := l.imageBlockAt(snap, lineStart); image {
		return liveInsertMenuTarget{}, false
	}
	sel := l.st.Selection()
	target := liveInsertMenuTarget{version: version, anchor: sel.Anchor, head: sel.Head}
	if strings.TrimSpace(snap.Line(line)) == "" {
		return target, true
	}
	// 正文行只在行尾右侧留给全局菜单，避免覆盖文本自身的右键操作
	end := snap.LineEnd(line)
	if caret, placed := l.st.Rect(end); placed && point.X >= caret.X {
		return target, true
	}
	return liveInsertMenuTarget{}, false
}

func (l *liveReader) buildInsertMenu(m *ui.Menu, target liveInsertMenuTarget, edited func()) {
	stylePopoverMenu(m)
	m.Style(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.12}}}),
		s.Enter(s.Translate(0, -3), s.Opacity(0)),
	)
	atTarget := func(run func()) func() {
		return func() {
			snap := l.st.Buffer.Snapshot()
			if l.st.ReadOnly || snap.Version() != target.version {
				return
			}
			anchor := min(max(0, target.anchor), snap.Len())
			head := min(max(0, target.head), snap.Len())
			l.st.Select(anchor, head)
			run()
			edited()
		}
	}
	apply := func(text string, caret int, block bool) func() {
		return atTarget(func() { l.insertLiveBlock(text, caret, block) })
	}
	st := l.shortcutSettings()
	addItem := func(action settings.ActionID, label string, onClick func()) {
		item := m.Item(l10n.T(label)).OnClick(onClick)
		if mods, key, ok := parseShortcut(st.Shortcut(action)); ok {
			item.Shortcut(mods, key)
		}
	}
	addItem(settings.ActionUnorderedList, "无序列表", apply("- ", len("- "), false))
	addItem(settings.ActionOrderedList, "有序列表", apply("1. ", len("1. "), false))
	addItem(settings.ActionTaskList, "任务列表", apply("- [ ] ", len("- [ ] "), false))
	m.Separator()
	addItem(settings.ActionTable, "表格", apply("|  |  |\n| --- | --- |\n"+emptyLiveTableRow(2), len("| "), true))
	addItem(settings.ActionCodeBlock, "代码块", apply("```\n\n```", len("```\n"), true))
	addItem(settings.ActionMathBlock, "公式块", atTarget(func() { l.insertMathBlock() }))
	addItem(settings.ActionImage, "图片", atTarget(func() { l.insertImageSource() }))
	addItem(settings.ActionBlockquote, "引用块", apply("> ", len("> "), false))
	addItem(settings.ActionHorizontalRule, "水平分割线", apply("---", len("---"), true))
}

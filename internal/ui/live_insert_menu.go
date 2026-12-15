package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/l10n"
)

type liveInsertMenuTarget struct {
	version uint64
	offset  int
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
	if strings.TrimSpace(snap.Line(line)) == "" {
		return liveInsertMenuTarget{version: version, offset: lineStart}, true
	}
	// 正文行只在行尾右侧留给全局菜单，避免覆盖文本自身的右键操作
	end := snap.LineEnd(line)
	if caret, placed := l.st.Rect(end); placed && point.X >= caret.X {
		return liveInsertMenuTarget{version: version, offset: end}, true
	}
	return liveInsertMenuTarget{}, false
}

func (l *liveReader) buildInsertMenu(m *ui.Menu, target liveInsertMenuTarget, edited func()) {
	stylePopoverMenu(m)
	m.Style(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.12}}}),
		s.Enter(s.Translate(0, -3), s.Opacity(0)),
	)
	apply := func(text string, caret int, block bool) func() {
		return func() {
			snap := l.st.Buffer.Snapshot()
			if l.st.ReadOnly || snap.Version() != target.version {
				return
			}
			at := min(max(0, target.offset), snap.Len())
			l.st.Select(at, at)
			l.insertLiveBlock(text, caret, block)
			edited()
		}
	}
	m.Item(l10n.T("无序列表")).OnClick(apply("- ", len("- "), false))
	m.Item(l10n.T("有序列表")).OnClick(apply("1. ", len("1. "), false))
	m.Item(l10n.T("任务列表")).OnClick(apply("- [ ] ", len("- [ ] "), false))
	m.Separator()
	m.Item(l10n.T("表格")).OnClick(apply("|  |  |\n| --- | --- |\n"+emptyLiveTableRow(2), len("| "), true))
	m.Item(l10n.T("代码块")).OnClick(apply("```\n\n```", len("```\n"), true))
	m.Item(l10n.T("引用块")).OnClick(apply("> ", len("> "), false))
	m.Item(l10n.T("水平分割线")).OnClick(apply("---", len("---"), true))
}

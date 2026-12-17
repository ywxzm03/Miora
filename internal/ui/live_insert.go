package ui

import (
	"strings"
)

// insertLiveBlock places a Markdown block at the caret, leaving blank
// lines around blocks that need them and keeping the caret in the block.
func (l *liveReader) insertLiveBlock(text string, caretInText int, block bool) {
	if l.st.ReadOnly {
		return
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start != end {
		l.st.Select(start, end)
		l.st.Insert(text)
		caret := start + caretInText
		l.st.Select(caret, caret)
		return
	}
	head := sel.Head
	line := snap.LineOf(head)
	lineStart, lineEnd := snap.LineStart(line), snap.LineEnd(line)
	if strings.TrimSpace(snap.Line(line)) == "" {
		// 段落间的空行保留为插入位置，内容接在它后面
		if line > 0 && strings.TrimSpace(snap.Line(line-1)) != "" {
			prefix, suffix := "\n", ""
			if block {
				prefix = "\n\n"
				if line+1 < snap.LineCount() && strings.TrimSpace(snap.Line(line+1)) != "" {
					suffix = "\n"
				}
			}
			l.st.Select(lineStart, lineStart)
			l.st.Insert(prefix + text + suffix)
			caret := lineStart + len(prefix) + caretInText
			l.st.Select(caret, caret)
			return
		}
		suffix := ""
		if block && line+1 < snap.LineCount() && strings.TrimSpace(snap.Line(line+1)) != "" {
			suffix = "\n"
		}
		l.st.Select(lineStart, lineEnd)
		l.st.Insert(text + suffix)
		caret := lineStart + caretInText
		l.st.Select(caret, caret)
		return
	}
	prefix, suffix := "", ""
	if head > lineStart {
		prefix = "\n"
		if block {
			prefix += "\n"
		}
	} else if block && line > 0 && strings.TrimSpace(snap.Line(line-1)) != "" {
		prefix = "\n"
	}
	if head < lineEnd {
		suffix = "\n"
		if block {
			suffix += "\n"
		}
	} else if block && line+1 < snap.LineCount() && strings.TrimSpace(snap.Line(line+1)) != "" {
		suffix = "\n"
	}
	l.st.Insert(prefix + text + suffix)
	caret := head + len(prefix) + caretInText
	l.st.Select(caret, caret)
}

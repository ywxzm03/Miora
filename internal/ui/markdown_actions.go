package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/settings"
)

// executeMarkdownAction runs a configurable Markdown syntax shortcut on the live editor.
func (l *liveReader) executeMarkdownAction(id settings.ActionID) bool {
	if l.st == nil || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if l.inCode(sel.Anchor) || l.inCode(sel.Head) {
		return false
	}
	if kind := inlineFormatKind(id); kind != liveFormatNone {
		return l.toggleFormat(kind)
	}

	switch id {
	case settings.ActionHeading1:
		return l.toggleHeadingLevel(1)
	case settings.ActionHeading2:
		return l.toggleHeadingLevel(2)
	case settings.ActionHeading3:
		return l.toggleHeadingLevel(3)
	case settings.ActionHeading4:
		return l.toggleHeadingLevel(4)
	case settings.ActionHeading5:
		return l.toggleHeadingLevel(5)
	case settings.ActionHeading6:
		return l.toggleHeadingLevel(6)
	case settings.ActionParagraph:
		return l.toggleHeadingLevel(0)

	case settings.ActionLink:
		return l.insertInlineLink()
	case settings.ActionImage:
		return l.insertImageSource()
	case settings.ActionInlineMath:
		return l.toggleInlineMath()
	case settings.ActionFootnote:
		return l.insertFootnoteRef()

	case settings.ActionUnorderedList:
		return l.toggleLineListPrefix("unordered")
	case settings.ActionOrderedList:
		return l.toggleLineListPrefix("ordered")
	case settings.ActionTaskList:
		return l.toggleLineListPrefix("task")
	case settings.ActionBlockquote:
		return l.toggleBlockquoteLines()
	case settings.ActionCodeBlock:
		l.insertLiveBlock("```\n\n```", len("```\n"), true)
		return true
	case settings.ActionMathBlock:
		l.insertMathBlock()
		return true
	case settings.ActionTable:
		l.insertLiveBlock("|  |  |\n| --- | --- |\n"+emptyLiveTableRow(2), len("| "), true)
		return true
	case settings.ActionHorizontalRule:
		l.insertLiveBlock("---", len("---"), true)
		return true
	case settings.ActionAlert:
		l.insertLiveBlock("> [!NOTE]\n> ", len("> [!NOTE]\n> "), true)
		return true
	case settings.ActionMermaid:
		l.insertLiveBlock("```mermaid\ngraph TD\n    A --> B\n```", len("```mermaid\n"), true)
		return true
	case settings.ActionDetails:
		l.insertLiveBlock("<details>\n<summary>标题</summary>\n\n\n</details>", len("<details>\n<summary>"), true)
		return true
	default:
		return false
	}
}

func inlineFormatKind(id settings.ActionID) liveFormatKind {
	switch id {
	case settings.ActionBold:
		return liveFormatBold
	case settings.ActionItalic:
		return liveFormatItalic
	case settings.ActionStrikethrough:
		return liveFormatStrike
	case settings.ActionInlineCode:
		return liveFormatCode
	default:
		return liveFormatNone
	}
}

func (l *liveReader) toggleHeadingLevel(level int) bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	firstLine := snap.LineOf(start)
	lastLine := snap.LineOf(end)
	if end > start && end == snap.LineStart(lastLine) && lastLine > firstLine {
		lastLine--
	}

	targetPrefix := ""
	if level > 0 {
		targetPrefix = strings.Repeat("#", level) + " "
	}

	// If every targeted line already has this exact heading level, toggle back to paragraph.
	allMatch := level > 0
	for line := firstLine; line <= lastLine && allMatch; line++ {
		if existingHeadingLevel(snap.Line(line)) != level {
			allMatch = false
		}
	}
	if allMatch {
		targetPrefix = ""
	}

	from := snap.LineStart(firstLine)
	to := snap.LineEnd(lastLine)
	var b strings.Builder
	deltaStart, deltaEnd := 0, 0
	for line := firstLine; line <= lastLine; line++ {
		if line > firstLine {
			b.WriteByte('\n')
		}
		text := snap.Line(line)
		oldPrefixLen := liveHeadingPrefix(text)
		b.WriteString(targetPrefix)
		b.WriteString(text[oldPrefixLen:])
		diff := len(targetPrefix) - oldPrefixLen
		if line == firstLine {
			deltaStart = diff
		}
		deltaEnd += diff
	}

	newStart := max(from, start+deltaStart)
	newEnd := max(newStart, end+deltaEnd)
	if start == end {
		l.st.ReplaceRange(from, to, b.String(), newEnd)
	} else {
		l.st.ApplyEdits([]editor.Edit{{Start: from, End: to, Text: b.String()}}, newStart, newEnd)
	}
	return true
}

func existingHeadingLevel(line string) int {
	prefix := liveHeadingPrefix(line)
	if prefix == 0 {
		return 0
	}
	count := 0
	for _, ch := range line[:prefix] {
		if ch == '#' {
			count++
		}
	}
	return count
}

func (l *liveReader) insertInlineLink() bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start != end {
		selected := snap.Slice(start, end)
		text := "[" + selected + "](url)"
		l.st.Select(start, end)
		l.st.Insert(text)
		urlStart := start + 1 + len(selected) + 2
		l.st.Select(urlStart, urlStart+len("url"))
		return true
	}
	l.st.Insert("[](url)")
	caret := start + 1
	l.st.Select(caret, caret)
	return true
}

// insertImageSource inserts Markdown image syntax and keeps the source editable until the caret leaves the line.
func (l *liveReader) insertImageSource() bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start != end {
		selected := snap.Slice(start, end)
		l.st.Select(start, end)
		l.st.Insert("![" + selected + "]()")
		caret := start + len("![") + len(selected) + len("](")
		l.st.Select(caret, caret)
	} else {
		l.insertLiveBlock("![]()", len("![]("), true)
	}
	caret := l.st.Selection().Head
	l.editingImage = liveEditingImage{active: true, line: l.st.Buffer.Snapshot().LineOf(caret)}
	return true
}

func (l *liveReader) toggleInlineMath() bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start == end {
		l.st.Insert("$$")
		l.st.Select(start+1, start+1)
		return true
	}
	selected := snap.Slice(start, end)
	if len(selected) >= 2 && strings.HasPrefix(selected, "$") && strings.HasSuffix(selected, "$") {
		inner := selected[1 : len(selected)-1]
		l.st.Select(start, end)
		l.st.Insert(inner)
		l.st.Select(start, start+len(inner))
		return true
	}
	if start > 0 && end < snap.Len() && snap.Slice(start-1, start) == "$" && snap.Slice(end, end+1) == "$" {
		l.st.ApplyEdits([]editor.Edit{{Start: start - 1, End: end + 1, Text: selected}}, start-1, start-1+len(selected))
		return true
	}
	wrapped := "$" + selected + "$"
	l.st.Select(start, end)
	l.st.Insert(wrapped)
	l.st.Select(start+1, start+1+len(selected))
	return true
}

func (l *liveReader) insertFootnoteRef() bool {
	snap := l.st.Buffer.Snapshot()
	used := map[int]struct{}{}
	var carry string
	scanChunk := func(s string) {
		for i := 0; i+3 < len(s); {
			j := strings.Index(s[i:], "[^")
			if j < 0 {
				break
			}
			k := i + j + 2
			n := 0
			digits := 0
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				n = n*10 + int(s[k]-'0')
				digits++
				k++
			}
			if digits > 0 && k < len(s) && s[k] == ']' {
				used[n] = struct{}{}
				i = k + 1
				continue
			}
			i += j + 2
		}
	}
	snap.Chunks(0, snap.Len(), func(chunk string) bool {
		if carry != "" {
			head := chunk
			if len(head) > 16 {
				head = head[:16]
			}
			scanChunk(carry + head)
		}
		scanChunk(chunk)
		if len(chunk) > 16 {
			carry = chunk[len(chunk)-16:]
		} else {
			carry = chunk
		}
		return true
	})
	next := 1
	for _, exists := used[next]; exists; _, exists = used[next] {
		next++
	}
	ref := fmt.Sprintf("[^%d]", next)
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	l.st.Select(start, end)
	l.st.Insert(ref)
	caret := start + len(ref)
	l.st.Select(caret, caret)
	return true
}

func (l *liveReader) toggleLineListPrefix(kind string) bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	firstLine := snap.LineOf(start)
	lastLine := snap.LineOf(end)
	if end > start && end == snap.LineStart(lastLine) && lastLine > firstLine {
		lastLine--
	}

	allMatch := true
	for line := firstLine; line <= lastLine; line++ {
		k, _ := detectListLinePrefix(snap.Line(line))
		if k != kind {
			allMatch = false
			break
		}
	}

	from := snap.LineStart(firstLine)
	to := snap.LineEnd(lastLine)
	var b strings.Builder
	deltaStart, deltaEnd := 0, 0
	for line := firstLine; line <= lastLine; line++ {
		if line > firstLine {
			b.WriteByte('\n')
		}
		text := snap.Line(line)
		indent := leadingIndentLen(text)
		_, oldLen := detectListLinePrefix(text)
		newPrefix := ""
		if !allMatch {
			switch kind {
			case "unordered":
				newPrefix = "- "
			case "ordered":
				newPrefix = fmt.Sprintf("%d. ", line-firstLine+1)
			case "task":
				newPrefix = "- [ ] "
			}
		}
		b.WriteString(text[:indent])
		b.WriteString(newPrefix)
		b.WriteString(text[indent+oldLen:])
		diff := len(newPrefix) - oldLen
		if line == firstLine {
			deltaStart = diff
		}
		deltaEnd += diff
	}

	newStart := max(from, start+deltaStart)
	newEnd := max(newStart, end+deltaEnd)
	before := l.captureOrderedListStarts(snap, firstLine, lastLine, false)
	l.st.Buffer.Transact(func() {
		if start == end {
			l.st.ReplaceRange(from, to, b.String(), newEnd)
		} else {
			l.st.ApplyEdits([]editor.Edit{{Start: from, End: to, Text: b.String()}}, newStart, newEnd)
		}
		l.renumberOrderedListsAt(firstLine, lastLine, before)
	})
	return true
}

func (l *liveReader) toggleBlockquoteLines() bool {
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	firstLine := snap.LineOf(start)
	lastLine := snap.LineOf(end)
	if end > start && end == snap.LineStart(lastLine) && lastLine > firstLine {
		lastLine--
	}

	allQuoted := true
	for line := firstLine; line <= lastLine; line++ {
		if quotePrefixLen(snap.Line(line)) == 0 {
			allQuoted = false
			break
		}
	}

	from := snap.LineStart(firstLine)
	to := snap.LineEnd(lastLine)
	var b strings.Builder
	deltaStart, deltaEnd := 0, 0
	for line := firstLine; line <= lastLine; line++ {
		if line > firstLine {
			b.WriteByte('\n')
		}
		text := snap.Line(line)
		var diff int
		if allQuoted {
			cut := quotePrefixLen(text)
			b.WriteString(text[cut:])
			diff = -cut
		} else {
			b.WriteString("> ")
			b.WriteString(text)
			diff = 2
		}
		if line == firstLine {
			deltaStart = diff
		}
		deltaEnd += diff
	}

	newStart := max(from, start+deltaStart)
	newEnd := max(newStart, end+deltaEnd)
	if start == end {
		l.st.ReplaceRange(from, to, b.String(), newEnd)
	} else {
		l.st.ApplyEdits([]editor.Edit{{Start: from, End: to, Text: b.String()}}, newStart, newEnd)
	}
	return true
}

func leadingIndentLen(line string) int {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

func detectListLinePrefix(line string) (kind string, length int) {
	rest := line[leadingIndentLen(line):]
	if strings.HasPrefix(rest, "- [ ] ") || strings.HasPrefix(rest, "- [x] ") || strings.HasPrefix(rest, "- [X] ") {
		return "task", 6
	}
	if len(rest) >= 2 && (rest[0] == '-' || rest[0] == '*' || rest[0] == '+') && rest[1] == ' ' {
		return "unordered", 2
	}
	i := 0
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(rest) && (rest[i] == '.' || rest[i] == ')') && rest[i+1] == ' ' {
		return "ordered", i + 2
	}
	return "", 0
}

func quotePrefixLen(line string) int {
	i := leadingIndentLen(line)
	if i >= len(line) || line[i] != '>' {
		return 0
	}
	i++
	if i < len(line) && line[i] == ' ' {
		i++
	}
	return i
}

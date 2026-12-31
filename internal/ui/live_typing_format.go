package ui

import (
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/mdxeditor"
)

func (kind liveFormatKind) marker() string {
	switch kind {
	case liveFormatBold:
		return "**"
	case liveFormatItalic:
		return "*"
	case liveFormatStrike:
		return "~~"
	case liveFormatCode:
		return "`"
	default:
		return ""
	}
}

// formatTypedText keeps the caret after the closing marker. Later input can
// extend that span, and switching formats needs no source edit or caret move.
func (l *liveReader) formatTypedText(edit editor.Edit) (editor.Edit, int) {
	kind := l.typingFormat
	if kind == liveFormatNone && l.typingFormatExit != edit.Start+1 || strings.TrimSpace(edit.Text) == "" {
		return edit, len(edit.Text)
	}
	snap := l.st.Buffer.Snapshot()
	l.ensureProjection(snap, snap.LineOf(edit.Start))
	if l.inCode(edit.Start) || l.opaqueBlockAt(snap, edit.Start) {
		return edit, len(edit.Text)
	}

	surrounding := l.typingFormatsAt(edit.Start, edit.End)
	if len(surrounding) == 1 && surrounding[0].kind == kind && !strings.Contains(edit.Text, "\n") {
		if kind == liveFormatCode && strings.Contains(edit.Text, "`") {
			return l.insertBackticksInCode(edit, surrounding[0])
		}
		edit.Text = escapeTypedFormat(kind, edit.Text)
		return edit, len(edit.Text)
	}
	if len(surrounding) != 0 {
		return l.splitTypingFormats(edit, kind, surrounding)
	}
	if kind == liveFormatNone {
		return edit, len(edit.Text)
	}
	lines := strings.Split(edit.Text, "\n")
	edit.Start, lines[0] = l.extendTypedFormat(kind, edit.Start, lines[0])
	for i := 1; i < len(lines); i++ {
		lines[i] = wrapTypedFormat(kind, lines[i])
	}
	edit.Text = strings.Join(lines, "\n")
	return edit, len(edit.Text)
}

type liveTypingSpan struct {
	kind          liveFormatKind
	full, content liveRange
}

func (l *liveReader) typingFormatsAt(start, end int) []liveTypingSpan {
	snap := l.st.Buffer.Snapshot()
	var spans []liveTypingSpan
	for _, kind := range [...]liveFormatKind{liveFormatBold, liveFormatItalic, liveFormatStrike, liveFormatCode} {
		for _, span := range l.formatSpans(kind) {
			full := span.full
			if start <= full.start || full.end <= end {
				continue
			}
			raw := snap.Slice(full.start, full.end)
			open, close := liveFormatSpanEdges(raw, liveRange{0, len(raw)}, kind)
			content := liveRange{full.start + open, full.end - close}
			if kind == liveFormatCode {
				rel := typedCodeContent(raw, liveRange{open, len(raw) - close})
				content = liveRange{full.start + rel.start, full.start + rel.end}
			}
			if content.start <= start && end <= content.end {
				spans = append(spans, liveTypingSpan{kind, full, content})
			}
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].full.start > spans[j].full.start })
	return spans
}

// splitTypingFormats preserves both sides of the caret when the requested
// format differs from the surrounding text.
func (l *liveReader) splitTypingFormats(edit editor.Edit, kind liveFormatKind, spans []liveTypingSpan) (editor.Edit, int) {
	snap := l.st.Buffer.Snapshot()
	var left, right string
	for _, span := range spans {
		left = snap.Slice(span.content.start, edit.Start) + left
		right += snap.Slice(edit.End, span.content.end)
		left = wrapExistingFormat(snap, span, left)
		right = wrapExistingFormat(snap, span, right)
		edit.Start, edit.End = span.full.start, span.full.end
	}
	if kind != liveFormatNone {
		lines := strings.Split(edit.Text, "\n")
		for i, line := range lines {
			lines[i] = wrapTypedFormat(kind, line)
		}
		edit.Text = strings.Join(lines, "\n")
	}
	caret := len(left) + len(edit.Text)
	edit.Text = left + edit.Text + right
	return edit, caret
}

func wrapExistingFormat(snap editor.Snapshot, span liveTypingSpan, text string) string {
	if span.kind == liveFormatCode && strings.TrimSpace(text) != "" {
		return wrapTypedCode(text)
	}
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	body, tail := trimTypedFormatEnd(trimmed)
	if body == "" {
		return text
	}
	open, close := snap.Slice(span.full.start, span.content.start), snap.Slice(span.content.end, span.full.end)
	return text[:len(text)-len(trimmed)] + open + body + close + tail
}

// extendTypedFormat moves whitespace between words inside the existing span.
func (l *liveReader) extendTypedFormat(kind liveFormatKind, at int, text string) (int, string) {
	if strings.TrimSpace(text) == "" {
		return at, text
	}
	snap := l.st.Buffer.Snapshot()
	end := at
	for end > 0 {
		ch := snap.Slice(end-1, end)
		if ch != " " && ch != "\t" {
			break
		}
		end--
	}
	for _, span := range l.formatSpans(kind) {
		if span.full.end != end {
			continue
		}
		raw := snap.Slice(span.full.start, span.full.end)
		open, close := liveFormatSpanEdges(raw, liveRange{0, len(raw)}, kind)
		innerStart, innerEnd := span.full.start+open, end-close
		if innerStart >= innerEnd {
			continue
		}
		marker := snap.Slice(innerEnd, end)
		middle, tail := trimTypedFormatEnd(snap.Slice(end, at) + text)
		if kind == liveFormatCode {
			rel := typedCodeContent(raw, liveRange{open, len(raw) - close})
			content := liveRange{span.full.start + rel.start, span.full.start + rel.end}
			if content.start != innerStart || len(marker) > 1 || strings.Contains(middle, "`") {
				return span.full.start, wrapTypedCode(snap.Slice(content.start, content.end)+middle) + tail
			}
		}
		return innerEnd, escapeTypedFormat(kind, middle) + marker + tail
	}
	return at, wrapTypedFormat(kind, text)
}

func wrapTypedFormat(kind liveFormatKind, text string) string {
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	leading := text[:len(text)-len(trimmed)]
	body, tail := trimTypedFormatEnd(trimmed)
	if body == "" {
		return text
	}
	if kind == liveFormatCode {
		return leading + wrapTypedCode(body) + tail
	}
	marker := kind.marker()
	return leading + marker + escapeTypedFormat(kind, body) + marker + tail
}

func trimTypedFormatEnd(text string) (body, tail string) {
	body = strings.TrimRightFunc(text, unicode.IsSpace)
	return body, text[len(body):]
}

func escapeTypedFormat(kind liveFormatKind, text string) string {
	if kind == liveFormatCode {
		return text
	}
	return inlineTypingEscapes.Replace(text)
}

var inlineTypingEscapes = strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "~", "\\~", "`", "\\`")

func typedCodeContent(src string, content liveRange) liveRange {
	if content.end-content.start >= 2 && src[content.start] == ' ' && src[content.end-1] == ' ' &&
		strings.Trim(src[content.start:content.end], " ") != "" {
		return liveRange{content.start + 1, content.end - 1}
	}
	return content
}

func (l *liveReader) insertBackticksInCode(edit editor.Edit, span liveTypingSpan) (editor.Edit, int) {
	snap := l.st.Buffer.Snapshot()
	left, right := snap.Slice(span.content.start, edit.Start), snap.Slice(edit.End, span.content.end)
	text := left + edit.Text + right
	open, close := typedCodeMarkers(text)
	caret := len(open) + len(left) + len(edit.Text)
	return editor.Edit{Start: span.full.start, End: span.full.end, Text: open + text + close}, caret
}

func wrapTypedCode(text string) string {
	open, close := typedCodeMarkers(text)
	return open + text + close
}

func typedCodeMarkers(text string) (open, close string) {
	fence, run := 1, 0
	for i := range len(text) {
		if text[i] == '`' {
			run++
			fence = max(fence, run+1)
		} else {
			run = 0
		}
	}
	marker := strings.Repeat("`", fence)
	if strings.ContainsRune("` ", rune(text[0])) || strings.ContainsRune("` ", rune(text[len(text)-1])) {
		return marker + " ", " " + marker
	}
	return marker, marker
}

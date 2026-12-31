package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/settings"
)

type liveFormatKind uint8

const (
	liveFormatNone liveFormatKind = iota
	liveFormatBold
	liveFormatItalic
	liveFormatCode
	liveFormatStrike
)

const (
	selectionToolbarHeight     float32 = 34
	selectionToolbarButtonSize float32 = 24
	selectionToolbarIconSize   float32 = 16
	selectionToolbarPadding    float32 = 4
	selectionToolbarGap        float32 = 2
	selectionToolbarWidth      float32 = 4*selectionToolbarButtonSize + 3*selectionToolbarGap + 2*selectionToolbarPadding
)

var (
	selectionToolbarBackground        = ld("#F3F2EF", "#262626")
	selectionToolbarBorder            = ld("#E7E6E3", "#383838")
	selectionToolbarHoverBackground   = ld("#E6E5E2", "#333333")
	selectionToolbarPressedBackground = ld("#DFDEDB", "#404040")
	selectionToolbarIcon              = ld("#6E6D68", "#A1A1A1")
	selectionToolbarActiveBackground  = ld("#45433D", "#E5E5E5")
	selectionToolbarActiveHover       = ld("#535248", "#D4D4D4")
	selectionToolbarActivePressed     = ld("#4F4E48", "#BDBDBD")
	selectionToolbarActiveIcon        = ld("#F3F2EF", "#171717")
	selectionToolbarEnterMotion       = s.Of(
		ui.Animate(&ui.Transition{
			Pose:      true,
			Opacity:   true,
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.14}},
		}),
		s.Enter(s.Translate(0, 4), s.Opacity(0)),
	)
)

func (l *liveReader) shortcutSettings() settings.Settings {
	if l.getSettings != nil {
		return l.getSettings()
	}
	return settings.Default()
}

// formatShortcut dispatches configurable Markdown syntax shortcuts.
func (l *liveReader) formatShortcut(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	st := l.shortcutSettings()
	if id, ok := matchShortcutAction(st, ev.Mods, ev.Key); ok && !isViewAction(id) {
		return l.executeMarkdownAction(id)
	}
	// Also accept Ctrl for the default inline-format shortcuts on macOS.
	if ev.Mods == ui.Ctrl {
		if id, ok := matchShortcutAction(st, ui.Cmd, ev.Key); ok &&
			inlineFormatKind(id) != liveFormatNone && !st.IsShortcutModified(id) {
			return l.executeMarkdownAction(id)
		}
	}
	return false
}

// inlineCodeArrow keeps both sides of each hidden inline-code backtick
// reachable with Left/Right instead of skipping straight past them.
func (l *liveReader) inlineCodeArrow(ev editor.InputEvent) bool {
	if !l.ready || ev.Kind != editor.InputKeyDown || ev.Mods != 0 || len(l.st.Selections()) != 1 {
		return false
	}
	if ev.Key != ui.KeyLeft && ev.Key != ui.KeyRight {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || len(l.projection.codeSpans) == 0 {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	if l.version != snap.Version() {
		l.syncProjection()
	}
	head := sel.Head
	right := ev.Key == ui.KeyRight

	for _, span := range l.projection.codeSpans {
		if right {
			if head == span.full.start {
				l.st.Select(span.inner.start, span.inner.start)
				return true
			}
			if head == span.inner.end {
				l.st.Select(span.full.end, span.full.end)
				return true
			}
		} else {
			if head == span.full.end {
				l.st.Select(span.inner.end, span.inner.end)
				return true
			}
			if head == span.inner.start {
				l.st.Select(span.full.start, span.full.start)
				return true
			}
		}
	}

	var next int
	if right {
		next = l.st.GraphemeRight(head)
	} else {
		next = l.st.GraphemeLeft(head)
	}
	if next == head {
		return false
	}
	next = l.passNonCodeInline(next, right)
	for _, span := range l.projection.codeSpans {
		if right {
			if next == span.full.start || next == span.inner.end {
				l.st.Select(next, next)
				return true
			}
		} else {
			if next == span.full.end || next == span.inner.start {
				l.st.Select(next, next)
				return true
			}
		}
	}
	return false
}

func (l *liveReader) passNonCodeInline(at int, right bool) int {
	for {
		moved := false
		for _, mark := range l.projection.markers {
			if !mark.has(markerInline) || mark.has(markerCode|markerImage|markerHasText|markerHasFormula) {
				continue
			}
			if right && mark.Start == at && mark.End > at {
				at = mark.End
				moved = true
				break
			}
			if !right && mark.End == at && mark.Start < at {
				at = mark.Start
				moved = true
				break
			}
		}
		if !moved {
			return at
		}
	}
}

// collapseOutOfInlineFormat puts an arrow key that collapses a selected
// formatted span's content outside its hidden delimiters.
func (l *liveReader) collapseOutOfInlineFormat(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown || ev.Mods != 0 || len(l.st.Selections()) != 1 {
		return false
	}
	if ev.Key != ui.KeyLeft && ev.Key != ui.KeyRight {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor == sel.Head {
		return false
	}
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	for _, span := range l.projection.inlineSpans {
		if span.start != start || span.end != end {
			continue
		}
		at, ok := l.inlineFormatEdge(span, ev.Key == ui.KeyRight)
		if !ok {
			continue
		}
		l.st.Select(at, at)
		return true
	}
	return false
}

func (l *liveReader) inlineFormatEdge(span liveRange, after bool) (int, bool) {
	at := span.start
	if after {
		at = span.end
	}
	moved := false
	for {
		next := at
		for _, mark := range l.projection.markers {
			if !mark.has(markerInline) || mark.Start >= mark.End {
				continue
			}
			if after && mark.has(markerClickAfter) && mark.Start == at {
				next = mark.End
				break
			}
			if !after && !mark.has(markerClickAfter) && mark.End == at {
				next = mark.Start
				break
			}
		}
		if next == at {
			break
		}
		at = next
		moved = true
	}
	return at, moved
}

func (l *liveReader) toggleFormat(kind liveFormatKind) bool {
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start == end {
		l.typingFormatExit = 0
		if l.typingFormat == kind {
			l.typingFormat = liveFormatNone
			l.typingFormatExit = start + 1
		} else {
			l.typingFormat = kind
		}
		return true
	}
	if span, ok := l.formatSpanContaining(kind, start, end); ok {
		return l.removeFormatSpan(span, kind, start, end)
	}
	start, end = l.wrapFormatRange(start, end)
	if start >= end {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	var inner strings.Builder
	pos := start
	for _, r := range l.containedFormatDelimiters(kind, start, end) {
		if r.start < pos {
			continue
		}
		inner.WriteString(snap.Slice(pos, r.start))
		pos = r.end
	}
	inner.WriteString(snap.Slice(pos, end))
	content := inner.String()
	marker := kind.marker()
	l.st.ApplyEdits([]editor.Edit{{Start: start, End: end, Text: marker + content + marker}}, start+len(marker), start+len(marker)+len(content))
	return true
}

// wrapFormatRange keeps a new format outside any partially selected
// inline span so its markers do not cross existing delimiters.
func (l *liveReader) wrapFormatRange(start, end int) (int, int) {
	s, e := l.projection.visibleSourceRange(start, end)
	for changed := true; changed; {
		changed = false
		for _, syntax := range l.projection.inlineSyntax {
			full := syntax.full
			if full.end <= s || e <= full.start {
				continue
			}
			if full.start < s && e < full.end {
				continue
			}
			if s <= full.start && full.end <= e {
				continue
			}
			s = min(s, full.start)
			e = max(e, full.end)
			changed = true
		}
	}
	return s, e
}

// containedFormatDelimiters returns the delimiters of target-format spans
// wholly inside a wrap range so they can be merged into one span.
func (l *liveReader) containedFormatDelimiters(kind liveFormatKind, start, end int) []liveRange {
	snap := l.st.Buffer.Snapshot()
	var out []liveRange
	for _, span := range l.formatSpans(kind) {
		full := span.full
		if full.start < start || full.end > end {
			continue
		}
		raw := snap.Slice(full.start, full.end)
		open, close := liveFormatSpanEdges(raw, liveRange{0, len(raw)}, kind)
		if open == 0 || close == 0 || full.start+open >= full.end-close {
			continue
		}
		out = append(out, liveRange{full.start, full.start + open}, liveRange{full.end - close, full.end})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

func (l *liveReader) formatSpanContaining(kind liveFormatKind, start, end int) (liveRange, bool) {
	vs, ve := l.projection.visibleOffset(start), l.projection.visibleOffset(end)
	if vs >= ve {
		return liveRange{}, false
	}
	for _, span := range l.formatSpans(kind) {
		if span.visible.start <= vs && ve <= span.visible.end {
			return span.full, true
		}
	}
	return liveRange{}, false
}

func (l *liveReader) formatSpans(kind liveFormatKind) []liveFormatRange {
	switch kind {
	case liveFormatBold:
		return l.projection.formats.bold
	case liveFormatItalic:
		return l.projection.formats.italic
	case liveFormatCode:
		return l.projection.formats.code
	case liveFormatStrike:
		return l.projection.formats.strike
	}
	return nil
}

func liveFormatSpanEdges(src string, span liveRange, kind liveFormatKind) (int, int) {
	open, close := 0, 0
	openChar := byte(0)
	if span.start < span.end {
		openChar = src[span.start]
	}
	limit := 1
	switch kind {
	case liveFormatBold, liveFormatStrike, liveFormatCode:
		limit = 2
	case liveFormatItalic:
		limit = 1
	}
	if kind == liveFormatCode {
		limit = span.end - span.start
	}
	for span.start+open < span.end && src[span.start+open] == openChar && open < limit {
		open++
	}
	if kind == liveFormatCode {
		limit = open
	}
	for span.end-close-1 >= span.start && src[span.end-close-1] == openChar && close < limit {
		close++
	}
	return open, close
}

func (l *liveReader) removeFormatSpan(span liveRange, kind liveFormatKind, start, end int) bool {
	snap := l.st.Buffer.Snapshot()
	raw := snap.Slice(span.start, span.end)
	open, close := liveFormatSpanEdges(raw, liveRange{0, len(raw)}, kind)
	innerStart, innerEnd := span.start+open, span.end-close
	if open == 0 || close == 0 || innerStart >= innerEnd {
		return false
	}
	inner := raw[open : len(raw)-close]
	newStart := liveFormatRemoveOffset(start, span, open, close)
	newEnd := liveFormatRemoveOffset(end, span, open, close)
	l.st.ApplyEdits([]editor.Edit{{Start: span.start, End: span.end, Text: inner}}, newStart, newEnd)
	return true
}

// liveFormatRemoveOffset maps an offset before removing a format's
// delimiters to the same visible position afterwards.
func liveFormatRemoveOffset(at int, span liveRange, open, close int) int {
	innerStart, innerEnd := span.start+open, span.end-close
	switch {
	case at <= span.start:
		return at
	case at < innerStart:
		return span.start
	case at <= innerEnd:
		return span.start + (at - innerStart)
	case at < span.end:
		return span.start + (innerEnd - innerStart)
	default:
		return at - open - close
	}
}

// formatActive reports whether the selection is wholly inside one span
// of the given format.
func (l *liveReader) formatActive(kind liveFormatKind, start, end int) bool {
	if start >= end {
		return false
	}
	_, ok := l.formatSpanContaining(kind, start, end)
	return ok
}

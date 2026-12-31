package editor

import (
	"slices"
	"sort"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Replacement shows bytes Start to End of the text as something else in
// the editor's lines, as Zed's folds show their placeholders: Text, the
// element Content builds, or nothing. The text stays the buffer's: it
// copies, finds, undoes and reads to assistive technology as it is.
// Carets step over the range as over one character, and deleting next to
// it deletes all of it.
type Replacement struct {
	Start, End int
	// Text shows in place of the range, in the editor's font, in Color or
	// else the color of the text it replaces. With neither Text nor
	// Content, the range shows nothing.
	Text  string
	Color style.Color
	// Space displays a non-breaking space for an otherwise hidden range.
	// Navigation and deletion still skip the range as a hidden delimiter.
	Space bool
	// Content builds what shows in place of the range, in place of Text:
	// e is the element the editor places there, Width DIPs wide (a square
	// as high as a row when 0) and as high as a row, to style and fill as
	// the editor's parts are (RenderFindBar), and r the replacement as the
	// edits since it was set moved it. A press on it goes to the text, as
	// on the range's nearer end, unless Interactive.
	Content func(e ui.Element, r Replacement)
	// KeepContentOnMove reuses Content's element when an edit moves the range
	// intact. Enable it when Content does not capture absolute source offsets.
	KeepContentOnMove bool
	// ContentKey identifies the rendered output of Content. When
	// SetReplacements matches a replacement at the same range with the same
	// non-empty ContentKey, layout, Label, and Interactive flag, its mounted
	// element stays alive.
	ContentKey string
	owner      *editor
	contentID  int
	// Background draws under the line's text but above the editor's
	// background, box being where the replacement lays out.
	Background func(p *ui.Painter, box ui.Rect, r Replacement)
	// Editable lays out the original source bytes within a fixed-width box.
	Editable *ReplacementText
	// MatchLayout provides glyph geometry for search match highlights inside
	// a Content replacement without painting Editable text over it.
	MatchLayout *ReplacementText
	Width       float32
	// AccessLeft and AccessWidth place the replacement's accessibility
	// box within its laid-out box when AccessWidth is positive.
	AccessLeft  float32
	AccessWidth float32
	// Interactive keeps the presses on Content's element for what is in
	// it, as a check box's, rather than the text's, the wheel still
	// scrolling. Give a button KeepFocus to keep the typing in the editor.
	Interactive bool
	// CaretAfter keeps an insertion caret at the end of this replacement,
	// as for a list marker whose source is deleted with one Backspace.
	CaretAfter bool
	// ClickAfter puts a press on this replacement after it, as a hidden
	// closing delimiter that following text should not join.
	ClickAfter bool
	// Label names Content's element for assistive technology, as "Done"
	// for a check box drawn in place of "[x]".
	Label string
}

type replFlags uint16

const (
	replFlagSpace replFlags = 1 << iota
	replFlagCaretAfter
	replFlagClickAfter
	replFlagCross
)

// storedRepl 仅 24 字节无指针结构；纯隐藏定界符不占用 extra 槽以降低大文档常驻内存
type storedRepl struct {
	start, end int
	flags      replFlags
	extra      int32 // 0 表示纯隐藏标记；>0 对应 view.replExtras[extra-1]
}

func isPlainHidden(r Replacement) bool {
	return r.Text == "" && r.Color == (style.Color{}) &&
		r.Content == nil && r.Background == nil &&
		r.Editable == nil && r.MatchLayout == nil &&
		r.Width == 0 && r.AccessLeft == 0 && r.AccessWidth == 0 &&
		!r.KeepContentOnMove && !r.Interactive && r.Label == "" && r.ContentKey == ""
}

func packRepl(r Replacement, extras *[]Replacement) storedRepl {
	sr := storedRepl{
		start: r.Start,
		end:   r.End,
		flags: replFlagCross,
	}
	if r.Space {
		sr.flags |= replFlagSpace
	}
	if r.CaretAfter {
		sr.flags |= replFlagCaretAfter
	}
	if r.ClickAfter {
		sr.flags |= replFlagClickAfter
	}
	if !isPlainHidden(r) {
		r.contentID = 0
		*extras = append(*extras, r)
		sr.extra = int32(len(*extras))
	}
	return sr
}

func unpackRepl(sr storedRepl, extras []Replacement) Replacement {
	if sr.extra > 0 {
		r := extras[sr.extra-1]
		r.Start, r.End = sr.start, sr.end
		return r
	}
	return Replacement{
		Start:      sr.start,
		End:        sr.end,
		Space:      sr.flags&replFlagSpace != 0,
		CaretAfter: sr.flags&replFlagCaretAfter != 0,
		ClickAfter: sr.flags&replFlagClickAfter != 0,
	}
}

func (v *view) replAt(i int) Replacement {
	return unpackRepl(v.repls[i], v.replExtras)
}

func sameStoredPlain(a storedRepl, aExtras []Replacement, b storedRepl, bExtras []Replacement) bool {
	if a.start != b.start || a.end != b.end || (a.flags&^replFlagCross) != (b.flags&^replFlagCross) {
		return false
	}
	if a.extra == 0 && b.extra == 0 {
		return true
	}
	if a.extra == 0 || b.extra == 0 {
		return false
	}
	return samePlainReplacement(unpackRepl(a, aExtras), unpackRepl(b, bExtras))
}

func sameStoredLayout(a storedRepl, aExtras []Replacement, b storedRepl, bExtras []Replacement) bool {
	if a.start != b.start || a.end != b.end {
		return false
	}
	if a.extra == 0 && b.extra == 0 {
		return (a.flags & replFlagSpace) == (b.flags & replFlagSpace)
	}
	return unpackRepl(a, aExtras).sameLayout(unpackRepl(b, bExtras))
}

// Current returns the live byte range of a mounted replacement after any
// intervening edits.
func (r Replacement) Current() (start, end int, ok bool) {
	if r.owner != nil && r.contentID != 0 {
		v := &r.owner.view
		for i := range v.repls {
			sr := v.repls[i]
			if sr.extra > 0 && v.replExtras[sr.extra-1].contentID == r.contentID {
				return sr.start, sr.end, true
			}
		}
	}
	return r.Start, r.End, r.End > r.Start
}

// sameLayout reports whether a and b lay their lines out alike, as their
// elements' functions, which only build, may differ.
func (a Replacement) sameLayout(b Replacement) bool {
	return a.Start == b.Start && a.End == b.End && a.Text == b.Text && a.Color == b.Color && a.Space == b.Space &&
		a.Width == b.Width && (a.Content == nil) == (b.Content == nil) &&
		sameReplacementText(a.Editable, b.Editable) &&
		sameReplacementText(a.MatchLayout, b.MatchLayout) &&
		(a.Background == nil) == (b.Background == nil) &&
		a.AccessLeft == b.AccessLeft && a.AccessWidth == b.AccessWidth
}

// shown returns what the replacement shows in a line's displayed text:
// an object replacement character for its element, which the text system
// gives its width (faceRun.obj), else its Text.
func (r *Replacement) shown() string {
	if r.object() {
		return objectChar
	}
	if r.Space && r.Text == "" {
		return "\u00a0"
	}
	return r.Text
}

func (r *Replacement) object() bool { return r.Content != nil || r.Editable != nil }

// objectChar stands for an element in a line's displayed text.
const objectChar = "￼"

// samePlainReplacement can skip replacing data that the buffer already moved.
func samePlainReplacement(a, b Replacement) bool {
	return a.Content == nil && b.Content == nil && a.Background == nil && b.Background == nil &&
		a.Editable == b.Editable && a.MatchLayout == b.MatchLayout &&
		a.sameLayout(b) && a.KeepContentOnMove == b.KeepContentOnMove &&
		a.Interactive == b.Interactive && a.CaretAfter == b.CaretAfter &&
		a.ClickAfter == b.ClickAfter && a.Label == b.Label
}

// setReplacements shows rs in place of their ranges, kept sorted and
// apart, and lays out again the lines whose replacements changed.
func (ed *editor) setReplacements(rs []Replacement) {
	ed.setReplacementsIter(len(rs), func(yield func(Replacement)) {
		for _, r := range rs {
			yield(r)
		}
	})
}

func (ed *editor) setReplacementsIter(hint int, emit func(yield func(Replacement))) {
	v := &ed.view
	const bulkRemoval = 512
	if hint == 0 && len(v.repls) >= bulkRemoval {
		anyEmitted := false
		emit(func(Replacement) { anyEmitted = true })
		if !anyEmitted {
			v.forgetLines(0, v.text.Len())
			v.repls, v.replScratch, v.replExtras = nil, nil, nil
			v.replsChanged()
			return
		}
	}
	n := v.text.Len()
	in := slices.Grow(v.replScratch[:0], hint)
	var extras []Replacement
	sorted := true
	emit(func(r Replacement) {
		r.Start, r.End = max(0, min(r.Start, n)), max(0, min(r.End, n))
		if r.End <= r.Start {
			return
		}
		if k := len(in); k > 0 && r.Start < in[k-1].start {
			sorted = false
		}
		in = append(in, packRepl(r, &extras))
	})
	if len(in) == 0 && len(v.repls) >= bulkRemoval {
		v.forgetLines(0, v.text.Len())
		v.repls, v.replScratch, v.replExtras = nil, nil, nil
		v.replsChanged()
		return
	}
	if !sorted {
		slices.SortStableFunc(in, func(a, b storedRepl) int { return a.start - b.start })
	}
	out := in[:0]
	for _, sr := range in {
		if k := len(out); k > 0 && sr.start < out[k-1].end {
			continue
		}
		out = append(out, sr)
	}
	// 快路径：完全等价的纯隐藏替换直接跳过布局失效
	if len(out) == len(v.repls) {
		same := true
		for i := range out {
			if !sameStoredPlain(v.repls[i], v.replExtras, out[i], extras) {
				same = false
				break
			}
		}
		if same {
			v.replScratch = out[:0]
			return
		}
	}
	old, oldExtras := v.repls, v.replExtras
	// 仅在增删变化较多时建立整表行偏移索引，避免小窗口更新触发全文档扫描
	if absDiff := len(old) - len(out); absDiff >= 512 || absDiff <= -512 {
		v.indexOffsets(max(len(old), len(out)))
	}
	changed := false
	allocContentID := func(sr storedRepl) {
		if sr.extra > 0 && extras[sr.extra-1].Content != nil {
			v.nextReplacementContent++
			extras[sr.extra-1].contentID = v.nextReplacementContent
		}
	}
	curLine, curStart, curEnd := -1, 0, -1
	forgetRange := func(a, b int) {
		if curLine >= 0 && a >= curStart && b <= curEnd {
			v.forgetLineRange(curLine, curLine)
			return
		}
		from := v.offsetLine(a)
		curLine = from
		curStart = v.lineOffset(from)
		curEnd = v.text.LineEnd(from)
		to := from
		if b > curEnd {
			to = v.offsetLine(b)
		}
		v.forgetLineRange(from, to)
	}
	for i, j := 0, 0; i < len(old) || j < len(out); {
		switch {
		case j >= len(out) || i < len(old) && old[i].start < out[j].start:
			changed = true
			forgetRange(old[i].start, old[i].end)
			i++
		case i >= len(old) || out[j].start < old[i].start:
			changed = true
			allocContentID(out[j])
			forgetRange(out[j].start, out[j].end)
			j++
		default:
			sameLayout := sameStoredLayout(old[i], oldExtras, out[j], extras)
			if !sameLayout {
				changed = true
				forgetRange(old[i].start, old[i].end)
				forgetRange(out[j].start, out[j].end)
			}
			if out[j].extra > 0 && extras[out[j].extra-1].Content != nil {
				outEx := &extras[out[j].extra-1]
				var oldEx *Replacement
				if old[i].extra > 0 {
					oldEx = &oldExtras[old[i].extra-1]
				}
				if sameLayout && oldEx != nil && oldEx.contentID != 0 &&
					outEx.ContentKey != "" && outEx.ContentKey == oldEx.ContentKey &&
					oldEx.Interactive == outEx.Interactive && oldEx.Label == outEx.Label {
					outEx.contentID = oldEx.contentID
				} else {
					allocContentID(out[j])
					changed = true
				}
			}
			if old[i].end == out[j].end {
				if old[i].flags&replFlagCross == 0 {
					out[j].flags &^= replFlagCross
				}
			}
			i++
			j++
		}
	}
	if len(out) == 0 {
		v.repls, v.replScratch, v.replExtras = nil, nil, nil
	} else {
		v.repls, v.replExtras = out, extras
		v.replScratch = old[:0]
	}
	if changed {
		v.replsChanged()
	}
}

// forgetLines lays out again the lines holding bytes a to b, and measures
// their wraps anew.
func (v *view) forgetLines(a, b int) {
	from := v.offsetLine(a)
	to := from
	if b != a {
		to = v.offsetLine(b)
	}
	v.forgetLineRange(from, to)
}

// forgetLineRange 按行号直接失效布局与换行缓存，避免重复做字节到行号反查
func (v *view) forgetLineRange(from, to int) {
	for _, child := range v.styleViews {
		child.forgetLineRange(from, to)
	}
	if v.lines.m != nil {
		if to-from > len(v.lines.m) {
			for k, l := range v.lines.m {
				if k >= from && k <= to {
					delete(v.lines.m, k)
					v.releaseLine(l)
				}
			}
		} else {
			for line := from; line <= to; line++ {
				if l, ok := v.lines.m[line]; ok {
					delete(v.lines.m, line)
					v.releaseLine(l)
				}
			}
		}
	}
	v.heights.forgetWrapRows(from, to)
	v.measured.forget(from, to)
	v.wrapAt = min(v.wrapAt, from)
	v.replHiddenOK = false
}

// replsChanged notes that the replacements changed or moved.
func (v *view) replsChanged() {
	v.replVersion++
	v.replHiddenOK = false
	v.contents = 0
	v.editableRepls = false
	v.matchLayoutRepls = false
	for i := range v.repls {
		if ex := v.repls[i].extra; ex > 0 {
			r := &v.replExtras[ex-1]
			if r.Content != nil {
				v.contents++
			}
			v.editableRepls = v.editableRepls || r.Editable != nil
			v.matchLayoutRepls = v.matchLayoutRepls || r.MatchLayout != nil
		}
	}
}

// moveRepls moves the replacements through changes of the text, as
// selections move: the text inserted at their edges left out. Those whose
// text was deleted go.
func (v *view) moveRepls(cs []change) {
	if len(v.repls) == 0 || len(cs) == 0 {
		return
	}
	first := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > cs[0].oldStart })
	out := v.repls[:first]
	single := len(cs) == 1
	delta := 0
	if single {
		delta = (cs[0].newEnd - cs[0].newStart) - (cs[0].oldEnd - cs[0].oldStart)
	}
	c := 0
	for _, sr := range v.repls[first:] {
		if single && sr.start > cs[0].oldEnd {
			sr.start += delta
			sr.end += delta
			out = append(out, sr)
			continue
		}
		// Only a change reaching inside it changes the bytes it holds.
		for c < len(cs) && cs[c].oldEnd <= sr.start {
			c++
		}
		touched := c < len(cs) && cs[c].oldStart < sr.end
		if touched && sr.extra > 0 && v.replExtras[sr.extra-1].ContentKey == "" {
			v.replExtras[sr.extra-1].contentID = 0
		}
		sr.start, sr.end = mapOffset(sr.start, cs, biasRight), mapOffset(sr.end, cs, biasLeft)
		if sr.end > sr.start {
			if touched {
				sr.flags |= replFlagCross
			}
			out = append(out, sr)
		}
	}
	v.repls = out
	if len(out) == 0 {
		v.replExtras = nil
	}
	v.replsChanged()
}

func (v *view) hasReplsIn(a, b int) bool {
	if len(v.repls) == 0 || b < v.repls[0].start || a >= v.repls[len(v.repls)-1].end {
		return false
	}
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > a })
	return i < len(v.repls) && v.repls[i].start <= b
}

// forEachExtraReplIn 零分配遍历范围内带扩展属性（Content/Background/Editable 等）的替换项
func (v *view) forEachExtraReplIn(a, b int, fn func(r *Replacement) bool) {
	if len(v.replExtras) == 0 {
		return
	}
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > a })
	for j := i; j < len(v.repls) && v.repls[j].start <= b; j++ {
		if v.repls[j].extra == 0 {
			continue
		}
		r := v.replAt(j)
		if !fn(&r) {
			return
		}
	}
}

// replsIn returns the replacements meeting the line from byte a to its
// end, b: those holding some of its bytes, its newline among them, or
// starting at its end.
func (v *view) replsIn(a, b int) []Replacement {
	return v.replsInBuf(a, b, nil)
}

func (v *view) replsInBuf(a, b int, dst []Replacement) []Replacement {
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > a })
	j := i
	for j < len(v.repls) && v.repls[j].start <= b {
		j++
	}
	if i == j {
		return dst[:0]
	}
	out := slices.Grow(dst[:0], j-i)
	for k := i; k < j; k++ {
		out = append(out, v.replAt(k))
	}
	return out
}

// replacedLines returns the lines replacements hide: those one covers
// from their start through their newline, but the line it starts on when
// it shows something there.
func (v *view) replacedLines() []lineSpan {
	if v.replHiddenOK {
		return v.replHidden
	}
	v.replHiddenOK = true
	v.replHidden = v.replHidden[:0]
	// repls 按 start 升序，缓存当前行字节边界即可在 O(1) 排除绝大多数单行内替换，无需全篇 indexOffsets
	curLine, curStart, curEnd := -1, 0, -1
	for i := range v.repls {
		// Most stay within a line, known without looking in the text.
		if v.repls[i].flags&replFlagCross == 0 {
			continue
		}
		sr := &v.repls[i]
		if curLine >= 0 && sr.start >= curStart && sr.end <= curEnd {
			sr.flags &^= replFlagCross
			continue
		}
		a := v.offsetLine(sr.start)
		curLine = a
		curStart = v.lineOffset(a)
		curEnd = v.text.LineEnd(a)
		if sr.end <= curEnd {
			sr.flags &^= replFlagCross
			continue
		}
		b := v.offsetLine(sr.end)
		if b == a {
			sr.flags &^= replFlagCross
			continue
		}
		r := v.replAt(i)
		first := a
		if r.Start > curStart || r.shown() != "" {
			first++
		}
		last := b - 1
		if first > last {
			continue
		}
		if k := len(v.replHidden); k > 0 && first <= v.replHidden[k-1].to+1 {
			v.replHidden[k-1].to = max(v.replHidden[k-1].to, last)
			continue
		}
		v.replHidden = append(v.replHidden, lineSpan{first, last})
	}
	return v.replHidden
}

// replaced returns the replacement holding off inside it, past its start.
func (v *view) replaced(off int) (Replacement, bool) {
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > off })
	if i < len(v.repls) && v.repls[i].start < off {
		return v.replAt(i), true
	}
	return Replacement{}, false
}

func (v *view) afterCaretReplacement(off int) int {
	for {
		i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > off })
		if i == len(v.repls) || v.repls[i].start > off || v.repls[i].flags&replFlagCaretAfter == 0 {
			return off
		}
		off = v.repls[i].end
	}
}

// afterClickReplacement moves a caret past a replacement that asks
// presses on it to land after it.
func (v *view) afterClickReplacement(off int) int {
	for {
		i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end > off })
		if i == len(v.repls) || v.repls[i].start != off || v.repls[i].flags&replFlagClickAfter == 0 {
			return off
		}
		off = v.repls[i].end
	}
}

// overReplacements moves a caret going from off to to past a replacement
// to rather falls inside of, to its end going forward, else its start,
// so that carets step over replacements as over one character.
func (ed *editor) overReplacements(off, to int) int {
	if r, ok := ed.view.replaced(to); ok && r.Editable == nil {
		if to > off {
			return r.End
		}
		return r.Start
	}
	return to
}

// stepTo returns where a caret s moves, fn telling where it goes from a
// place: past what replacements show, as past one character, and past
// those showing nothing within a line, as hidden marks, as if they were
// not there, leaving or reaching them, so that no step leaves the caret
// where it shows; and past the lines folds and replacements hide.
func (ed *editor) stepTo(s sel, fn func(sel) int, skipSeparators bool) int {
	off := s.head
	to := fn(s)
	if to == off {
		return to
	}
	fwd := to > off
	if from, ok := ed.view.passHidden(off, fwd, false); ok {
		s.head = from
		if s.empty() || s.anchor == off {
			s.anchor = from
		}
		off, to = from, fn(s)
	}
	for range 4 {
		next := ed.overReplacements(off, ed.overFolds(off, to))
		if (next > off) == fwd && next != off {
			next, _ = ed.view.passHidden(next, fwd, true)
			if skipSeparators && ed.view.text.LineOf(next) != ed.view.text.LineOf(off) {
				next = ed.view.pastSeparators(next, fwd)
			}
		}
		if next == to {
			break
		}
		to = next
	}
	return to
}

func (v *view) pastSeparators(off int, fwd bool) int {
	line := v.text.LineOf(off)
	if !v.lineNavigation(line, true).Skip {
		return off
	}
	if fwd {
		return v.text.LineStart(v.pastSeparatorLine(line, 1))
	}
	line = v.pastSeparatorLine(line, -1)
	if line < 0 {
		return 0
	}
	return v.text.LineEnd(line)
}

func (v *view) pastSeparatorLine(line, direction int) int {
	for v.lineNavigation(line, true).Skip {
		line += direction
	}
	return line
}

// passHidden returns where a caret at off going forward, or back, is past
// the replacements next to it there that show nothing within a line, and
// whether there were any. When stopAtCaretAfter is set, backward passes
// stop at the end of a CaretAfter replacement.
func (v *view) passHidden(off int, fwd, stopAtCaretAfter bool) (int, bool) {
	moved := false
	for range len(v.repls) {
		var i int
		if fwd {
			i = sort.Search(len(v.repls), func(i int) bool { return v.repls[i].start >= off })
		} else {
			i = sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end >= off })
		}
		if i >= len(v.repls) {
			break
		}
		sr := v.repls[i]
		if fwd && sr.start != off || !fwd && (sr.end != off || stopAtCaretAfter && sr.flags&replFlagCaretAfter != 0) || !v.hidesStored(sr) {
			break
		}
		if fwd {
			off = sr.end
		} else {
			off = sr.start
		}
		moved = true
	}
	return off, moved
}

func (v *view) hidesStored(sr storedRepl) bool {
	if sr.extra > 0 {
		r := unpackRepl(sr, v.replExtras)
		return v.hides(&r)
	}
	return v.text.LineOf(sr.start) == v.text.LineOf(sr.end)
}

// hides reports whether navigation should skip r as a hidden delimiter.
func (v *view) hides(r *Replacement) bool {
	return r.Text == "" && !r.object() && v.text.LineOf(r.Start) == v.text.LineOf(r.End)
}

// deletion returns the bytes deleting from caret s to where fn takes it
// deletes: from past the replacements next to the caret that show
// nothing within a line, as hidden marks, to the text beyond them, and
// all of a replacement it ends inside, as one character.
func (ed *editor) deletion(s sel, fn func(sel) int) (int, int) {
	to := fn(s)
	if to != s.head {
		if from, ok := ed.view.passHidden(s.head, to > s.head, false); ok {
			s.anchor, s.head = from, from
			to = fn(s)
		}
	}
	to = ed.overReplacements(s.head, to)
	return min(to, s.head), max(to, s.head)
}

// objectWidth returns how wide the element of a replacement is.
func (v *view) objectWidth(r *Replacement) float32 {
	if r.Width > 0 {
		return r.Width
	}
	return v.lineHeight
}

// placed is where an element is: a replacement in content coordinates,
// or a block in view coordinates. Offsets and block indices stay separate.
type placed struct {
	start      int // the replacement's byte offset
	blockIndex int // the index in view.blocks when block is true
	block      bool
	rect       ui.Rect
}

// placeReplacements appends to dst the elements of the replacements in
// the lines from y0 to y1 of the content, with their boxes.
func (ed *editor) placeReplacements(y0, y1 float64, dst []placed) []placed {
	v := &ed.view
	h := &v.heights
	if v.contents == 0 || h.n == 0 {
		return dst
	}
	first, last := h.lineAt(y0), min(h.lineAt(y1), h.n-1)
	v.forEachExtraReplIn(v.text.LineStart(first), v.text.LineEnd(last), func(r *Replacement) bool {
		if r.Content == nil {
			return true
		}
		line := v.text.LineOf(r.Start)
		if line < first || h.isHidden(line) {
			return true
		}
		l := v.line(line)
		d := l.toDisp(r.Start-l.start, false)
		ri := l.rowOf(d, false)
		x := v.xOf(l, &l.rows[ri], d)
		y := ed.rowTop(line) + float64(ri)*float64(l.rowHeight)
		dst = append(dst, placed{start: r.Start, rect: ui.Rect{X: x, Y: float32(y), W: l.owner.objectWidth(r), H: l.rowHeight}})
		return true
	})
	return dst
}

// replacementAt returns the replacement starting at off.
func (v *view) replacementAt(off int) (Replacement, bool) {
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].start >= off })
	if i < len(v.repls) && v.repls[i].start == off {
		return v.replAt(i), true
	}
	return Replacement{}, false
}

package editor

import (
	"slices"
	"sort"
)

// The display model of a code view, as Zed's display map: every line of
// the text is a row, or several when it wraps, or none when hidden (a
// fold, or unchanged lines a diff collapses); blocks are rows between
// lines that are not text, as the deleted lines of a diff, the spacers
// aligning its sides, or an annotation. Rows are as high as the view's
// line height and blocks as high as they ask, so the top of a line is
// arithmetic on a few sparse sums: the extra rows of wrapped lines, kept
// in a Fenwick tree, and the heights blocks add and hidden lines take
// away, kept sorted with their prefix sums. Lines are found at a height
// by bisection, as everything else is measured from the top of a line.

// block is a row of a view that is not a line of its text.
type block struct {
	line   int  // the line it is attached to
	below  bool // below the line, else above it
	height float32
	kind   blockKind
	// For deleted lines (blockDeleted), the lines of the other text it
	// shows; for spacers and separators, what they stand for; for an
	// app's (blockApp), its id and its index in view.blocks.
	from, to int
	// id identifies an annotation; hunk the diff hunk it belongs to.
	id   any
	hunk int
	// sticky keeps the block when its line is hidden, as the separator
	// of the lines a diff collapses does.
	sticky bool
}

type blockKind uint8

const (
	blockSpacer blockKind = iota
	blockDeleted
	blockSeparator
	blockAnnotation
	blockHeader
	blockApp
)

// lineSpan is the lines from to to, inclusive.
type lineSpan struct{ from, to int }

type heightEntry struct {
	line  int32
	extra float32 // the height of blocks
}

type styleHeight struct {
	line      int32
	rowHeight float32
	padTop    float32
	padBottom float32
}

// heights places lines and blocks vertically.
type heights struct {
	lh      float32
	n       int // lines
	hidden  []lineSpan
	blocks  []block // sorted by line, above before below
	entries []heightEntry
	prefix  []float64 // prefix[i] is the extra of entries[:i]
	// hiddenRows[i] is how many rows the hidden spans before i hide.
	hiddenRows []int
	wraps      wrapRows
	wrapsSeen  uint64 // the version of wraps the spans' rows count
	dirty      bool
	// blocks owns a value snapshot: callers may reuse their row buffer.
	// scratch sorts changed input without reflection or new allocations.
	scratch []block
	// styles are the heights and vertical padding of styled lines, by line (LineStyle).
	styles []styleHeight
}

// wrapRows keeps how many rows beyond the first each line wraps into.
type wrapRows struct {
	on          bool
	version     uint64   // changes with any line's measurement or rows
	rowsVersion uint64   // changes only when effective row count changes
	extra       []uint16 // per line; wrapUnknown when not measured
	tree        []int32  // Fenwick tree of the extra rows
	stale       bool     // the tree needs building
	known       int      // lines measured
	wrapped     int      // 实际产生折行（extra > 0）的行数；为 0 时免分配 Fenwick 树
}

const wrapUnknown = 0xffff

func (w *wrapRows) reset(n int, on bool) {
	hadWrapped := w.known > 0 || (w.on != on && len(w.extra) > 0)
	w.on = on
	if !on {
		w.extra, w.tree = nil, nil
		w.known, w.wrapped = 0, 0
		if hadWrapped {
			w.rowsVersion++
		}
		return
	}
	if cap(w.extra) < n {
		w.extra = make([]uint16, n)
	} else {
		w.extra = w.extra[:n]
	}
	for i := range w.extra {
		w.extra[i] = wrapUnknown
	}
	w.stale, w.known, w.wrapped = true, 0, 0
	w.version++
	if hadWrapped {
		w.rowsVersion++
	}
}

func (w *wrapRows) rows(line int) int {
	if !w.on || line < 0 || line >= len(w.extra) || w.extra[line] == wrapUnknown {
		return 1
	}
	return int(w.extra[line]) + 1
}

func (w *wrapRows) set(line, rows int) {
	if !w.on || line < 0 || line >= len(w.extra) {
		return
	}
	old := w.extra[line]
	v := uint16(min(max(rows-1, 0), wrapUnknown-1))
	if old == v {
		return
	}
	w.extra[line] = v
	w.version++
	oldExtra := old
	if old == wrapUnknown {
		w.known++
		oldExtra = 0
	}
	if oldExtra == 0 && v > 0 {
		w.wrapped++
	} else if oldExtra > 0 && v == 0 {
		w.wrapped--
	}
	if oldExtra != v {
		w.rowsVersion++
	}
	if !w.stale && oldExtra != v && len(w.tree) > len(w.extra) {
		for i := line + 1; i <= len(w.extra); i += i & -i {
			w.tree[i] += int32(v) - int32(oldExtra)
		}
	}
}

func (w *wrapRows) build() {
	n := len(w.extra)
	if cap(w.tree) < n+1 {
		w.tree = make([]int32, n+1)
	} else {
		w.tree = w.tree[:n+1]
		clear(w.tree)
	}
	for i, e := range w.extra {
		if e != wrapUnknown && e != 0 {
			w.tree[i+1] += int32(e)
		}
	}
	for i := 1; i <= n; i++ {
		if j := i + i&-i; j <= n {
			w.tree[j] += w.tree[i]
		}
	}
	w.stale = false
}

// before returns the extra rows of the lines before line.
func (w *wrapRows) before(line int) int {
	if !w.on || w.wrapped == 0 {
		return 0
	}
	if w.stale || len(w.tree) <= len(w.extra) {
		w.build()
	}
	s := 0
	for i := min(line, len(w.extra)); i > 0; i -= i & -i {
		s += int(w.tree[i])
	}
	return s
}

// forget has the lines from to to, inclusive, measured again, as what
// shows in them changed.
func (w *wrapRows) forget(from, to int) {
	if !w.on {
		return
	}
	from, to = max(from, 0), min(to, len(w.extra)-1)
	changed, rowsChanged := false, false
	for i := from; i <= to; i++ {
		if old := w.extra[i]; old != wrapUnknown {
			w.extra[i] = wrapUnknown
			w.known--
			changed = true
			if old != 0 {
				w.wrapped--
				rowsChanged = true
			}
		}
	}
	if changed {
		w.version++
	}
	if rowsChanged {
		w.stale = true
		w.rowsVersion++
	}
}

// splice follows a change of lines: the lines from at to at+removed
// replaced by added ones, which are not measured.
func (w *wrapRows) splice(at, removed, added int) {
	if !w.on {
		return
	}
	at = min(at, len(w.extra))
	end := min(at+removed, len(w.extra))
	// 行数未变化（行内编辑）时就地更新并 O(log N) 修正 Fenwick 树，避免搬移整表与全量重建
	if end-at == added {
		rowsChanged := false
		for i := at; i < end; i++ {
			if old := w.extra[i]; old != wrapUnknown {
				w.extra[i] = wrapUnknown
				w.known--
				if old != 0 {
					w.wrapped--
					rowsChanged = true
					if !w.stale && len(w.tree) > len(w.extra) {
						for j := i + 1; j <= len(w.extra); j += j & -j {
							w.tree[j] -= int32(old)
						}
					}
				}
			}
		}
		w.version++
		if rowsChanged {
			w.rowsVersion++
		}
		return
	}
	hadWrapped := false
	for _, e := range w.extra[at:end] {
		if e != wrapUnknown {
			w.known--
			if e != 0 {
				w.wrapped--
				hadWrapped = true
			}
		}
	}
	oldLen := len(w.extra)
	newLen := oldLen - (end - at) + added
	if newLen > cap(w.extra) {
		w.extra = slices.Grow(w.extra, newLen-oldLen)
	}
	w.extra = w.extra[:newLen]
	copy(w.extra[at+added:], w.extra[end:oldLen])
	for i := at; i < at+added; i++ {
		w.extra[i] = wrapUnknown
	}
	w.stale = true
	w.version++
	if hadWrapped || w.wrapped > 0 {
		w.rowsVersion++
	}
}

func (h *heights) wrapAffectsLayout(line int) bool {
	if len(h.hidden) > 0 && h.isHidden(line) {
		return true
	}
	if len(h.styles) > 0 {
		target := int32(line)
		i := sort.Search(len(h.styles), func(k int) bool { return h.styles[k].line >= target })
		if i < len(h.styles) && h.styles[i].line == target {
			return true
		}
	}
	return false
}

func (h *heights) rangeAffectsLayout(from, to int) bool {
	if to < from {
		return false
	}
	if len(h.hidden) > 0 {
		i := sort.Search(len(h.hidden), func(k int) bool { return h.hidden[k].to >= from })
		if i < len(h.hidden) && h.hidden[i].from <= to {
			return true
		}
	}
	if len(h.styles) > 0 {
		lo, hi := int32(from), int32(to)
		i := sort.Search(len(h.styles), func(k int) bool { return h.styles[k].line >= lo })
		if i < len(h.styles) && h.styles[i].line <= hi {
			return true
		}
	}
	return false
}

// setWrapRows 更新单行折行记录；仅当影响隐藏行或样式行时才失效整表高度前缀和
func (h *heights) setWrapRows(line, rows int) {
	prev := h.wraps.rowsVersion
	h.wraps.set(line, rows)
	if h.wraps.rowsVersion == prev {
		return
	}
	if h.wrapAffectsLayout(line) {
		h.dirty = true
	} else if h.wrapsSeen == prev {
		h.wrapsSeen = h.wraps.rowsVersion
	}
}

func (h *heights) forgetWrapRows(from, to int) {
	prev := h.wraps.rowsVersion
	h.wraps.forget(from, to)
	if h.wraps.rowsVersion == prev {
		return
	}
	if h.rangeAffectsLayout(from, to) {
		h.dirty = true
	} else if h.wrapsSeen == prev {
		h.wrapsSeen = h.wraps.rowsVersion
	}
}

func (h *heights) spliceWrapRows(at, removed, added int) {
	prev := h.wraps.rowsVersion
	h.wraps.splice(at, removed, added)
	if h.wraps.rowsVersion == prev {
		return
	}
	if removed != added || h.rangeAffectsLayout(at, at+removed-1) {
		h.dirty = true
	} else if h.wrapsSeen == prev {
		h.wrapsSeen = h.wraps.rowsVersion
	}
}

func (h *heights) setLines(n int) {
	if h.n != n {
		h.n = n
		h.dirty = true
	}
}

func (h *heights) setHidden(spans []lineSpan) {
	if !slices.Equal(h.hidden, spans) {
		h.hidden = append(h.hidden[:0], spans...)
		h.dirty = true
	}
}

// compareBlockPosition orders lines, then blocks above a line before
// those below it. Blocks at the same position keep their original order.
func compareBlockPosition(a, b block) int {
	if a.line != b.line {
		return a.line - b.line
	}
	if a.below == b.below {
		return 0
	}
	if a.below {
		return 1
	}
	return -1
}

func (h *heights) setBlocks(blocks []block) {
	if slices.Equal(h.blocks, blocks) {
		return
	}
	sorted := append(h.scratch[:0], blocks...)
	slices.SortStableFunc(sorted, compareBlockPosition)
	h.scratch = sorted
	if !slices.Equal(h.blocks, sorted) {
		clear(h.blocks)
		h.blocks = append(h.blocks[:0], sorted...)
		h.dirty = true
	}
}

// isHidden reports whether line is hidden.
func (h *heights) isHidden(line int) bool {
	if len(h.hidden) == 0 {
		return false
	}
	i := sort.Search(len(h.hidden), func(i int) bool { return h.hidden[i].to >= line })
	return i < len(h.hidden) && h.hidden[i].from <= line
}

// hiddenSpan returns the run of hidden lines holding line, a hidden one.
func (h *heights) hiddenSpan(line int) lineSpan {
	i := sort.Search(len(h.hidden), func(i int) bool { return h.hidden[i].to >= line })
	if i < len(h.hidden) && h.hidden[i].from <= line {
		return h.hidden[i]
	}
	return lineSpan{line, line}
}

// update makes the entries again after the hidden lines or the blocks
// changed, and the first time, as the zero heights has made none.
func (h *heights) update() {
	if h.wraps.on && (len(h.hidden) > 0 || len(h.styles) > 0) && h.wrapsSeen != h.wraps.rowsVersion {
		h.dirty = true
	}
	if !h.dirty && h.prefix != nil {
		return
	}
	h.dirty = false
	h.wrapsSeen = h.wraps.rowsVersion
	needEntries := len(h.blocks) + len(h.styles)
	if cap(h.entries) < needEntries {
		h.entries = make([]heightEntry, 0, needEntries)
	} else {
		h.entries = h.entries[:0]
	}
	// 快路径：无隐藏行且无行间块（或仅有文末垫底块），单遍直算 entries 与 prefix
	if len(h.hidden) == 0 && (len(h.blocks) == 0 || (len(h.blocks) == 1 && (len(h.styles) == 0 || h.blocks[0].line > int(h.styles[len(h.styles)-1].line)))) {
		hasTailBlock := len(h.blocks) == 1 && h.blocks[0].line < h.n
		capNeed := len(h.styles)
		if hasTailBlock {
			capNeed++
		}
		if cap(h.prefix) < capNeed+1 {
			h.prefix = make([]float64, 0, capNeed+1)
		} else {
			h.prefix = h.prefix[:0]
		}
		h.prefix = append(h.prefix, 0)
		acc := 0.0
		lh := h.lh
		hasWraps := h.wraps.on && h.wraps.wrapped > 0
		extraWraps := h.wraps.extra
		for i := range h.styles {
			s := h.styles[i]
			ln := int(s.line)
			if ln >= h.n {
				break
			}
			rows := 1
			if hasWraps && ln >= 0 && ln < len(extraWraps) {
				if e := extraWraps[ln]; e != wrapUnknown {
					rows = int(e) + 1
				}
			}
			extra := (s.rowHeight-lh)*float32(rows) + s.padTop + s.padBottom
			if extra != 0 {
				h.entries = append(h.entries, heightEntry{s.line, extra})
				acc += float64(extra)
				h.prefix = append(h.prefix, acc)
			}
		}
		if hasTailBlock {
			b := h.blocks[0]
			h.entries = append(h.entries, heightEntry{int32(b.line), b.height})
			acc += float64(b.height)
			h.prefix = append(h.prefix, acc)
		}
		h.hiddenRows = slices.Grow(h.hiddenRows[:0], 1)[:1]
		h.hiddenRows[0] = 0
		return
	}
	hasHidden := len(h.hidden) > 0
	// blocks 与 styles 均已按行升序，直接线性归并避免对数万样式行反复排序
	bi, si := 0, 0
	for bi < len(h.blocks) || si < len(h.styles) {
		for bi < len(h.blocks) && (h.blocks[bi].line >= h.n || hasHidden && !h.blocks[bi].sticky && h.isHidden(h.blocks[bi].line)) {
			bi++
		}
		for si < len(h.styles) && (int(h.styles[si].line) >= h.n || hasHidden && h.isHidden(int(h.styles[si].line))) {
			si++
		}
		hasB := bi < len(h.blocks)
		hasS := si < len(h.styles)
		if !hasB && !hasS {
			break
		}
		if hasB && (!hasS || h.blocks[bi].line <= int(h.styles[si].line)) {
			b := h.blocks[bi]
			bi++
			bl := int32(b.line)
			if n := len(h.entries); n > 0 && h.entries[n-1].line == bl {
				h.entries[n-1].extra += b.height
			} else {
				h.entries = append(h.entries, heightEntry{bl, b.height})
			}
			continue
		}
		s := h.styles[si]
		si++
		extra := (s.rowHeight-h.lh)*float32(h.wraps.rows(int(s.line))) + s.padTop + s.padBottom
		if extra != 0 {
			if n := len(h.entries); n > 0 && h.entries[n-1].line == s.line {
				h.entries[n-1].extra += extra
			} else {
				h.entries = append(h.entries, heightEntry{s.line, extra})
			}
		}
	}
	if cap(h.prefix) < len(h.entries)+1 {
		h.prefix = make([]float64, len(h.entries)+1)
	} else {
		h.prefix = h.prefix[:len(h.entries)+1]
	}
	h.prefix[0] = 0
	for i, e := range h.entries {
		h.prefix[i+1] = h.prefix[i] + float64(e.extra)
	}
	h.hiddenRows = slices.Grow(h.hiddenRows[:0], len(h.hidden)+1)[:len(h.hidden)+1]
	h.hiddenRows[0] = 0
	for i, s := range h.hidden {
		h.hiddenRows[i+1] = h.hiddenRows[i] + h.rowsOf(s.from, min(s.to+1, h.n))
	}
}

// rowsOf returns the rows of the lines from to to, exclusive.
func (h *heights) rowsOf(from, to int) int {
	if to <= from {
		return 0
	}
	return to - from + h.wraps.before(to) - h.wraps.before(from)
}

// extraBefore returns the height of the blocks of the lines before line.
func (h *heights) extraBefore(line int) float64 {
	target := int32(line)
	i := sort.Search(len(h.entries), func(i int) bool { return h.entries[i].line >= target })
	return h.prefix[i]
}

// hiddenBefore returns the rows of the hidden lines before line.
func (h *heights) hiddenBefore(line int) int {
	i := sort.Search(len(h.hidden), func(i int) bool { return h.hidden[i].to >= line })
	rows := h.hiddenRows[i]
	if i < len(h.hidden) && h.hidden[i].from < line {
		rows += h.rowsOf(h.hidden[i].from, line)
	}
	return rows
}

// top returns the top of line, above its blocks; n gives the bottom of
// the last.
func (h *heights) top(line int) float64 {
	h.update()
	line = max(0, min(line, h.n))
	return float64(h.lh)*float64(line+h.wraps.before(line)-h.hiddenBefore(line)) + h.extraBefore(line)
}

func (h *heights) total() float64 { return h.top(h.n) }

// lineAt returns the line whose rows or blocks hold height y: the last
// line that is not hidden starting at or above it.
func (h *heights) lineAt(y float64) int {
	h.update()
	lo, hi := 0, max(0, h.n-1)
	for lo < hi {
		m := (lo + hi + 1) / 2
		if h.top(m) <= y {
			lo = m
		} else {
			hi = m - 1
		}
	}
	// Only an app block standing in for hidden lines maps its own
	// interval to that line. Sticky diff blocks keep the lookup below.
	if lo+1 < h.n && h.isHidden(lo) && h.top(lo+1) > y {
		top := h.top(lo)
		i := sort.Search(len(h.blocks), func(i int) bool { return h.blocks[i].line >= lo })
		for ; i < len(h.blocks) && h.blocks[i].line == lo; i++ {
			b := &h.blocks[i]
			if !b.sticky {
				continue
			}
			bottom := top + float64(b.height)
			if b.kind == blockApp && y >= top && y < bottom {
				return lo
			}
			top = bottom
		}
	}
	// A hidden line shares its top with the lines after it, up to the
	// next shown.
	for lo > 0 && h.isHidden(lo) {
		i := sort.Search(len(h.hidden), func(i int) bool { return h.hidden[i].to >= lo })
		if s := h.hidden[i]; s.to+1 < h.n && h.top(s.to+1) <= y {
			lo = s.to + 1
			break
		}
		lo = h.hidden[i].from - 1
	}
	return max(0, lo)
}

// blocksOf returns the blocks of line, those above it and those below,
// leaving out those of a hidden line but sticky ones.
func (h *heights) blocksOf(line int) (above, below []block) {
	i := sort.Search(len(h.blocks), func(i int) bool { return h.blocks[i].line >= line })
	j := i
	for j < len(h.blocks) && h.blocks[j].line == line {
		j++
	}
	bs := h.blocks[i:j]
	hidden := h.isHidden(line)
	k := 0
	for k < len(bs) && !bs[k].below {
		k++
	}
	above, below = bs[:k], bs[k:]
	if hidden {
		above, below = stickyBlocks(above), stickyBlocks(below)
	}
	return above, below
}

func stickyBlocks(bs []block) []block {
	n := 0
	for _, b := range bs {
		if b.sticky {
			n++
		}
	}
	if n == len(bs) {
		return bs
	}
	if n == 0 {
		return nil
	}
	// Only mixed blocks need a filtered copy. Never compact in place:
	// bs belongs to the height snapshot and also serves shown lines.
	out := make([]block, 0, n)
	for _, b := range bs {
		if b.sticky {
			out = append(out, b)
		}
	}
	return out
}

// lineGeometry is where a line's parts are: the top of its blocks
// above, of its rows and of its blocks below, and its bottom.
type lineGeometry struct {
	top, rows, below, bottom float64
	hidden                   bool
}

func (h *heights) styleAt(line int) (styleHeight, bool) {
	if len(h.styles) == 0 {
		return styleHeight{}, false
	}
	target := int32(line)
	i := sort.Search(len(h.styles), func(i int) bool { return h.styles[i].line >= target })
	if i < len(h.styles) && h.styles[i].line == target {
		return h.styles[i], true
	}
	return styleHeight{}, false
}

func (h *heights) geometry(line int) lineGeometry {
	g := lineGeometry{top: h.top(line)}
	above, below := h.blocksOf(line)
	g.rows = g.top
	for _, b := range above {
		g.rows += float64(b.height)
	}
	g.hidden = h.isHidden(line)
	if !g.hidden {
		if s, ok := h.styleAt(line); ok {
			g.rows += float64(s.padTop)
			g.below = g.rows + float64(s.rowHeight)*float64(h.wraps.rows(line)) + float64(s.padBottom)
		} else {
			g.below = g.rows + float64(h.lh)*float64(h.wraps.rows(line))
		}
	} else {
		g.below = g.rows
	}
	g.bottom = g.below
	for _, b := range below {
		g.bottom += float64(b.height)
	}
	return g
}

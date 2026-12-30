package editor

import (
	"slices"
	"sort"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LineStyle draws a line's text in another font, as a heading's in a
// Markdown editor: its rows are as high as the font and LineHeight make
// them, and the lines after it move down.
type LineStyle struct {
	// Line is the line it styles, from 0.
	Line int
	// Font is the line's font. Its zero fields take the editor's.
	Font Font
	// LineHeight is the height of the line's rows as a multiple of its
	// font's size, as State.LineHeight; 0 takes the editor's.
	LineHeight float32
	// PadTop and PadBottom add vertical space above and below the line's rows, in DIPs.
	PadTop, PadBottom float32
	// Inset reserves space at the left of every display row, in DIPs.
	Inset float32
	// ClipLeft and ClipWidth clip text and hosted replacements to a window
	// relative to TextX. A zero width leaves the line unclipped.
	ClipLeft, ClipWidth float32
	// NoWrap keeps this line in a single display row.
	NoWrap bool
	// NoCompositionUnderline hides the input method's underline on this line.
	NoCompositionUnderline bool
	// Color overrides prose and caret colors while preserving syntax colors.
	Color style.Color
	// Background fills the text column from BackgroundInset to its right edge.
	Background      style.Color
	BackgroundInset float32
	// Navigation controls caret placement on styled lines.
	Navigation LineNavigation
}

// LineNavigation defines how the caret reaches a logical line.
type LineNavigation struct {
	// Group changes reset the caret to the start of the destination line.
	Group int
	// TextStart is the byte column after a prefix that can be hidden.
	// It aligns text positions when moving between lines of the same group.
	TextStart int
	// Skip keeps the line visible while arrow keys and pointer hit tests skip it.
	Skip bool
}

// lineStyleTemplate 是去除 Line 字段后的样式模板，用于去重共享
type lineStyleTemplate struct {
	Font                   Font
	LineHeight             float32
	PadTop, PadBottom      float32
	Inset                  float32
	ClipLeft, ClipWidth    float32
	NoWrap                 bool
	NoCompositionUnderline bool
	Color                  style.Color
	Background             style.Color
	BackgroundInset        float32
	Navigation             LineNavigation
}

func makeLineStyleTemplate(s LineStyle) lineStyleTemplate {
	return lineStyleTemplate{
		Font:                   s.Font,
		LineHeight:             s.LineHeight,
		PadTop:                 s.PadTop,
		PadBottom:              s.PadBottom,
		Inset:                  s.Inset,
		ClipLeft:               s.ClipLeft,
		ClipWidth:              s.ClipWidth,
		NoWrap:                 s.NoWrap,
		NoCompositionUnderline: s.NoCompositionUnderline,
		Color:                  s.Color,
		Background:             s.Background,
		BackgroundInset:        s.BackgroundInset,
		Navigation:             s.Navigation,
	}
}

func (t lineStyleTemplate) forLine(line int) LineStyle {
	return LineStyle{
		Line:                   line,
		Font:                   t.Font,
		LineHeight:             t.LineHeight,
		PadTop:                 t.PadTop,
		PadBottom:              t.PadBottom,
		Inset:                  t.Inset,
		ClipLeft:               t.ClipLeft,
		ClipWidth:              t.ClipWidth,
		NoWrap:                 t.NoWrap,
		NoCompositionUnderline: t.NoCompositionUnderline,
		Color:                  t.Color,
		Background:             t.Background,
		BackgroundInset:        t.BackgroundInset,
		Navigation:             t.Navigation,
	}
}

// styledLineRef 仅 24 字节无指针结构，用于压缩大量重复空行样式存储
type styledLineRef struct {
	line  int
	at    int
	style uint32
}

// lineStyleKey tells apart the views that lay out styled lines: one for
// each font and line height.
type lineStyleKey struct {
	font   Font
	height float32
	inset  float32
	color  style.Color
	noWrap bool
}

// setLineStyles styles the lines of styles, the last given for a line
// winning, and lays out again only the lines whose style changed.
func (ed *editor) setLineStyles(styles []LineStyle) {
	v := &ed.view
	n := v.text.LineCount()
	v.indexOffsets(len(styles))
	palette := make([]lineStyleTemplate, 0, 16)
	paletteIndex := make(map[lineStyleTemplate]uint32, 16)
	intern := func(s LineStyle) uint32 {
		tpl := makeLineStyleTemplate(s)
		if idx, ok := paletteIndex[tpl]; ok {
			return idx
		}
		idx := uint32(len(palette))
		palette = append(palette, tpl)
		paletteIndex[tpl] = idx
		return idx
	}
	next := slices.Grow(v.styleScratch[:0], len(styles))
	for _, s := range styles {
		if s.Line >= 0 && s.Line < n {
			next = append(next, styledLineRef{
				line:  s.Line,
				at:    v.lineOffset(s.Line),
				style: intern(s),
			})
		}
	}
	slices.SortStableFunc(next, func(a, b styledLineRef) int { return a.line - b.line })
	out := next[:0]
	for _, s := range next {
		if k := len(out); k > 0 && out[k-1].line == s.line {
			out[k-1] = s
			continue
		}
		out = append(out, s)
	}
	sameAll := len(v.lineStyles) == len(out)
	if sameAll {
		for i := range out {
			if v.lineStyles[i].line != out[i].line || v.lineStyles[i].at != out[i].at ||
				v.stylePalette[v.lineStyles[i].style] != palette[out[i].style] {
				sameAll = false
				break
			}
		}
	}
	if sameAll {
		v.styleScratch = out[:0]
		return
	}
	old, oldPalette := v.lineStyles, v.stylePalette
	for i, j := 0, 0; i < len(old) || j < len(out); {
		switch {
		case j >= len(out) || i < len(old) && old[i].line < out[j].line:
			v.forgetLines(old[i].at, old[i].at)
			i++
		case i >= len(old) || out[j].line < old[i].line:
			v.forgetLines(out[j].at, out[j].at)
			j++
		default:
			if oldPalette[old[i].style] != palette[out[j].style] {
				v.forgetLines(out[j].at, out[j].at)
			}
			i++
			j++
		}
	}
	if len(out) == 0 {
		v.lineStyles, v.styleScratch, v.stylePalette = nil, nil, nil
	} else {
		v.lineStyles, v.stylePalette = out, palette
		v.styleScratch = old[:0]
	}
	v.stylesDirty = true
}

// lineStyle returns the style of line, or zero and false.
func (v *view) lineStyle(line int) (LineStyle, bool) {
	if len(v.lineStyles) == 0 {
		return LineStyle{}, false
	}
	i := sort.Search(len(v.lineStyles), func(i int) bool { return v.lineStyles[i].line >= line })
	if i < len(v.lineStyles) && v.lineStyles[i].line == line {
		ref := v.lineStyles[i]
		return v.stylePalette[ref.style].forLine(ref.line), true
	}
	return LineStyle{}, false
}

func (v *view) lineNavigation(line int, enabled bool) LineNavigation {
	if enabled {
		if s, ok := v.lineStyle(line); ok {
			return s.Navigation
		}
	}
	return LineNavigation{}
}

func (ed *editor) lineClip(line int, box ui.Rect) ui.Rect {
	if s, ok := ed.view.lineStyle(line); ok && s.ClipWidth > 0 {
		box.X += ed.textX + s.ClipLeft
		box.W = s.ClipWidth
	}
	return box
}

// styledView returns the view that lays out lines in style s: one of the
// editor's text, highlighter, inlays and replacements, in the font s
// makes of the editor's, with widths, shaped rows and layouts of its own.
func (v *view) styledView(s LineStyle) *view {
	f := s.Font
	if f.Family == "" {
		f.Family = v.font.Family
	}
	if f.Size <= 0 {
		f.Size = v.font.Size
	}
	if f.Weight == 0 {
		f.Weight = v.font.Weight
	}
	if !f.Italic {
		f.Italic = v.font.Italic
	}
	if f.Features == "" {
		f.Features = v.font.Features
	}
	height := s.LineHeight
	if height <= 0 {
		height = v.lineHeight / v.font.Size
	}
	key := lineStyleKey{font: f, height: height, inset: s.Inset, color: s.Color, noWrap: s.NoWrap}
	if v.styleViews == nil {
		v.styleViews = map[lineStyleKey]*view{}
	}
	child := v.styleViews[key]
	if child == nil {
		child = &view{}
		v.styleViews[key] = child
	}
	child.styleGen = v.styleGen
	if child.version != v.version || child.buf != v.buf || child.hl != v.hl {
		child.lines.m = nil
	}
	child.buf, child.text, child.version, child.hl = v.buf, v.text, v.version, v.hl
	child.repls, child.replExtras, child.inlays = v.repls, v.replExtras, v.inlays
	child.lineInset = s.Inset
	child.setStyle(f, height, v.scale, v.tabSize)
	child.setTheme(v.theme.withLineColor(s.Color))
	width := v.wrapWidth
	if width > 0 && s.Inset > 0 {
		width = max(1, width-s.Inset)
	}
	child.setWrap(v.wrap && !s.NoWrap, width)
	return child
}

// refreshLineHeights gives the heights the rows of the styled lines, once
// the styles, the editor's font or the wraps changed, and lets go of the
// views of styles no line has any longer.
func (v *view) refreshLineHeights() {
	if !v.stylesDirty {
		return
	}
	v.stylesDirty = false
	if len(v.lineStyles) == 0 && len(v.heights.styles) == 0 && len(v.styleViews) == 0 {
		return
	}
	v.styleGen++
	hs := v.heights.styles[:0]
	for _, ref := range v.lineStyles {
		s := v.stylePalette[ref.style].forLine(ref.line)
		child := v.styledView(s)
		hs = append(hs, styleHeight{
			line:      ref.line,
			rowHeight: child.lineHeight,
			padTop:    max(0, s.PadTop),
			padBottom: max(0, s.PadBottom),
		})
	}
	v.heights.styles = hs
	v.heights.dirty = true
	for k, child := range v.styleViews {
		if child.styleGen != v.styleGen {
			delete(v.styleViews, k)
		}
	}
}

// moveLineStyles moves the styles through changes of the text, by where
// their lines start: settleLineStyles finds their lines once the text is
// the last of the changes'.
func (v *view) moveLineStyles(cs []change) {
	for i := range v.lineStyles {
		v.lineStyles[i].at = mapOffset(v.lineStyles[i].at, cs, biasRight)
	}
	if len(v.lineStyles) > 0 {
		v.stylesDirty = true
	}
}

// settleLineStyles finds the lines of the styles after edits moved them,
// keeping the first of those that came to one line.
func (v *view) settleLineStyles() {
	v.indexOffsets(len(v.lineStyles))
	for i := range v.lineStyles {
		s := &v.lineStyles[i]
		s.line = v.offsetLine(s.at)
		s.at = v.lineOffset(s.line)
	}
	v.lineStyles = slices.CompactFunc(v.lineStyles, func(a, b styledLineRef) bool { return a.line == b.line })
}

// rowHeight returns the height of line's rows.
func (v *view) rowHeight(line int) float32 { return v.heights.rowHeight(line) }

// rowHeight returns the height of line's rows: its style's, or the
// view's line height.
func (h *heights) rowHeight(line int) float32 {
	if s, ok := h.styleAt(line); ok {
		return s.rowHeight
	}
	return h.lh
}

// invalidateStyledLines has the styled lines laid out again, as the
// editor's are after the inlays changed.
func (v *view) invalidateStyledLines() {
	for _, child := range v.styleViews {
		child.lines.m = nil
	}
}

func (ed *editor) setTextBackgrounds(bgs []TextBackground) bool {
	v := &ed.view
	out := slices.Grow(v.textBgScratch[:0], len(bgs))
	sorted := true
	for _, b := range bgs {
		if b.Start >= b.End || b.Color.A == 0 {
			continue
		}
		if n := len(out); n > 0 && (b.Start < out[n-1].Start || b.Start == out[n-1].Start && b.End < out[n-1].End) {
			sorted = false
		}
		out = append(out, b)
	}
	if !sorted {
		slices.SortStableFunc(out, func(a, b TextBackground) int {
			if a.Start != b.Start {
				return a.Start - b.Start
			}
			return a.End - b.End
		})
	}
	if slices.Equal(v.textBgs, out) {
		v.textBgScratch = out[:0]
		return false
	}
	overlap := false
	for i := 1; i < len(out); i++ {
		if out[i].Start < out[i-1].End {
			overlap = true
			break
		}
	}
	old := v.textBgs
	v.textBgs, v.textBgScratch, v.textBgsOverlap = out, old[:0], overlap
	if len(out) == 0 {
		v.textBgs, v.textBgScratch = nil, nil
	}
	return true
}

// moveTextBgs moves text backgrounds with edits, growing at inner edges and dropping empty ranges.
func (v *view) moveTextBgs(cs []change) {
	if len(v.textBgs) == 0 {
		return
	}
	out := v.textBgs[:0]
	overlap := false
	for _, b := range v.textBgs {
		b.Start = mapOffset(b.Start, cs, biasLeft)
		b.End = mapOffset(b.End, cs, biasRight)
		if b.End <= b.Start {
			continue
		}
		if len(out) > 0 && b.Start < out[len(out)-1].End {
			overlap = true
		}
		out = append(out, b)
	}
	v.textBgs, v.textBgsOverlap = out, overlap
}

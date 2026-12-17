package ui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/ywxzm03/Miora/internal/markdownview"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

type richStyle struct {
	size      float32
	weight    s.Weight
	italic    bool
	strike    bool
	underline bool
	code      bool
	sub       bool
	mark      bool
	color     s.Color
	bg        s.Color
	inLink    bool
	explicitC bool
}

type richLink struct {
	href  string
	title string
	note  string
}

type richPiece struct {
	spans []ui.Span
	// sources maps each visible rune to its source byte, for live editing
	sources []int
	link    *richLink
	obj     *markdown.InlineObject
	image   *mdxmd.ImageItem
}

type richBuilder struct {
	th      *markdown.Theme
	ctx     *previewRenderCtx
	source  string
	base    richStyle
	html    []string
	spans   []mdxmd.InlineSpanStyle
	anchors []mdxmd.InlineAnchor
	pieces  []richPiece
}

func richInlineBlockView(d *parser.Document, blockIdx int, ctx *previewRenderCtx) {
	b := d.Block(blockIdx)
	th := ctx.th

	base := richStyle{
		size:  th.FontSize,
		color: th.Text,
	}
	blockStyle := s.Of(
		s.FontSize(th.FontSize),
		s.LineHeight(th.LineHeight),
		s.TextColor(th.Text),
		s.LetterSpacing(markdownLetterSpacing),
	)
	var headingLevel int
	if b.Kind == parser.Heading && b.Level >= 1 && b.Level <= 6 {
		h := th.Headings[b.Level-1]
		headingLevel = b.Level
		base.size = th.FontSize * h.Size
		base.weight = h.Weight
		if h.Color.IsSet() {
			base.color = h.Color
		}
		blockStyle = s.Of(
			s.FontSize(base.size),
			s.FontWeight(base.weight),
			s.LineHeight(th.LineHeight),
			s.TextColor(base.color),
			s.LetterSpacing(markdownLetterSpacing),
		)
	} else if mdxmd.InsidePlainQuote(d, blockIdx) {
		base.color = th.QuoteText
		blockStyle = s.Of(blockStyle, s.TextColor(th.QuoteText))
	}

	pieces := buildRichPieces(d.Inlines(blockIdx), base, ctx, d.Source())
	el := renderRichPieces(pieces, blockStyle, ctx)
	if headingLevel > 0 {
		el.Role(ui.RoleHeading).Level(headingLevel)
	}
}

func buildRichPieces(in []parser.Inline, base richStyle, ctx *previewRenderCtx, source string) []richPiece {
	rb := &richBuilder{
		th:     ctx.th,
		ctx:    ctx,
		source: source,
		base:   base,
	}
	rb.walk(in, 0, len(in), base, nil)
	return rb.pieces
}

func renderRichPieces(pieces []richPiece, textStyle s.Attr, ctx *previewRenderCtx) ui.Element {
	return ui.RichText(func() {
		for _, pc := range pieces {
			if pc.obj != nil {
				obj := *pc.obj
				st := s.Of(s.Width(obj.Width), s.Height(obj.Height+obj.Depth), s.NoShrink(true))
				if obj.Depth > 0 {
					st = s.Of(st, s.BaselineShift(-obj.Depth))
				}
				if pc.link != nil {
					st = s.Of(st, s.Cursor(s.CursorPointer))
				}
				el := ui.Box().Style(st)
				if pc.image != nil {
					item := *pc.image
					el.Style(s.Cursor(s.CursorDefault)).Children(func() {
						loadImageItem(ctx.images, ctx.baseDir, item, ctx.onMediaLoad, func(result imageLoadResult, _ func()) {
							if result.status == imgReady {
								ui.Image(func() ui.ImageSource { return result.src }).Fit(ui.Contain).
									Label(item.Alt).Style(s.Width(s.Fill), s.Height(s.Fill))
							} else {
								ui.Text(item.Alt).Style(s.FontSize(ctx.th.FontSize*0.75), s.TextColor(ctx.th.Muted), s.NoWrap(true))
							}
						})
					})
				} else {
					el.Draw(func(p *ui.Painter, r ui.Rect) { obj.Draw(p, r) })
				}
				if pc.link != nil {
					attachRichLink(el, *pc.link, ctx)
				}
				continue
			}
			el := ui.Spans(pc.spans)
			if pc.link != nil {
				el.Role(ui.RoleLink).Label(spansPlainText(pc.spans)).Style(s.Cursor(s.CursorPointer))
				attachRichLink(el, *pc.link, ctx)
			}
		}
	}).Style(textStyle)
}

func attachRichLink(el ui.Element, link richLink, ctx *previewRenderCtx) {
	if link.note != "" {
		return
	}
	href := link.href
	el.OnClick(func() {
		if ctx.onLink != nil {
			ctx.onLink(href)
		}
	})
	tip := link.title
	if tip == "" && href != "" && !strings.HasPrefix(href, "#") {
		tip = href
	}
	if tip != "" {
		el.Tooltip(tip)
	}
}

func measureRichPieces(c *ui.Context, pieces []richPiece, th *markdown.Theme, weight s.Weight, maxW float32) (width, height float32) {
	flat := flattenRichPieces(pieces, th)
	if len(flat) == 0 {
		return 0, th.FontSize * th.LineHeight
	}
	layout := c.ShapeRichText(flat, s.Of(
		s.Font(th.Font),
		s.FontSize(th.FontSize),
		s.LineHeight(th.LineHeight),
		s.FontWeight(weight),
		s.LetterSpacing(markdownLetterSpacing),
	), maxW)
	return layout.Width, max(layout.Height, th.FontSize*th.LineHeight)
}

func flattenRichPieces(pieces []richPiece, th *markdown.Theme) []ui.Span {
	var flat []ui.Span
	for _, pc := range pieces {
		if pc.obj != nil {
			flat = append(flat, ui.Span{
				Text:          "\uFFFC",
				Style:         s.FontSize(th.FontSize),
				ObjectWidth:   pc.obj.Width,
				ObjectHeight:  pc.obj.Height,
				ObjectDescent: pc.obj.Depth,
			})
			continue
		}
		flat = append(flat, pc.spans...)
	}
	return flat
}

func flattenRichSources(pieces []richPiece) []int {
	var sources []int
	for _, pc := range pieces {
		sources = append(sources, pc.sources...)
	}
	return sources
}

func inlineImageObjectSize(ctx *previewRenderCtx, src string, fontSize float32) markdown.InlineObject {
	const (
		maxWidth  float32 = 240
		maxHeight float32 = 140
	)
	if ctx != nil && ctx.images != nil {
		if cached, ok := ctx.images.Peek(ctx.baseDir, src); ok {
			if w, h := imageNaturalSize(cached); w > 0 && h > 0 {
				scale := min(float32(1), min(maxWidth/w, maxHeight/h))
				dispW := max(fontSize, w*scale)
				dispH := max(fontSize, h*scale)
				var depth float32
				if dispH <= fontSize*1.6 {
					depth = fontSize * 0.2
				}
				return markdown.InlineObject{
					Width:  dispW,
					Height: dispH,
					Depth:  depth,
					Draw: func(p *ui.Painter, r ui.Rect) {
						p.Image(cached, r, ui.Contain)
					},
				}
			}
		}
	}
	return markdown.InlineObject{Width: fontSize * 2.5, Height: fontSize, Depth: fontSize * 0.2}
}

func fitInlineImages(pieces []richPiece, maxWidth float32) {
	if maxWidth <= 0 {
		return
	}
	for i := range pieces {
		pc := &pieces[i]
		if pc.image == nil || pc.obj == nil || pc.obj.Width <= maxWidth {
			continue
		}
		ratio := maxWidth / pc.obj.Width
		pc.obj.Width = maxWidth
		pc.obj.Height = max(1, pc.obj.Height*ratio)
		pc.obj.Depth *= ratio
	}
}

func (rb *richBuilder) walk(in []parser.Inline, from, to int, cur richStyle, activeLink *richLink) {
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Text:
			rb.emitText(n.Text, n.Start, n.End, rb.effectiveStyle(cur), rb.effectiveLink(activeLink))
		case parser.SoftBreak:
			rb.emitText(" ", n.Start, n.End, rb.effectiveStyle(cur), rb.effectiveLink(activeLink))
		case parser.LineBreak:
			rb.emitText("\n", n.Start, n.End, rb.effectiveStyle(cur), rb.effectiveLink(activeLink))
		case parser.Code:
			cs := rb.effectiveStyle(cur)
			cs.code = true
			rb.emitText(n.Text, n.Start, n.End, cs, rb.effectiveLink(activeLink))
		case parser.Emphasis:
			cs := cur
			cs.italic = true
			rb.walk(in, k+1, n.Next, cs, activeLink)
		case parser.Strong:
			cs := cur
			cs.weight = rb.th.StrongWeight
			if !cs.explicitC && !cs.inLink && rb.th.Strong != rb.th.Text {
				cs.color = rb.th.Strong
			}
			rb.walk(in, k+1, n.Next, cs, activeLink)
		case parser.Strikethrough:
			cs := cur
			cs.strike = true
			rb.walk(in, k+1, n.Next, cs, activeLink)
		case parser.Link:
			link := activeLink
			cs := cur
			if link == nil && !n.Pending && n.Dest != "" {
				l := richLink{href: n.Dest, title: n.Title}
				link = &l
				cs.inLink = true
			}
			rb.walk(in, k+1, n.Next, cs, link)
		case parser.Image:
			cs := rb.effectiveStyle(cur)
			cs.color = rb.th.Muted
			alt := parser.PlainText(in[k+1 : n.Next])
			if alt == "" {
				alt = "image"
			}
			if rb.ctx.images != nil && !n.Pending && n.Dest != "" {
				size := max(cs.size, rb.th.FontSize)
				obj := inlineImageObjectSize(rb.ctx, n.Dest, size)
				rb.pieces = append(rb.pieces, richPiece{
					link:    rb.effectiveLink(activeLink),
					sources: []int{n.Start},
					obj:     &obj,
					image:   &mdxmd.ImageItem{Src: n.Dest, Alt: alt, Title: n.Title, Start: n.Start, End: n.End},
				})
				continue
			}
			rb.emitText("["+alt+"]", n.Start, n.End, cs, rb.effectiveLink(activeLink))
		case parser.Math:
			eff := rb.effectiveStyle(cur)
			size := eff.size
			if size <= 0 {
				size = rb.th.FontSize
			}
			ink := eff.color
			if !ink.IsSet() {
				ink = rb.th.Text
			}
			if rb.ctx.math != nil {
				if obj, ok := inlineMathObject(rb.ctx.math, ink, n.Text, size); ok {
					rb.pieces = append(rb.pieces, richPiece{
						link:    rb.effectiveLink(activeLink),
						sources: []int{n.Start},
						obj:     &obj,
					})
					continue
				}
			}
			cs := eff
			cs.code = true
			cs.color = rb.th.Muted
			rb.emitText(n.Text, n.Start, n.End, cs, rb.effectiveLink(activeLink))
		case parser.FootnoteRef:
			cs := rb.effectiveStyle(cur)
			cs.sub = true
			cs.color = rb.th.Link
			label := n.Text
			if rb.ctx.footnoteNumber != nil {
				if num := rb.ctx.footnoteNumber(n.Text); num > 0 {
					label = strconv.Itoa(num)
				}
			}
			noteLink := &richLink{note: n.Text}
			rb.emitText("["+label+"]", n.Start, n.End, cs, noteLink)
		case parser.HTML:
			rb.handleHTML(n.Text, n.Start, n.End, cur, activeLink)
		}
	}
}

func (rb *richBuilder) handleHTML(raw string, start, end int, cur richStyle, activeLink *richLink) {
	if mdxmd.IsHTMLComment(raw) {
		return
	}
	if sp, ok := mdxmd.ParseSpanOpenTag(raw); ok {
		if !strings.HasSuffix(strings.TrimSpace(raw), "/>") {
			rb.spans = append(rb.spans, sp)
		}
		return
	}
	if mdxmd.IsClosingTag(raw, "span") {
		if len(rb.spans) > 0 {
			rb.spans = rb.spans[:len(rb.spans)-1]
			return
		}
	}
	if anchor, ok := mdxmd.ParseAnchorOpenTag(raw); ok {
		if !strings.HasSuffix(strings.TrimSpace(raw), "/>") {
			rb.anchors = append(rb.anchors, anchor)
		}
		return
	}
	if mdxmd.IsClosingTag(raw, "a") {
		if len(rb.anchors) > 0 {
			rb.anchors = rb.anchors[:len(rb.anchors)-1]
			return
		}
	}

	t := richHTMLTagName(raw)
	closing := strings.HasPrefix(strings.TrimSpace(raw), "</")
	switch t {
	case "br":
		rb.emitText("\n", start, end, rb.effectiveStyle(cur), rb.effectiveLink(activeLink))
		return
	case "b", "strong", "i", "em", "u", "ins", "s", "del", "strike", "code", "kbd", "samp", "mark", "sub", "sup", "small":
		if closing {
			for i := len(rb.html) - 1; i >= 0; i-- {
				if rb.html[i] == t {
					rb.html = append(rb.html[:i], rb.html[i+1:]...)
					break
				}
			}
		} else if !strings.HasSuffix(strings.TrimSpace(raw), "/>") {
			rb.html = append(rb.html, t)
		}
		return
	}
	rb.emitText(raw, start, end, rb.effectiveStyle(cur), rb.effectiveLink(activeLink))
}

func richHTMLTagName(raw string) string {
	tag := strings.ToLower(strings.Trim(raw, "<>/ \t\n\r"))
	if idx := strings.IndexAny(tag, " \t\n\r"); idx >= 0 {
		tag = tag[:idx]
	}
	return tag
}

func (rb *richBuilder) effectiveLink(mdLink *richLink) *richLink {
	if mdLink != nil {
		return mdLink
	}
	if len(rb.anchors) > 0 {
		a := rb.anchors[len(rb.anchors)-1]
		return &richLink{href: a.Href, title: a.Title}
	}
	return nil
}

func (rb *richBuilder) effectiveStyle(base richStyle) richStyle {
	st := base
	if len(rb.anchors) > 0 {
		st.inLink = true
		if strings.HasPrefix(rb.anchors[len(rb.anchors)-1].Href, "#"+mdxmd.PreviewFootnoteAnchorPrefix) {
			st.sub = true
		}
	}
	for _, tag := range rb.html {
		switch tag {
		case "b", "strong":
			st.weight = rb.th.StrongWeight
		case "i", "em":
			st.italic = true
		case "u", "ins":
			st.underline = true
		case "s", "del", "strike":
			st.strike = true
		case "code", "kbd", "samp":
			st.code = true
		case "mark":
			st.mark = true
		case "sub", "sup", "small":
			st.sub = true
		}
	}
	for _, sp := range rb.spans {
		if sp.HasColor {
			st.color = rgbaToStyleColor(sp.Color)
			st.explicitC = true
		}
		if sp.HasBg {
			st.bg = rgbaToStyleColor(sp.Bg)
		}
	}
	return st
}

func (rb *richBuilder) emitText(text string, start, end int, st richStyle, link *richLink) {
	if text == "" {
		return
	}
	th := rb.th
	size := st.size
	if size <= 0 {
		size = th.FontSize
	}
	weight := st.weight
	var font string
	var bg s.Color
	var radius float32
	color := st.color

	if st.code {
		font = th.CodeFont
		size *= th.InlineCodeSize
		bg = th.CodeBackground
		radius = max(3, size/4)
		if !st.explicitC && !st.inLink {
			color = th.Code
		}
	}
	if st.sub {
		size *= 0.75
	}
	if st.mark {
		bg = th.Mark
	}
	if st.bg.IsSet() {
		bg = st.bg
		if radius == 0 {
			radius = 3
		}
	}
	if st.inLink && !st.explicitC {
		color = th.Link
	}

	var attrs []s.Attr
	if weight != 0 {
		attrs = append(attrs, s.FontWeight(weight))
	}
	if st.italic {
		attrs = append(attrs, s.Italic(true))
	}
	if st.strike {
		attrs = append(attrs, s.Strikethrough(true))
		if !st.explicitC && !st.inLink {
			color = th.Muted
		}
	}
	if st.underline {
		attrs = append(attrs, s.Underline(true))
	}
	if size != rb.base.size {
		attrs = append(attrs, s.FontSize(size))
	}
	if font != "" {
		attrs = append(attrs, s.Font(font))
	}
	if bg.IsSet() {
		attrs = append(attrs, s.Background(bg))
		if radius > 0 {
			attrs = append(attrs, s.Radius(radius))
		}
	}
	if color.IsSet() {
		attrs = append(attrs, s.TextColor(color))
	}
	span := ui.Span{Text: text, Style: s.Of(attrs...)}
	sources := rb.sourceOffsets(text, start, end)

	if n := len(rb.pieces); n > 0 && rb.pieces[n-1].obj == nil && sameRichLink(rb.pieces[n-1].link, link) {
		rb.pieces[n-1].spans = append(rb.pieces[n-1].spans, span)
		rb.pieces[n-1].sources = append(rb.pieces[n-1].sources, sources...)
		return
	}
	rb.pieces = append(rb.pieces, richPiece{
		spans:   []ui.Span{span},
		sources: sources,
		link:    link,
	})
}

func (rb *richBuilder) sourceOffsets(text string, start, end int) []int {
	count := utf8.RuneCountInString(text)
	if count == 0 {
		return nil
	}
	sources := make([]int, 0, count)
	cursor := max(0, start)
	for _, r := range text {
		at := -1
		for i := cursor; i < min(end, len(rb.source)); {
			next, size := utf8.DecodeRuneInString(rb.source[i:min(end, len(rb.source))])
			if next == r {
				at = i
				cursor = i + size
				break
			}
			i += size
		}
		if at < 0 {
			at = min(cursor, max(0, end))
		}
		sources = append(sources, at)
	}
	return sources
}

func sameRichLink(a, b *richLink) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func rgbaToStyleColor(c mdxmd.RGBAColor) s.Color {
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255.0)
}

func spansPlainText(spans []ui.Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

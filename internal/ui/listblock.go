package ui

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/markdownview"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

func listBlockView(d *parser.Document, listIdx, depth int, ctx *previewRenderCtx) {
	b := d.Block(listIdx)
	th := ctx.th

	var itemIndices []int
	for k := listIdx + 1; k < b.Next; k = d.Block(k).Next {
		itemIndices = append(itemIndices, k)
	}

	gutterW := th.FontSize * th.ListIndent
	if b.Ordered {
		lastNum := b.Number + len(itemIndices) - 1
		gutterW = orderedListGutterWidth(ui.Current(), th, b.Number, lastNum, b.Marker, depth)
	}

	inQuote := mdxmd.InsidePlainQuote(d, listIdx)
	itemGap := th.FontSize * listLooseSpacing
	if b.Tight {
		itemGap = th.FontSize * th.ItemSpacing
	}

	renderItem := func(idx, itemIdx int) {
		topPad := float32(0)
		if idx > 0 {
			topPad = itemGap
		}
		ui.Row().Role(ui.RoleListItem).Style(
			s.Width(s.Fill),
			s.Align(s.Start),
			s.Padding(topPad, 0, 0, 0),
		).Children(func() {
			listItemContentView(d, listIdx, itemIdx, idx, depth, inQuote, ctx, gutterW)
		})
	}

	ui.Column().Role(ui.RoleList).Style(s.Width(s.Fill)).Children(func() {
		for idx, itemIdx := range itemIndices {
			renderItem(idx, itemIdx)
		}
	})
}

func listBlockItemView(d *parser.Document, listIdx, itemIdx, ordinal int, ctx *previewRenderCtx) {
	b := d.Block(listIdx)
	th := ctx.th
	count := 0
	for k := listIdx + 1; k < b.Next; k = d.Block(k).Next {
		count++
	}
	lastNum := b.Number + max(0, count-1)
	gutterW := th.FontSize * th.ListIndent
	if b.Ordered {
		gutterW = orderedListGutterWidth(ui.Current(), th, b.Number, lastNum, b.Marker, mdxmd.ListDepth(d, listIdx))
	}
	topPad := float32(0)
	if ordinal > 0 {
		topPad = th.FontSize * listLooseSpacing
		if b.Tight {
			topPad = th.FontSize * th.ItemSpacing
		}
	}
	ui.Row().Role(ui.RoleListItem).Style(
		s.Width(s.Fill),
		s.Align(s.Start),
		s.Padding(topPad, 0, 0, 0),
	).Children(func() {
		listItemContentView(d, listIdx, itemIdx, ordinal, mdxmd.ListDepth(d, listIdx), mdxmd.InsidePlainQuote(d, listIdx), ctx, gutterW)
	})
}

func listItemContentView(
	d *parser.Document,
	listIdx, itemIdx, ordinal, depth int,
	inQuote bool,
	ctx *previewRenderCtx,
	gutterW float32,
) {
	b := d.Block(listIdx)
	th := ctx.th
	ib := d.Block(itemIdx)
	listItemMarkerView(th, b.Ordered, b.Number+ordinal, b.Marker, depth, gutterW, ib.Task)
	ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		listItemBodyView(d, itemIdx, depth, b.Tight, inQuote, ctx)
	})
}

func orderedListGutterWidth(c *ui.Context, th *markdown.Theme, firstNum, lastNum int, marker byte, depth int) float32 {
	baseGutter := th.FontSize * th.ListIndent
	markerStyle := s.Of(s.Font(th.Font), s.FontSize(th.FontSize), s.LetterSpacing(0))
	if depth%3 == 0 {
		digits := 1
		for n := lastNum; n >= 10; n /= 10 {
			digits++
		}
		if digits == 1 {
			return baseGutter
		}
		oneDigitW := c.ShapeText("9"+string(marker), markerStyle, 0).Width
		multiDigitW := c.ShapeText(strings.Repeat("9", digits)+string(marker), markerStyle, 0).Width
		actualW := c.ShapeText(strconv.Itoa(lastNum)+string(marker), markerStyle, 0).Width
		extraW := max(multiDigitW, actualW) - oneDigitW
		return baseGutter + max(0, extraW)
	}
	width := baseGutter
	for _, num := range []int{firstNum, lastNum} {
		label := orderedListLabel(num, depth, marker)
		width = max(width, c.ShapeText(label, markerStyle, 0).Width+th.FontSize*0.5)
	}
	return width
}

func listItemMarkerView(th *markdown.Theme, ordered bool, num int, marker byte, depth int, gutterW float32, task parser.Task) {
	firstLineH := th.FontSize * listLineHeight
	box := ui.Row().Style(
		s.Width(gutterW),
		s.NoShrink(true),
	).Unselectable()

	box.Children(func() {
		switch {
		case task != parser.NoTask:
			listTaskCheckboxView(th, firstLineH, task == parser.Checked)
		case ordered:
			ui.Text(orderedListLabel(num, depth, marker)).Style(
				s.Width(gutterW),
				s.FontSize(th.FontSize),
				s.LineHeight(listLineHeight),
				s.LetterSpacing(0),
				s.TextColor(listMarkerColor),
				s.TextAlign(s.Start),
			)
		default:
			ui.Row().Style(
				s.Width(gutterW),
				s.Height(firstLineH),
				s.Align(s.Center),
				s.Padding(0, 0, 0, 4),
			).Children(func() {
				listBulletDotView(depth)
			})
		}
	})
}

func listBulletDotView(depth int) {
	switch depth % 4 {
	case 0:
		ui.Box().Label(l10n.T("无序列表圆点")).Role(ui.RoleNone).Style(
			s.Width(listBulletSize),
			s.Height(listBulletSize),
			s.Radius(999),
			s.Background(listMarkerColor),
			s.Translate(0, 1),
			s.NoShrink(true),
		)
	case 1:
		ui.Box().Label(l10n.T("无序列表空心圆点")).Role(ui.RoleNone).Style(
			s.Width(listBulletSize),
			s.Height(listBulletSize),
			s.Radius(999),
			s.BorderWidth(1.5),
			s.BorderStyle(s.Solid),
			s.BorderColor(listMarkerColor),
			s.Translate(0, 1),
			s.NoShrink(true),
		)
	case 2:
		ui.Box().Label(l10n.T("无序列表方块点")).Role(ui.RoleNone).Style(
			s.Width(listBulletSize-1),
			s.Height(listBulletSize-1),
			s.Radius(1.5),
			s.Background(listMarkerColor),
			s.Translate(0, 1),
			s.NoShrink(true),
		)
	default:
		ui.Box().Label(l10n.T("无序列表空心方块点")).Role(ui.RoleNone).Style(
			s.Width(listBulletSize-1),
			s.Height(listBulletSize-1),
			s.Radius(1.5),
			s.BorderWidth(1.5),
			s.BorderStyle(s.Solid),
			s.BorderColor(listMarkerColor),
			s.Translate(0, 1),
			s.NoShrink(true),
		)
	}
}

func orderedListLabel(num, depth int, marker byte) string {
	if marker == 0 {
		marker = '.'
	}
	var label string
	switch depth % 3 {
	case 0:
		label = strconv.Itoa(num)
	case 1:
		label = alphaListLabel(num)
	default:
		label = romanListLabel(num)
	}
	return label + string(marker)
}

func alphaListLabel(num int) string {
	if num < 1 {
		num = 1
	}
	var out []byte
	for num > 0 {
		num--
		out = append([]byte{byte('a' + num%26)}, out...)
		num /= 26
	}
	return string(out)
}

func romanListLabel(num int) string {
	if num < 1 {
		num = 1
	}
	values := [...]int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	symbols := [...]string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var out strings.Builder
	for i, value := range values {
		for num >= value {
			out.WriteString(symbols[i])
			num -= value
		}
	}
	return out.String()
}

func listTaskCheckboxView(th *markdown.Theme, firstLineH float32, checked bool) {
	listTaskCheckboxBox(th, firstLineH, checked, true)
}

func listTaskCheckboxBox(th *markdown.Theme, firstLineH float32, checked, withRole bool) {
	size := th.FontSize * 0.92
	ui.Row().Style(s.Height(firstLineH), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		styleAttr := s.Of(
			s.Width(size),
			s.Height(size),
			s.Radius(max(3, size/5)),
			s.NoShrink(true),
		)
		if checked {
			styleAttr = s.Of(styleAttr, s.Background(th.Checkbox))
		} else {
			styleAttr = s.Of(styleAttr, s.BorderWidth(1.5), s.BorderStyle(s.Solid), s.BorderColor(listMarkerColor))
		}
		cb := ui.Box().Style(styleAttr)
		if withRole {
			cb.Role(ui.RoleCheckBox).Checked(checked).ReadOnly(true)
		}
		if checked {
			cb.Draw(func(p *ui.Painter, r ui.Rect) {
				var path ui.Path
				path.MoveTo(r.X+r.W*0.25, r.Y+r.H*0.52)
				path.LineTo(r.X+r.W*0.43, r.Y+r.H*0.7)
				path.LineTo(r.X+r.W*0.76, r.Y+r.H*0.32)
				p.StrokePath(&path, max(1.5, r.W/9), s.RGB(255, 255, 255))
			})
		}
	})
}

func listItemBodyView(d *parser.Document, itemIdx, depth int, tight, inQuote bool, ctx *previewRenderCtx) {
	th := ctx.th
	ib := d.Block(itemIdx)
	childGap := th.FontSize * listLooseSpacing
	if tight {
		childGap = th.FontSize * th.ItemSpacing
	}

	first := true
	for c := itemIdx + 1; c < ib.Next; c = d.Block(c).Next {
		cb := d.Block(c)
		if cb.Kind == parser.Paragraph && d.LineCount(c) == 0 {
			continue
		}
		topPad := float32(0)
		if !first {
			topPad = childGap
		}
		first = false

		ui.Column().Style(s.Width(s.Fill), s.Padding(topPad, 0, 0, 0)).Children(func() {
			switch cb.Kind {
			case parser.List:
				listBlockView(d, c, depth+1, ctx)
			case parser.Table:
				childCtx := listChildRenderCtx(ctx, inQuote)
				gfmTableBlockView(d, c, &childCtx)
			case parser.Paragraph:
				if blk, ok := mdxmd.ExtractImageBlock(d, c); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink, ctx.onMediaLoad)
					return
				}
				if listInlineNeedsRichText(d, c) {
					childCtx := listChildRenderCtx(ctx, inQuote)
					richInlineBlockView(d, c, &childCtx)
					return
				}
				renderListChildMarkdown(d, c, inQuote, ctx)
			case parser.HTMLBlock:
				raw := d.Lines(c)
				if det, ok := mdxmd.ParseDetailsBlock(raw); ok {
					childCtx := listChildRenderCtx(ctx, inQuote)
					detailsBlockView(det, ctx.sourceLineAt(cb.Start), &childCtx)
					return
				}
				if tbl, ok := mdxmd.ParseHTMLTable(raw); ok {
					childCtx := listChildRenderCtx(ctx, inQuote)
					previewTableView(tbl, nil, &childCtx)
					return
				}
				if rawSVG, ok := mdxmd.ExtractSanitizedSVGBlock(raw); ok && svgBlockView(rawSVG) {
					return
				}
				if blk, ok := mdxmd.ExtractImageBlock(d, c); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink, ctx.onMediaLoad)
					return
				}
				renderListChildMarkdown(d, c, inQuote, ctx)
			case parser.Heading:
				if listInlineNeedsRichText(d, c) {
					childCtx := listChildRenderCtx(ctx, inQuote)
					richInlineBlockView(d, c, &childCtx)
					return
				}
				renderListChildMarkdown(d, c, inQuote, ctx)
			default:
				renderListChildMarkdown(d, c, inQuote, ctx)
			}
		})
	}
}

// listInlineNeedsRichText keeps document-wide footnotes resolved in list items.
func listInlineNeedsRichText(d *parser.Document, i int) bool {
	return mdxmd.HasRichInlineHTML(d, i) || slices.ContainsFunc(d.Inlines(i), func(in parser.Inline) bool {
		return in.Kind == parser.FootnoteRef
	})
}

func listChildRenderCtx(ctx *previewRenderCtx, inQuote bool) previewRenderCtx {
	childTheme := *ctx.th
	childTheme.LineHeight = listLineHeight
	if inQuote {
		childTheme.Text = ctx.th.QuoteText
	}
	childCtx := ctx.nestedDocument()
	childCtx.th = &childTheme
	return childCtx
}

func renderListChildMarkdown(d *parser.Document, blockIdx int, inQuote bool, ctx *previewRenderCtx) {
	childSrc := mdxmd.ExtractChildBlockMarkdown(d, blockIdx)
	if childSrc == "" {
		return
	}

	cb := d.Block(blockIdx)
	baseLine := ctx.sourceLineAt(cb.Start)

	childCtx := listChildRenderCtx(ctx, inQuote)
	childCtx.onChangeLang = func(sourceLine int, newLang string) bool {
		if sourceLine <= 0 {
			return false
		}
		return ctx.onChangeLang(baseLine+sourceLine-1, newLang)
	}
	nestedPreviewMarkdownView(childSrc, &childCtx)
}

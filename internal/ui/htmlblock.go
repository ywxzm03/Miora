package ui

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

func svgBlockView(rawSVG string) bool {
	svg, err := ui.ParseSVG([]byte(rawSVG))
	if err != nil {
		return false
	}
	w, h := svg.Size()
	imgStyle := s.Of(s.MaxWidth(s.Percent(100)), s.NoShrink(true))
	if w > 0 && h > 0 {
		imgStyle = s.Of(imgStyle, s.Width(w), s.Height(h))
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 0), s.Align(s.Center)).Children(func() {
		ui.Image(svg).Fit(ui.Contain).Label(l10n.T("SVG 图像")).Style(imgStyle)
	})
	return true
}

func detailsBlockView(det mdxmd.DetailsBlock, blockStartLine int, ctx *previewRenderCtx) {
	summary := det.Summary
	if summary == "" {
		summary = l10n.T("详细信息")
	}
	open := ui.NewSignal(det.Open)
	th := ctx.th

	ui.Column().
		Role(ui.RoleGroup).
		Label(summary).
		Style(
			s.Width(s.Fill),
			s.Background(appPalette.EditorBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
			s.Radius(appPalette.CardRadius),
			s.Overflow(s.Clip),
			s.Cursor(s.CursorDefault),
		).
		Children(func() {
			ui.Row().
				Role(ui.RoleDisclosure).
				Label(summary).
				Expanded(open).
				Focusable().
				FocusRing(false).
				Style(
					s.Width(s.Fill),
					s.Padding(5, 11),
					s.Gap(6),
					s.Align(s.Center),
					s.Cursor(s.CursorDefault),
					s.Hover(s.Background(appPalette.HoverBg)),
				).
				OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
				Children(func() {
					disclosureChevron(open, appPalette.TextSecondary)
					ui.Text(summary).Style(
						s.FontSize(th.FontSize*0.86),
						s.LineHeight(1.35),
						s.FontWeight(s.Weight(500)),
						s.TextColor(th.Strong),
						s.LetterSpacing(markdownLetterSpacing),
					).Unselectable()
				})

			ui.Show(open, func() {
				body := det.BodyMarkdown
				if strings.TrimSpace(body) == "" {
					return
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.NoShrink(true),
					s.Overflow(s.Clip),
					disclosurePanelMotion,
				).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(8, 12, 10, 12),
						s.BorderWidth(1, 0, 0, 0),
						s.BorderStyle(s.Solid),
						s.BorderColor(appPalette.BorderSubtle),
					).Children(func() {
						childSrc := mdxmd.NormalizePreviewMarkdown(body)
						bodyBaseLine := blockStartLine + det.BodyLineOffset
						childCtx := ctx.nestedDocument()
						childCtx.onChangeLang = func(sourceLine int, newLang string) bool {
							if sourceLine <= 0 {
								return false
							}
							return ctx.onChangeLang(bodyBaseLine+sourceLine-1, newLang)
						}
						nestedPreviewMarkdownView(childSrc, &childCtx)
					})
				})
			})
		})
}

func previewTableView(tbl mdxmd.HTMLTable, inlines [][]parser.Inline, ctx *previewRenderCtx) {
	cells, numRows, numCols := mdxmd.ResolveTableGrid(tbl)
	if len(cells) == 0 || numRows == 0 || numCols == 0 {
		return
	}

	c := ui.Current()
	th := ctx.th
	padX := th.FontSize * th.TableCellPadding[0]
	padY := th.FontSize * th.TableCellPadding[1]
	maxColW := th.FontSize * 20
	if inlines != nil {
		maxColW = th.FontSize * 24
	}

	type renderedCell struct {
		grid   mdxmd.GridCell
		pieces []richPiece
		single float32
		weight s.Weight
	}

	rendered := make([]renderedCell, len(cells))
	for i, gc := range cells {
		base := richStyle{
			size:  th.FontSize,
			color: th.Text,
		}
		if gc.Cell.Header {
			base.weight = th.StrongWeight
		}
		var pieces []richPiece
		if inlines != nil {
			pieces = buildRichPieces(inlines[i], base, ctx, "")
		} else {
			pieces = parseInlineCellPieces(gc.Cell.Content, base, ctx)
		}
		w, _ := measureRichPieces(c, pieces, th, base.weight, 0)
		rendered[i] = renderedCell{
			grid:   gc,
			pieces: pieces,
			single: w,
			weight: base.weight,
		}
	}

	// Pass 1: column widths from single-column cells, then expand for colspan > 1.
	colW := make([]float32, numCols)
	minColW := th.FontSize * 2.5
	for i := range colW {
		colW[i] = minColW
	}
	for _, rc := range rendered {
		if rc.grid.ColSpan == 1 {
			need := min(rc.single, maxColW) + 2*padX + 2
			colW[rc.grid.Col] = max(colW[rc.grid.Col], need)
		}
	}
	for _, rc := range rendered {
		if rc.grid.ColSpan <= 1 {
			continue
		}
		need := min(rc.single, maxColW*float32(rc.grid.ColSpan)) + 2*padX + 2
		var have float32
		for dc := 0; dc < rc.grid.ColSpan; dc++ {
			have += colW[rc.grid.Col+dc]
		}
		if need > have {
			extra := (need - have) / float32(rc.grid.ColSpan)
			for dc := 0; dc < rc.grid.ColSpan; dc++ {
				colW[rc.grid.Col+dc] += extra
			}
		}
	}

	colX := make([]float32, numCols+1)
	for i, w := range colW {
		colX[i+1] = colX[i] + float32(math.Ceil(float64(w)))
	}
	totalW := colX[numCols]

	// Pass 2: row heights from wrapped cell text at final spanned column widths.
	rowH := make([]float32, numRows)
	minRowH := float32(math.Ceil(float64(th.FontSize*th.LineHeight + 2*padY)))
	for i := range rowH {
		rowH[i] = minRowH
	}
	cellNeedH := make([]float32, len(rendered))
	for i, rc := range rendered {
		spanW := colX[rc.grid.Col+rc.grid.ColSpan] - colX[rc.grid.Col]
		innerW := max(float32(16), spanW-2*padX)
		_, h := measureRichPieces(c, rc.pieces, th, rc.weight, innerW)
		cellNeedH[i] = float32(math.Ceil(float64(h + 2*padY)))
		if rc.grid.RowSpan == 1 {
			rowH[rc.grid.Row] = max(rowH[rc.grid.Row], cellNeedH[i])
		}
	}
	for i, rc := range rendered {
		if rc.grid.RowSpan <= 1 {
			continue
		}
		var have float32
		for dr := 0; dr < rc.grid.RowSpan; dr++ {
			have += rowH[rc.grid.Row+dr]
		}
		if cellNeedH[i] > have {
			extra := float32(math.Ceil(float64((cellNeedH[i] - have) / float32(rc.grid.RowSpan))))
			for dr := 0; dr < rc.grid.RowSpan; dr++ {
				rowH[rc.grid.Row+dr] += extra
			}
		}
	}

	rowY := make([]float32, numRows+1)
	for i, h := range rowH {
		rowY[i+1] = rowY[i] + h
	}
	totalH := rowY[numRows]
	border := th.TableBorder
	verticalAlign := s.Center
	if inlines != nil {
		verticalAlign = s.Start
	}

	renderCell := func(rc renderedCell) {
		gc := rc.grid
		x := colX[gc.Col]
		y := rowY[gc.Row]
		w := colX[gc.Col+gc.ColSpan] - x
		h := rowY[gc.Row+gc.RowSpan] - y

		role := ui.RoleCell
		cellStyle := s.Of(
			s.Position(s.Absolute),
			s.Left(x),
			s.Top(0),
			s.Width(w),
			s.Height(h),
			s.Padding(padY, padX),
			s.Justify(verticalAlign),
		)
		if gc.Cell.Header {
			role = ui.RoleColumnHeader
			cellStyle = s.Of(cellStyle, s.Background(th.TableHeader))
		}

		cellRow, cellCol := gc.Row, gc.Col
		cellBox := ui.Column().Role(role).Style(cellStyle)
		cellBox.Draw(func(p *ui.Painter, b ui.Rect) {
			if cellRow > 0 {
				p.Fill(ui.Rect{X: b.X, Y: b.Y, W: b.W, H: 1}, border, 0)
			}
			if cellCol > 0 {
				p.Fill(ui.Rect{X: b.X, Y: b.Y, W: 1, H: b.H}, border, 0)
			}
		})
		cellBox.Children(func() {
			align := s.Start
			switch gc.Cell.Align {
			case mdxmd.HTMLAlignCenter:
				align = s.Center
			case mdxmd.HTMLAlignRight:
				align = s.End
			}
			textStyle := s.Of(
				s.Width(s.Fill),
				s.FontSize(th.FontSize),
				s.LineHeight(th.LineHeight),
				s.TextColor(th.Text),
				s.TextAlign(align),
				s.LetterSpacing(markdownLetterSpacing),
			)
			if gc.Cell.Header {
				textStyle = s.Of(textStyle, s.FontWeight(th.StrongWeight))
			}
			renderRichPieces(rc.pieces, textStyle, ctx)
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Overflow(s.ScrollX), s.Align(s.Start)).Children(func() {
		ui.Box().
			Role(ui.RoleTable).
			Style(
				s.Width(totalW),
				s.Height(totalH),
				s.BorderWidth(1),
				s.BorderStyle(s.Solid),
				s.BorderColor(border),
				s.Radius(appPalette.CardRadius),
				s.Overflow(s.Clip),
				s.NoShrink(true),
			).
			Children(func() {
				cellIndex := 0
				for row, height := range rowH {
					ui.Box().Role(ui.RoleRow).Style(
						s.Position(s.Absolute),
						s.Top(rowY[row]),
						s.Width(totalW),
						s.Height(height),
					).Children(func() {
						for cellIndex < len(rendered) && rendered[cellIndex].grid.Row == row {
							renderCell(rendered[cellIndex])
							cellIndex++
						}
					})
				}
			})
	})
}

// gfmTableBlockView uses the same text styles for measuring and drawing GFM cells.
func gfmTableBlockView(d *parser.Document, tableIdx int, ctx *previewRenderCtx) {
	tb := d.Block(tableIdx)
	var tbl mdxmd.HTMLTable
	var inlines [][]parser.Inline
	for r := tableIdx + 1; r < tb.Next; r = d.Block(r).Next {
		rb := d.Block(r)
		var row mdxmd.HTMLTableRow
		col := 0
		for c := r + 1; c < rb.Next; c = d.Block(c).Next {
			align := mdxmd.HTMLAlignDefault
			if col < len(tb.Align) {
				switch tb.Align[col] {
				case parser.AlignLeft:
					align = mdxmd.HTMLAlignLeft
				case parser.AlignCenter:
					align = mdxmd.HTMLAlignCenter
				case parser.AlignRight:
					align = mdxmd.HTMLAlignRight
				}
			}
			row.Cells = append(row.Cells, mdxmd.HTMLTableCell{
				Header:  rb.Header,
				Align:   align,
				ColSpan: 1,
				RowSpan: 1,
			})
			// Keep resolved links and footnotes from the parent document.
			inlines = append(inlines, d.Inlines(c))
			col++
		}
		if len(row.Cells) > 0 {
			tbl.Rows = append(tbl.Rows, row)
		}
	}
	previewTableView(tbl, inlines, ctx)
}

func parseInlineCellPieces(content string, base richStyle, ctx *previewRenderCtx) []richPiece {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil
	}
	// HTML treats raw newlines inside <td>/<th> as spaces (explicit breaks use <br>);
	// collapsing them prevents CommonMark HTML block type-7 from swallowing multi-line inline tags.
	singleLine := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(trimmed)
	src := mdxmd.NormalizePreviewMarkdown(singleLine)
	src = mdxmd.LinkInheritedFootnotes(src, ctx.footnoteNumber)
	if ctx.refDefs != "" && strings.Contains(src, "[") {
		src += "\n\n" + ctx.refDefs
	}
	doc := parser.New(mdxmd.PreviewExtensions)
	doc.Set(src)

	var pieces []richPiece
	first := true
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Paragraph && b.Kind != parser.Heading {
			continue
		}
		if !first {
			pieces = append(pieces, richPiece{spans: []ui.Span{{Text: "\n"}}})
		}
		first = false
		pieces = append(pieces, buildRichPieces(doc.Inlines(i), base, ctx, src)...)
	}
	if len(pieces) == 0 {
		pieces = []richPiece{{spans: []ui.Span{{Text: trimmed}}}}
	}
	return pieces
}

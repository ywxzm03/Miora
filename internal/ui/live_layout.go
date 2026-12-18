package ui

import (
	"slices"
	"sort"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/l10n"
	markdownview "github.com/ywxzm03/Miora/internal/markdownview"
)

type liveLineLayout struct {
	styles []editor.LineStyle
	index  []int // Index in styles plus one, or zero for an unstyled line.
}

func (l *liveLineLayout) reset(lines int) {
	l.styles = l.styles[:0]
	l.index = slices.Grow(l.index[:0], lines)[:lines]
	clear(l.index)
}

func (l *liveLineLayout) add(style editor.LineStyle) {
	l.styles = append(l.styles, style)
	l.index[style.Line] = len(l.styles)
}

func (l *liveLineLayout) at(line int) *editor.LineStyle {
	if l.index[line] == 0 {
		l.add(editor.LineStyle{Line: line})
	}
	return &l.styles[l.index[line]-1]
}

func liveHeading(th *markdownview.Theme, line, level int) editor.LineStyle {
	style := th.Headings[level-1]
	return editor.LineStyle{
		Line:       line,
		Font:       editor.Font{Size: th.FontSize * style.Size, Weight: int(style.Weight)},
		LineHeight: th.LineHeight,
		Navigation: editor.LineNavigation{Group: level},
	}
}

func (l *liveReader) layoutReplacements(snap editor.Snapshot, cell liveRange) []editor.Replacement {
	clear(l.replacements)
	replacements := l.replacements[:0]
	for _, mark := range l.projection.markers {
		if mark.image && l.isEditingImageLine(snap.LineOf(mark.Start)) {
			continue
		}
		rep := editor.Replacement{
			Start: mark.Start, End: mark.End, Text: mark.Text,
			CaretAfter: mark.CaretAfter, ClickAfter: mark.ClickAfter,
		}
		if mark.task != parser.NoTask {
			rep = l.taskListReplacement(rep, mark.task, mark.taskOffset)
		} else if mark.definition {
			rep = l.definitionListReplacement(rep)
		} else if mark.footnote != "" {
			rep = l.footnoteLabelReplacement(rep, mark.footnote)
		} else if mark.ordered {
			rep = l.orderedListReplacement(rep, mark.dragLine, mark.displayLabel)
		} else if mark.unordered {
			rep = l.unorderedListReplacement(rep, mark.dragLine, mark.depth)
		}
		if mark.formula != "" {
			color := l.textColor(snap.LineOf(mark.Start), l.ctx.th.Text)
			if obj, ok := inlineMathObject(l.ctx.math, color, mark.formula, l.st.Font.Size); ok {
				rep.Width = obj.Width
				rep.Content = func(el ui.Element, _ editor.Replacement) {
					el.Draw(func(p *ui.Painter, r ui.Rect) {
						height := obj.Height + obj.Depth
						r.Y += (r.H - height) / 2
						r.H = height
						obj.Draw(p, r)
					})
				}
			}
		}
		replacements = append(replacements, rep)
	}
	return l.tableReplacements(replacements, cell)
}

func (l *liveReader) layoutLineStyles(snap editor.Snapshot, line, pendingFrom, pendingTo int, replacements []editor.Replacement) ([]editor.LineStyle, []editor.Replacement) {
	l.lineLayout.reset(snap.LineCount())
	for _, heading := range l.projection.headings {
		style := liveHeading(l.ctx.th, heading.line, heading.level)
		style.Navigation.TextStart = heading.textStart
		l.lineLayout.add(style)
	}
	for _, row := range l.grid {
		font := editor.Font{Size: l.ctx.th.FontSize}
		if row.header {
			font.Weight = int(l.ctx.th.StrongWeight)
		}
		l.lineLayout.add(editor.LineStyle{
			Line:                   row.line,
			Font:                   font,
			LineHeight:             row.height / l.ctx.th.FontSize,
			NoWrap:                 true,
			NoCompositionUnderline: true,
		})
	}
	for _, termLine := range l.projection.defTermLines {
		style := l.lineLayout.at(termLine)
		style.Font = editor.Font{Size: l.ctx.th.FontSize, Weight: int(l.ctx.th.StrongWeight)}
		style.LineHeight = l.ctx.th.LineHeight
	}
	for _, hiddenLine := range l.projection.hiddenLines {
		if hiddenLine == line {
			continue
		}
		if hiddenLine+1 < snap.LineCount() {
			replacements = append(replacements, editor.Replacement{
				Start: snap.LineStart(hiddenLine),
				End:   snap.LineStart(hiddenLine + 1),
			})
		} else {
			replacements = append(replacements, editor.Replacement{
				Start: snap.LineStart(hiddenLine),
				End:   snap.LineEnd(hiddenLine),
			})
		}
		style := l.lineLayout.at(hiddenLine)
		style.LineHeight = liveCollapsedLineHeight
		style.Navigation.Skip = true
	}
	quoteInset := liveQuoteInset(l.ctx.th)
	for quoteIndex, quoteLine := range l.projection.quoteLines {
		style := l.lineLayout.at(quoteLine)
		style.Color = l.ctx.th.QuoteText
		depth := l.projection.quoteDepths[quoteIndex]
		style.Inset = quoteInset * float32(depth)
	}
	listIndent := l.ctx.th.FontSize * l.ctx.th.ListIndent
	for _, item := range l.projection.listIndents {
		style := l.lineLayout.at(item.line)
		style.Inset += listIndent * float32(item.depth)
	}
	for index, row := range l.grid {
		header := l.grid[index-row.index]
		if header.maxScrollX() >= 1 {
			style := l.lineLayout.at(row.line)
			style.ClipLeft, style.ClipWidth = style.Inset, header.viewport
			style.Inset -= header.scrollX
		}
	}
	blankLines := l.projection.blankLines
	quoteLines := l.projection.quoteLines
	insertFirst, insertLast := liveBlockInsertLines(snap, l.blockInsert)
	compactImageGaps := l.compactImageGapLines(snap)
	l.previousStyles = l.st.AppendLineStyles(l.previousStyles[:0])
	previousStyles := l.previousStyles
	isEditableBlank := func(style editor.LineStyle) bool {
		return style.LineHeight == l.st.LineHeight && !style.Navigation.Skip
	}
	inPending := func(line int) bool {
		return pendingFrom >= 0 && pendingFrom <= line && line <= pendingTo
	}
	l.blankSeparators = l.blankSeparators[:0]
	gapEnd := 0
	separatorHeight := liveBlankLineHeight
	beforeBlock := false
	leadingBlockGap := false
	blockGapHeight := float32(0)
	for i, blankLine := range blankLines {
		if i == gapEnd {
			gapEnd = i + 1
			for gapEnd < len(blankLines) && blankLines[gapEnd] == blankLines[gapEnd-1]+1 {
				gapEnd++
			}
			blockGapHeight = 0
			last := blankLines[gapEnd-1]
			separatorHeight = liveBlankLineHeight
			quote := sort.SearchInts(quoteLines, blankLine-1)
			if quote+1 < len(quoteLines) && quoteLines[quote] == blankLine-1 && quoteLines[quote+1] == last+1 {
				separatorHeight = liveQuoteGapHeight
			}
			row := l.tableRowAt(last + 1)
			beforeTable := row >= 0 && l.grid[row].header
			beforeImage := l.imageStartsAt(snap, last+1)
			beforeBlock = beforeTable || beforeImage
			leadingBlockGap = blankLine == 0 && beforeBlock
			if beforeBlock && l.projection.contentLines.contains(blankLine) {
				// 块前跳过的分隔行共享一段间距，正文和正在编辑的空行保留原高度
				skipped := 0
				for n := blankLine; n <= last; n++ {
					if (n == line && !leadingBlockGap) || inPending(n) {
						continue
					}
					at := sort.Search(len(previousStyles), func(i int) bool { return previousStyles[i].Line >= n })
					if at < len(previousStyles) && previousStyles[at].Line == n && isEditableBlank(previousStyles[at]) {
						continue
					}
					skipped++
				}
				height := liveCollapsedLineHeight
				blockGapHeight = height / float32(max(1, skipped))
			}
		}
		compactImageGap := compactImageGaps[blankLine]
		deleteGap := l.blockDeleteLanding.gapAt(blankLine)
		if compactImageGap || blankLine == insertFirst || blankLine == insertLast || deleteGap > 0 && blankLine != line {
			style := l.lineLayout.at(blankLine)
			style.Navigation.Skip = true
			style.LineHeight = 1 / l.st.Font.Size
			if compactImageGap {
				style.LineHeight = liveCollapsedLineHeight
			} else if deleteGap > 0 {
				style.LineHeight = deleteGap
			}
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		for len(previousStyles) > 0 && previousStyles[0].Line < blankLine {
			previousStyles = previousStyles[1:]
		}
		previous := len(previousStyles) > 0 && previousStyles[0].Line == blankLine
		// 已经可编辑的空行在上方输入正文后依旧是普通空行
		keepEditable := previous && isEditableBlank(previousStyles[0]) || inPending(blankLine)
		style := l.lineLayout.at(blankLine)
		if keepEditable {
			style.Navigation.Skip = false
			style.LineHeight = l.st.LineHeight
			continue
		}
		if blankLine == line && !leadingBlockGap {
			continue
		}
		if blankLine != line && l.tableEndsAt(blankLine-1) {
			// Markdown 分隔行只保留最小间距，正文光标贴近表格
			style.Navigation.Skip = true
			style.LineHeight = 1 / l.st.Font.Size
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		style.Navigation.Skip = l.projection.contentLines.contains(blankLine) && !keepEditable
		style.LineHeight = l.st.LineHeight
		if leadingBlockGap && blankLine > 0 && blankLine != line && previous && previousStyles[0].Navigation.Skip {
			// 清空块前的正文时，原来的分隔行仍保持紧凑
			style.Navigation.Skip = true
			style.LineHeight = previousStyles[0].LineHeight
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		if !style.Navigation.Skip {
			continue
		}
		l.blankSeparators = append(l.blankSeparators, blankLine)
		if blockGapHeight > 0 {
			style.LineHeight = blockGapHeight
			continue
		}
		lastInGap := i+1 == gapEnd
		// An existing full-height blank keeps its height when typing makes it a separator.
		wasFullHeight := previous && previousStyles[0].LineHeight == l.st.LineHeight
		if lastInGap && !wasFullHeight {
			style.LineHeight = separatorHeight
		}
	}
	return l.lineLayout.styles, replacements
}

func (l *liveReader) layoutBlocks(snap editor.Snapshot, line int, styles []editor.LineStyle, replacements []editor.Replacement) ([]editor.LineStyle, []editor.Replacement, []editor.Block, int) {
	quoteInset := liveQuoteInset(l.ctx.th)
	clear(l.blocks)
	blocks := l.blocks[:0]
	blockLine := -1
	for _, block := range l.projection.blocks {
		startLine, lastLine := snap.LineOf(block.start), snap.LineOf(block.end)
		if len(block.images.Items) > 0 && l.isEditingImageLine(startLine) && startLine == lastLine {
			continue
		}
		if code, ok := l.codeAtLine(startLine); ok && block.kind == parser.CodeBlock {
			styles, replacements, blocks = l.layoutCodeBlock(snap, code, styles, replacements, blocks)
			continue
		}
		first, after := snap.LineStart(startLine), snap.LineStart(lastLine+1)
		if len(block.images.Items) > 0 && lastLine == snap.LineCount()-1 {
			// 文末没有换行时，编辑器会保留图片源码的最后一行
			styles = append(styles, editor.LineStyle{Line: lastLine, LineHeight: 1 / l.st.Font.Size})
		}
		interactive := len(block.images.Items) > 0 ||
			block.kind == parser.MathBlock ||
			block.kind == parser.HTMLBlock ||
			block.kind == parser.Frontmatter ||
			block.kind == parser.CodeBlock ||
			block.kind == parser.ThematicBreak
		view := editor.Block{Line: startLine, Height: 30, Label: l10n.T("渲染内容"), Interactive: interactive}
		if startLine <= line && line <= lastLine {
			blockLine = line
		}
		replacements = append(replacements, editor.Replacement{Start: first, End: max(after, block.end)})
		view.Content = func(el ui.Element, _ editor.Block) {
			el.Style(s.Width(s.Fill))
			if interactive && len(block.images.Items) == 0 {
				el.Focusable().FocusRing(false)
			}
			var quotePad float32
			if quote, quoted := l.projection.quoteAt(startLine); quoted {
				quotePad = quoteInset * float32(quote.depth)
				el.Style(s.PaddingLeft(quotePad))
			}
			if block.supportsBottomSelect() && l.blockSelectionGen != nil {
				gen := l.blockSelectionGen
				radius := l.ctx.th.CodeBlockRadius
				if block.isHTMLTable() {
					radius = liveTableRadius
				} else if block.kind == parser.MathBlock {
					radius = appPalette.CardRadius
				}
				ui.Watch(gen.Get, func(_, _ uint64) { el.Repaint() })
				el.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
					if selected, ok := l.activeBlockSelection(l.st.Buffer.Snapshot()); ok && selected.kind == liveSelectBlock && selected.blockStart == block.start {
						frame := bounds
						frame.X += quotePad
						frame.W = max(0, frame.W-quotePad)
						p.Border(frame, l.ctx.th.Link, 2, radius)
					}
				})
			}
			el.Children(func() {
				l.renderBlock(block)
			})
		}
		blocks = append(blocks, view)
	}

	blocks = l.addTableMargins(snap, blocks)
	blocks = l.blockDeleteLanding.addSpace(blocks)
	l.lineLayout.styles = styles
	return styles, replacements, blocks, blockLine
}

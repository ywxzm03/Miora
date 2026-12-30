package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/l10n"
	markdownview "github.com/ywxzm03/Miora/internal/markdownview"
	"github.com/ywxzm03/Miora/internal/settings"
)

type liveLineLayout struct {
	base   int
	styles []editor.LineStyle
	index  []int // Index in styles plus one, or zero for an unstyled line.
}

func (l *liveLineLayout) reset(base, lines, estimated int) {
	l.base = base
	l.styles = slices.Grow(l.styles[:0], estimated)
	l.index = slices.Grow(l.index[:0], lines)[:lines]
	clear(l.index)
}

func (l *liveLineLayout) add(style editor.LineStyle) {
	l.styles = append(l.styles, style)
	if idx := style.Line - l.base; idx >= 0 && idx < len(l.index) {
		l.index[idx] = len(l.styles)
	}
}

func (l *liveLineLayout) at(line int) *editor.LineStyle {
	idx := line - l.base
	if idx < 0 || idx >= len(l.index) {
		l.styles = append(l.styles, editor.LineStyle{Line: line})
		return &l.styles[len(l.styles)-1]
	}
	if l.index[idx] == 0 {
		l.add(editor.LineStyle{Line: line})
	}
	return &l.styles[l.index[idx]-1]
}

const (
	liveHeadingTargetHeight float32 = 2.5
	liveHeadingWrapHeight   float32 = 1.32
)

func liveHeading(th *markdownview.Theme, line, level int) editor.LineStyle {
	style := th.Headings[level-1]
	size := th.FontSize * style.Size
	scale := th.LineHeight / settings.DefaultLineHeight
	wrapHeight := max(float32(1.2), liveHeadingWrapHeight*scale)
	targetHeight := max(wrapHeight, liveHeadingTargetHeight*scale)
	extra := size * (targetHeight - wrapHeight)
	padTop := extra * 0.55
	if line == 0 {
		padTop = 0
	}
	return editor.LineStyle{
		Line:       line,
		Font:       editor.Font{Size: size, Weight: int(style.Weight)},
		LineHeight: wrapHeight,
		PadTop:     padTop,
		PadBottom:  extra * 0.45,
		Navigation: editor.LineNavigation{Group: level},
	}
}

func (l *liveReader) lineFontSize(line int) float32 {
	headings := l.projection.headings
	i := sort.Search(len(headings), func(i int) bool { return headings[i].line >= line })
	if i < len(headings) && headings[i].line == line {
		return l.ctx.th.FontSize * l.ctx.th.Headings[headings[i].level-1].Size
	}
	return l.st.Font.Size
}

func (l *liveReader) renderedBlockEndsAt(snap editor.Snapshot, line int) bool {
	if line < 0 || line >= snap.LineCount() {
		return false
	}
	blocks := l.projection.blocks
	end := snap.LineEnd(line)
	i := sort.Search(len(blocks), func(i int) bool { return blocks[i].end >= end })
	return i < len(blocks) && snap.LineOf(blocks[i].end) == line
}

func (l *liveReader) liveBlockAtLine(snap editor.Snapshot, line int) (liveBlock, bool) {
	if line < 0 || line >= snap.LineCount() {
		return liveBlock{}, false
	}
	start := snap.LineStart(line)
	blocks := l.projection.blocks
	i := sort.Search(len(blocks), func(i int) bool { return blocks[i].start >= start })
	if i < len(blocks) && snap.LineOf(blocks[i].start) == line {
		return blocks[i], true
	}
	return liveBlock{}, false
}

func (l *liveReader) blockContentKey(snap editor.Snapshot, block liveBlock, quotePad float32) string {
	th := l.ctx.th
	if len(block.images.Items) > 0 {
		width := l.imageContentWidth(block)
		return fmt.Sprintf("img:%.1f:%.1f:%t:%s:%s", quotePad, width, l.st.ReadOnly, l.ctx.baseDir, block.text)
	}
	if block.kind == parser.MathBlock {
		autoOpen := l.autoEditMath.active && l.autoEditMath.version == snap.Version() && l.autoEditMath.start == block.start
		return fmt.Sprintf("math:%.1f:%t:%t:%.2f:%s", quotePad, l.st.ReadOnly, autoOpen, th.FontSize, block.text)
	}
	if block.kind == parser.CodeBlock {
		if _, ok := extractMermaidBlockSource(block.text); ok {
			return fmt.Sprintf("mermaid:%.1f:%t:%.2f:%s", quotePad, l.st.ReadOnly, th.FontSize, block.text)
		}
	}
	refs := ""
	if l.ctx.refDefs != "" && strings.Contains(block.text, "[") {
		refs = l.ctx.refDefs
	}
	return fmt.Sprintf("blk:%d:%.1f:%s:%.2f:%.2f:%s:%s:%s", block.kind, quotePad, th.Font, th.FontSize, th.LineHeight, l.ctx.baseDir, refs, block.text)
}

func (l *liveReader) emitMarkerReplacements(snap editor.Snapshot, yield func(editor.Replacement)) {
	p := &l.projection
	for _, mark := range p.markers {
		if mark.has(markerImage) && l.isEditingImageLine(snap.LineOf(mark.Start)) {
			continue
		}
		ex := p.extraOf(mark)
		if mark.has(markerHasAlert) && ex != nil && ex.alert != parser.NoAlert && snap.LineOf(mark.Start) == l.line {
			continue
		}
		rep := editor.Replacement{
			Start: mark.Start, End: mark.End, Space: mark.has(markerSpace),
			CaretAfter: mark.has(markerCaretAfter), ClickAfter: mark.has(markerClickAfter),
		}
		if ex != nil {
			rep.Text = ex.text
			if mark.has(markerTask) && ex.task != parser.NoTask {
				rep = l.taskListReplacement(rep, ex.task, ex.taskOffset)
			} else if mark.has(markerDefinition) {
				rep = l.definitionListReplacement(rep)
			} else if mark.has(markerHasFootnote) && ex.footnote != "" {
				rep = l.footnoteLabelReplacement(rep, ex.footnote)
			} else if mark.has(markerHasAlert) && ex.alert != parser.NoAlert {
				rep.Color = l.ctx.th.Alerts[ex.alert-1]
			} else if mark.has(markerOrdered) {
				rep = l.orderedListReplacement(rep, ex.dragLine, ex.displayLabel)
			} else if mark.has(markerUnordered) {
				rep = l.unorderedListReplacement(rep, ex.dragLine, ex.depth)
			}
			if mark.has(markerHasFormula) && ex.formula != "" {
				markLine := snap.LineOf(mark.Start)
				color := l.textColor(markLine, l.ctx.th.Text)
				size := l.lineFontSize(markLine)
				if obj, ok := inlineMathObject(l.ctx.math, color, ex.formula, size); ok {
					rep.Width = obj.Width
					rep.ContentKey = fmt.Sprintf("math:%s:%v:%.2f", ex.formula, color, size)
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
		} else if mark.has(markerDefinition) {
			rep = l.definitionListReplacement(rep)
		}
		yield(rep)
	}
}

func (l *liveReader) layoutLineStyles(snap editor.Snapshot, line, pendingFrom, pendingTo int, replacements []editor.Replacement) ([]editor.LineStyle, []editor.Replacement) {
	estimated := len(l.projection.headings) + len(l.grid) + len(l.projection.defTermLines) +
		len(l.projection.hiddenLines) + len(l.projection.quoteLines) + len(l.projection.listIndents) +
		len(l.projection.blankLines)
	baseLine, spanLines := 0, snap.LineCount()
	if l.projection.windowed {
		baseLine = l.projection.winFirst
		spanLines = max(1, l.projection.winLast-l.projection.winFirst+1)
	}
	l.lineLayout.reset(baseLine, spanLines, estimated)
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
	isPrevEditableBlank := func(ln int) bool {
		style, ok := l.st.LineStyleAt(ln)
		return ok && style.LineHeight == l.st.LineHeight && !style.Navigation.Skip
	}
	inPending := func(ln int) bool {
		return pendingFrom >= 0 && pendingFrom <= ln && ln <= pendingTo
	}
	// 只有引用标记的段间空行保留普通段距；刚换行或正在编辑的空引用行保持完整行高
	for _, gap := range l.projection.quoteGapLines {
		keepEditable := inPending(gap) || isPrevEditableBlank(gap)
		if !keepEditable && gap == line {
			if prefix, _, _, ok := quoteLinePrefix(snap.Line(gap)); ok && prefix[len(prefix)-1] != '>' {
				keepEditable = true
			}
		}
		style := l.lineLayout.at(gap)
		if keepEditable {
			style.LineHeight = l.st.LineHeight
		} else {
			style.LineHeight = liveBlankLineHeight
			style.Navigation.Skip = true
		}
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
	l.blankSeparators = l.blankSeparators[:0]
	gapEnd := 0
	separatorHeight := liveBlankLineHeight
	beforeBlock := false
	leadingBlockGap := false
	blockGapHeight := float32(0)
	compactListGap := false
	editableListGapLine := -1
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
			afterQuote := quote < len(quoteLines) && quoteLines[quote] == blankLine-1
			if afterQuote {
				quote++
			}
			beforeQuote := quote < len(quoteLines) && quoteLines[quote] == last+1
			if afterQuote && beforeQuote {
				separatorHeight = liveQuoteGapHeight
			}
			row := l.tableRowAt(last + 1)
			beforeTable := row >= 0 && l.grid[row].header
			beforeImage := l.imageStartsAt(snap, last+1) && (blankLine == 0 || !l.renderedBlockEndsAt(snap, blankLine-1))
			beforeBlock = beforeTable || beforeImage
			leadingBlockGap = blankLine == 0 && beforeBlock
			compactListGap = false
			if last > blankLine && l.projection.contentLines.contains(blankLine) &&
				!beforeBlock && !afterQuote && !beforeQuote && !l.tableEndsAt(blankLine-1) {
				// 引用与表格已排除，此处只有嵌套列表项带缩进
				prevIdx := blankLine - 1 - l.lineLayout.base
				if prevIdx >= 0 && prevIdx < len(l.lineLayout.index) {
					if index := l.lineLayout.index[prevIdx]; index > 0 && l.lineLayout.styles[index-1].Inset > 0 {
						_, beforeRenderedBlock := l.liveBlockAtLine(snap, last+1)
						compactListGap = !beforeRenderedBlock
					}
				}
			}
			if compactListGap {
				// 第二个源空行可编辑，输入时前面仍有 Markdown 分隔行
				editableListGapLine = blankLine + 1
				if blankLine <= line && line <= last {
					editableListGapLine = line
				}
				// 用户刚输入或已经展开的空行提供间距，不再添加默认空行
				if pendingFrom <= last && pendingTo >= blankLine {
					editableListGapLine = -1
				}
				for n := blankLine; n <= last; n++ {
					if isPrevEditableBlank(n) {
						editableListGapLine = -1
						break
					}
				}
			}
			if beforeBlock && l.projection.contentLines.contains(blankLine) {
				// 块前跳过的分隔行共享一段间距，正文和正在编辑的空行保留原高度
				skipped := 0
				for n := blankLine; n <= last; n++ {
					if (n == line && !leadingBlockGap) || inPending(n) || isPrevEditableBlank(n) {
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
		// 已经可编辑的空行在上方输入正文后依旧是普通空行
		prevStyle, previous := l.st.LineStyleAt(blankLine)
		keepEditable := (previous && prevStyle.LineHeight == l.st.LineHeight && !prevStyle.Navigation.Skip) || inPending(blankLine)
		style := l.lineLayout.at(blankLine)
		if keepEditable {
			style.Navigation.Skip = false
			style.LineHeight = l.st.LineHeight
			continue
		}
		if blankLine == line && !leadingBlockGap {
			continue
		}
		if compactListGap {
			if blankLine != editableListGapLine {
				style.Navigation.Skip = true
				style.LineHeight = liveCollapsedLineHeight
				l.blankSeparators = append(l.blankSeparators, blankLine)
			}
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
		if previous && prevStyle.Navigation.Skip {
			height := prevStyle.LineHeight
			beforeLeadingBlock := leadingBlockGap && blankLine > 0 && blankLine != line
			atDocumentEnd := blankLine > l.projection.contentLines.last && height > 0 && height < l.st.LineHeight
			if beforeLeadingBlock || atDocumentEnd {
				// 清空正文时保留原分隔行的高度，避免光标随空行展开而偏移
				style.Navigation.Skip = true
				style.LineHeight = height
				l.blankSeparators = append(l.blankSeparators, blankLine)
				continue
			}
		}
		if !style.Navigation.Skip {
			continue
		}
		if blockGapHeight > 0 {
			style.LineHeight = blockGapHeight
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		lastInGap := i+1 == gapEnd
		quoteExit := l.quoteExitVersion == snap.Version() && blankLine == l.quoteExitLine
		if lastInGap {
			style.LineHeight = separatorHeight
		} else if !quoteExit &&
			(!previous || (prevStyle.Navigation.Skip &&
				prevStyle.LineHeight > 0 && prevStyle.LineHeight < l.st.LineHeight)) {
			nextLine := blankLines[i+1]
			nextForcedSkip := compactImageGaps[nextLine] || nextLine == insertFirst || nextLine == insertLast ||
				(l.blockDeleteLanding.gapAt(nextLine) > 0 && nextLine != line)
			if !nextForcedSkip {
				nextEditable := (nextLine == line && !leadingBlockGap) || inPending(nextLine) || isPrevEditableBlank(nextLine)
				if nextEditable {
					if previous {
						style.LineHeight = prevStyle.LineHeight
					} else {
						style.LineHeight = separatorHeight
					}
				}
			}
		}
		// 段落间可见的整行空白使用默认行高，并参与光标导航
		if style.LineHeight == l.st.LineHeight && !quoteExit {
			style.LineHeight = 0
			style.Navigation.Skip = false
		} else {
			l.blankSeparators = append(l.blankSeparators, blankLine)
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
		var quotePad float32
		if quote, quoted := l.projection.quoteAt(startLine); quoted {
			quotePad = quoteInset * float32(quote.depth)
		}
		view := editor.Block{
			Line: startLine, Height: 30, Label: l10n.T("渲染内容"),
			Interactive: interactive,
			ContentKey:  l.blockContentKey(snap, block, quotePad),
		}
		if startLine <= line && line <= lastLine {
			blockLine = line
		}
		replacements = append(replacements, editor.Replacement{Start: first, End: max(after, block.end)})
		view.Content = func(el ui.Element, current editor.Block) {
			el.Style(s.Width(s.Fill))
			if interactive && len(block.images.Items) == 0 {
				el.Focusable().FocusRing(false)
			}
			if quotePad > 0 {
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
					curSnap := l.st.Buffer.Snapshot()
					curLine := current.CurrentLine()
					if curLine < 0 || curLine >= curSnap.LineCount() {
						return
					}
					if selected, ok := l.activeBlockSelection(curSnap); ok && selected.kind == liveSelectBlock && selected.blockStart == curSnap.LineStart(curLine) {
						frame := bounds
						frame.X += quotePad
						frame.W = max(0, frame.W-quotePad)
						p.Border(frame, l.ctx.th.Link, 2, radius)
					}
				})
			}
			if block.isHTMLTable() {
				el.PopoverMenu(func(m *ui.Menu) {
					stylePopoverMenu(m)
					m.Item(l10n.T("复制表格")).OnClick(func() {
						curSnap := l.st.Buffer.Snapshot()
						curLine := current.CurrentLine()
						if curLine < 0 || curLine >= curSnap.LineCount() {
							return
						}
						if curBlock, ok := l.liveBlockAtLine(curSnap, curLine); ok && curBlock.isHTMLTable() {
							startLine := curSnap.LineOf(curBlock.start)
							lastLine := curSnap.LineOf(curBlock.end)
							src := curSnap.Slice(curSnap.LineStart(startLine), curSnap.LineEnd(lastLine))
							c := ui.Current()
							c.Clipboard().SetText(src)
							c.Toast(l10n.T("已复制表格"))
							if l.focusEditor != nil {
								l.focusEditor()
							}
						}
					})
				})
			}
			el.Children(func() {
				l.renderBlock(block, current)
			})
		}
		blocks = append(blocks, view)
	}

	blocks = l.addTableMargins(snap, blocks)
	blocks = l.blockDeleteLanding.addSpace(blocks)
	l.lineLayout.styles = styles
	return styles, replacements, blocks, blockLine
}

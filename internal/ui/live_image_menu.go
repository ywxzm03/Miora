package ui

import (
	"bytes"
	"image/png"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

func (l *liveReader) renderLiveImages(block liveBlock, current editor.Block) {
	width := l.imageContentWidth(block)
	index := 0
	imageBlockLayout(block.images, func(item mdxmd.ImageItem) {
		itemIndex := index
		index++
		source := liveRange{item.Start, item.End}
		if len(block.images.Items) == 1 {
			source = block.liveRange
		}
		loadImageItem(l.ctx.images, l.ctx.baseDir, item, l.ctx.onMediaLoad, func(result imageLoadResult, retry func()) {
			styles := l.imageZoomStyles(block.start, itemIndex, item, width, result)
			styles.wrapper = append(l.imageAlignPose(block, itemIndex), styles.wrapper...)
			l.liveImageItem(item, source, width, result, retry, func(title string, src ui.ImageSource) {
				gen := l.shortcutSettings().General
				openLiveImageWindowWithTheme(title, src, windowAppearance{mode: gen.Theme, font: gen.FontFamily})
			}, styles,
				current, itemIndex, itemIndex == 0, itemIndex == len(block.images.Items)-1)
		})
	})
}

func (l *liveReader) imageBlockAt(snap editor.Snapshot, at int) (liveBlock, bool) {
	if l.isEditingImageLine(snap.LineOf(at)) {
		return liveBlock{}, false
	}
	for _, block := range l.projection.blocks {
		if len(block.images.Items) > 0 && at <= block.end && at >= snap.LineStart(snap.LineOf(block.start)) {
			return block, true
		}
	}
	return liveBlock{}, false
}

// imageSelectionOffset keeps the caret inside the hidden source at the selected image's end.
func (l *liveReader) imageSelectionOffset(snap editor.Snapshot, at int) (int, bool) {
	block, found := l.imageBlockAt(snap, at)
	if !found {
		return at, false
	}
	_, item, ok := imageItemAt(block.images, at)
	if !ok {
		return at, false
	}
	if !block.imageOnly && (at < item.Start || at > item.End) {
		return at, false
	}
	return item.End, true
}

func imageItemAt(block mdxmd.ImageBlock, at int) (int, mdxmd.ImageItem, bool) {
	index := -1
	for i, item := range block.Items {
		if item.End <= item.Start {
			continue
		}
		index = i
		if at <= item.End {
			return i, item, true
		}
	}
	if index < 0 {
		return 0, mdxmd.ImageItem{}, false
	}
	return index, block.Items[index], true
}

func (l *liveReader) imageInput(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown || ev.Mods != 0 ||
		!l.ready || l.st.Buffer.Version() != l.version {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || len(l.st.Selections()) != 1 {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	if ev.Key == ui.KeyEnter {
		if end, ok := l.selectedImageEnd(snap); ok {
			return l.enterBelowSelectedImage(snap, end)
		}
		return false
	}
	switch ev.Key {
	case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyBackspace, ui.KeyDelete:
	default:
		return false
	}
	block, found := l.imageBlockAt(snap, sel.Head)
	if !found {
		return l.keepHTMLBlockSeparator(snap, sel.Head, ev.Key)
	}
	if ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete {
		_, item, ok := imageItemAt(block.images, sel.Head)
		if !ok || sel.Head < item.Start || sel.Head > item.End {
			return false
		}
		if ev.Key == ui.KeyBackspace && sel.Head == item.Start {
			return l.keepHTMLBlockSeparator(snap, sel.Head, ev.Key)
		}
		return l.removeImage(item, block.images, snap.Version())
	}
	for index, item := range block.images.Items {
		if item.End <= item.Start || item.End != sel.Head {
			continue
		}
		switch ev.Key {
		case ui.KeyLeft, ui.KeyRight:
			l.moveFromImage(snap, block, index, ev.Key == ui.KeyRight)
			return true
		case ui.KeyUp, ui.KeyDown:
			l.moveImageVertical(snap, block, ev.Key == ui.KeyDown)
			return true
		}
	}
	return false
}

func (l *liveReader) enterBelowSelectedImage(snap editor.Snapshot, end int) bool {
	block, ok := l.imageBlockAt(snap, end)
	if !ok || !block.imageOnly {
		return false
	}
	line := snap.LineOf(block.end) + 1
	at := snap.LineStart(line)
	switch {
	case line == snap.LineCount():
		l.st.ReplaceRange(at, at, "\n", at+1)
	case strings.TrimSpace(snap.Line(line)) != "":
		l.st.ReplaceRange(at, at, "\n", at)
	default:
		l.st.Select(at, at)
	}
	if l.focusEditor != nil {
		l.focusEditor()
	}
	return true
}

// keepHTMLBlockSeparator preserves the blank line separating an HTML block from prose.
func (l *liveReader) keepHTMLBlockSeparator(snap editor.Snapshot, at int, key ui.Key) bool {
	if l.st.ReadOnly {
		return false
	}
	line := snap.LineOf(at)
	blank := func(line int) bool {
		return line >= 0 && line < snap.LineCount() && strings.TrimSpace(snap.Line(line)) == ""
	}
	imageEnd := func(line int) bool {
		if line < 0 || line >= snap.LineCount() {
			return false
		}
		block, ok := l.imageBlockAt(snap, snap.LineEnd(line))
		return ok && block.kind == parser.HTMLBlock && snap.LineOf(block.end) == line
	}
	imageStart := func(line int) bool {
		if line < 0 || line >= snap.LineCount() {
			return false
		}
		block, ok := l.imageBlockAt(snap, snap.LineStart(line))
		return ok && block.kind == parser.HTMLBlock && snap.LineOf(block.start) == line
	}
	tableAt := func(line int) (liveBlock, bool) {
		if line < 0 || line >= snap.LineCount() {
			return liveBlock{}, false
		}
		start := snap.LineStart(line)
		for _, block := range l.projection.blocks {
			if block.isHTMLTable() && block.start <= start && start <= block.end {
				return block, true
			}
		}
		return liveBlock{}, false
	}
	tableEnd := func(line int) bool {
		block, ok := tableAt(line)
		return ok && snap.LineOf(block.end) == line
	}
	tableStart := func(line int) bool {
		block, ok := tableAt(line)
		return ok && snap.LineOf(block.start) == line
	}
	blockEnd := func(line int) bool { return imageEnd(line) || tableEnd(line) }
	blockStart := func(line int) bool { return imageStart(line) || tableStart(line) }
	switch key {
	case ui.KeyBackspace:
		if at != snap.LineStart(line) || line == 0 {
			return false
		}
		if blank(line-1) && blank(line) {
			return false
		}
		// 合并 line-1 与 line 前先检查块前后的最后一个空行
		if blockEnd(line - 1) {
			return !blank(line) || line+1 < snap.LineCount() && !blank(line+1)
		}
		if blank(line-1) && !blank(line) {
			if blockStart(line) && line-2 >= 0 && !blank(line-2) {
				end := snap.LineEnd(line - 1)
				l.st.Select(end, end)
				return true
			}
			return line-2 >= 0 && blockEnd(line-2)
		}
		if blank(line) && !blank(line-1) && line+1 < snap.LineCount() && blockStart(line+1) {
			end := snap.LineEnd(line - 1)
			l.st.Select(end, end)
			return true
		}
	case ui.KeyDelete:
		if at != snap.LineEnd(line) || line+1 >= snap.LineCount() {
			return false
		}
		if blank(line) && blank(line+1) {
			return false
		}
		// 合并 line 与 line+1 前先检查块前后的最后一个空行
		if blockEnd(line) {
			return !blank(line+1) || line+2 < snap.LineCount() && !blank(line+2)
		}
		if blank(line) && !blank(line+1) {
			if blockEnd(line - 1) {
				return true
			}
			if blockStart(line+1) && line-1 >= 0 && !blank(line-1) {
				if block, ok := l.imageBlockAt(snap, snap.LineStart(line+1)); ok {
					if _, item, ok := imageItemAt(block.images, snap.LineStart(line+1)); ok {
						l.st.Select(item.End, item.End)
						return true
					}
				}
				return true
			}
		}
		if !blank(line) && blank(line+1) {
			return line+2 < snap.LineCount() && blockStart(line+2)
		}
	}
	return false
}

func (l *liveReader) moveImageVertical(snap editor.Snapshot, block liveBlock, forward bool) {
	line := snap.LineOf(block.start)
	direction := -1
	if forward {
		line = snap.LineOf(block.end)
		direction = 1
	}
	next := l.adjacentLiveLine(snap, line, direction)
	if next < 0 || next >= snap.LineCount() {
		return
	}
	at := snap.LineEnd(next)
	if forward {
		at = snap.LineStart(next)
	}
	l.st.Select(at, at)
	if l.focusEditor != nil {
		l.focusEditor()
	}
}

func (l *liveReader) moveFromImage(snap editor.Snapshot, block liveBlock, index int, forward bool) {
	direction, line := -1, snap.LineOf(block.start)-1
	if forward {
		direction, line = 1, snap.LineOf(block.end)+1
	}
	items := block.images.Items
	for neighbor := index + direction; neighbor >= 0 && neighbor < len(items); neighbor += direction {
		if item := items[neighbor]; item.End > item.Start {
			l.st.Select(item.End, item.End)
			return
		}
	}
	source := liveRange{block.start, snap.LineEnd(snap.LineOf(block.end))}
	if !forward {
		if liveBlockAtTop(snap, block.start) {
			at := snap.LineStart(snap.LineOf(block.start))
			if l.enterBlockInsert(snap, true, at, items[index].End, source) {
				return
			}
		}
	} else if liveBlockAtBottom(snap, block.start, block.end) {
		at := snap.LineEnd(snap.LineOf(block.end))
		if l.enterBlockInsert(snap, false, at, items[index].End, source) {
			return
		}
	}
	for forward && line > 0 && line < snap.LineCount()-1 && strings.TrimSpace(snap.Line(line)) == "" {
		line += direction
	}
	if line >= 0 && line < snap.LineCount() {
		at := snap.LineEnd(line)
		if forward {
			at = snap.LineStart(line)
		}
		l.st.Select(at, at)
	}
}

func (l *liveReader) removeImage(item mdxmd.ImageItem, block mdxmd.ImageBlock, version uint64) bool {
	if l.st.ReadOnly || l.st.Buffer.Version() != version {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	start, end, ok := imageRemovalRange(snap.Len(), block, item)
	if !ok {
		return false
	}
	if len(block.Items) == 1 {
		line := snap.LineOf(start)
		l.rememberBlockDeleteLanding(snap, snap.LineStart(line), line, l.lineY(line))
	}
	l.planImageDeleteMotion(snap, item)
	l.st.ReplaceRange(start, end, "", start)
	if l.focusEditor != nil {
		l.focusEditor()
	}
	return true
}

func imageRemovalRange(srcLen int, block mdxmd.ImageBlock, item mdxmd.ImageItem) (start, end int, ok bool) {
	start, end = item.Start, item.End
	if item.Link != "" && item.LinkStart < item.LinkEnd && item.LinkEnd <= srcLen {
		start, end = item.LinkStart, item.LinkEnd
	}
	if len(block.Items) == 1 && block.HTMLEnd > block.HTMLStart && block.HTMLEnd <= srcLen {
		start, end = block.HTMLStart, block.HTMLEnd
	} else if block.AlignAttrEnd > block.AlignAttrStart && block.AlignAttrEnd <= srcLen &&
		start <= block.AlignAttrStart && end <= block.AlignAttrStart {
		end = block.AlignAttrEnd
	}
	if start < 0 || end < start || end > srcLen || start == end {
		return 0, 0, false
	}
	return start, end, true
}

func (l *liveReader) liveImageItem(item mdxmd.ImageItem, sourceRange liveRange, width float32, result imageLoadResult, retry func(), openImage func(string, ui.ImageSource), styles liveImageStyles, blockRef editor.Block, itemIndex int, first, last bool) {
	c := ui.Current()
	snap := l.st.Buffer.Snapshot()
	resolveCurrent := func() (editor.Snapshot, liveBlock, mdxmd.ImageItem, liveRange, bool) {
		curSnap := l.st.Buffer.Snapshot()
		if curSnap.Version() != l.version {
			return curSnap, liveBlock{}, mdxmd.ImageItem{}, liveRange{}, false
		}
		lb, ok := l.liveBlockAtLine(curSnap, blockRef.CurrentLine())
		if !ok || itemIndex < 0 || itemIndex >= len(lb.images.Items) {
			return curSnap, liveBlock{}, mdxmd.ImageItem{}, liveRange{}, false
		}
		curItem := lb.images.Items[itemIndex]
		curSource := liveRange{curItem.Start, curItem.End}
		if len(lb.images.Items) == 1 {
			curSource = lb.liveRange
		}
		return curSnap, lb, curItem, curSource, true
	}
	setZoom := func(percent float32) {
		if l.st.ReadOnly {
			return
		}
		curSnap, lb, curItem, _, ok := resolveCurrent()
		if !ok {
			return
		}
		src := curSnap.String()
		block := lb.images
		start, end, replacement, ok := mdxmd.RewriteImageZoom(src, block, itemIndex, percent)
		if !ok || src[start:end] == replacement {
			return
		}
		l.startImageZoomMotion(lb, itemIndex, curItem, imageDisplayScale(mdxmd.ImageItem{Zoom: percent / 100}))
		sel := l.st.Selection()
		l.st.ApplyEdits(
			[]editor.Edit{{Start: start, End: end, Text: replacement}},
			mapEditedOffset(sel.Anchor, start, end, len(replacement)),
			mapEditedOffset(sel.Head, start, end, len(replacement)),
		)
		if l.focusEditor != nil {
			l.focusEditor()
		}
	}
	setAlign := func(align mdxmd.ImageAlign) {
		if l.st.ReadOnly {
			return
		}
		curSnap, lb, _, _, ok := resolveCurrent()
		if !ok {
			return
		}
		block := lb.images
		src := curSnap.String()
		edits, ok := mdxmd.RewriteImageAlign(src, block, align)
		if !ok || len(edits) != 1 {
			return
		}
		edit := edits[0]
		if edit.Start < 0 || edit.End < edit.Start || edit.End > len(src) {
			return
		}
		l.startImageAlignMotion(lb, block.Align, align)
		sel := l.st.Selection()
		l.st.ApplyEdits(
			[]editor.Edit{{Start: edit.Start, End: edit.End, Text: edit.Text}},
			mapEditedOffset(sel.Anchor, edit.Start, edit.End, len(edit.Text)),
			mapEditedOffset(sel.Head, edit.Start, edit.End, len(edit.Text)),
		)
		if l.focusEditor != nil {
			l.focusEditor()
		}
	}
	hasItemRange := item.End > item.Start && item.End <= snap.Len()
	hasSource := sourceRange.end > sourceRange.start && sourceRange.end <= snap.Len()
	var source string
	if hasSource {
		source = snap.Slice(sourceRange.start, sourceRange.end)
	}
	sourceOpen, zoomOpen := ui.NewSignal(false), ui.NewSignal(false)
	sourceText, zoomText := ui.NewSignal(source), ui.NewSignal("")
	ui.Watch(sourceOpen.Get, func(open, wasOpen bool) {
		if updated := sourceText.Peek(); wasOpen && !open && updated != source {
			if !l.st.ReadOnly {
				if curSnap, _, _, curSource, ok := resolveCurrent(); ok && curSource.end > curSource.start && curSource.end <= curSnap.Len() {
					sel := l.st.Selection()
					l.st.ApplyEdits(
						[]editor.Edit{{Start: curSource.start, End: curSource.end, Text: updated}},
						mapEditedOffset(sel.Anchor, curSource.start, curSource.end, len(updated)),
						mapEditedOffset(sel.Head, curSource.start, curSource.end, len(updated)),
					)
				}
			}
		}
	})

	view := func() {
		if result.status == imgReady {
			c.Post(func() { openImage(item.Alt, result.src) })
		}
	}
	wrapper := ui.Box().KeepFocus().Style(s.MaxWidth(s.Percent(100)), s.Background(s.Transparent))
	if hasItemRange {
		selected := false
		ui.Watch(func() bool {
			_ = l.st.Version()
			_, _, curItem, _, ok := resolveCurrent()
			if !ok {
				return false
			}
			sel := l.st.Selection()
			return sel.Anchor == curItem.End && sel.Head == curItem.End && len(l.st.Selections()) == 1
		}, func(now, _ bool) {
			selected = now
			wrapper.Repaint()
		})
		wrapper.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
			if selected {
				p.Border(bounds, l.ctx.th.Link, 2, 6)
				return
			}
			curSnap := l.st.Buffer.Snapshot()
			curLine := blockRef.CurrentLine()
			if curLine >= 0 && curLine < curSnap.LineCount() && l.blockInsert.active && l.blockInsert.blockStart == curSnap.LineStart(curLine) {
				if l.blockInsert.top && first {
					drawLiveBlockInsertLine(p, ui.Rect{X: bounds.X, Y: bounds.Y - 1, W: bounds.W, H: 3}, l.ctx.th.Link)
				} else if !l.blockInsert.top && last {
					drawLiveBlockInsertLine(p, ui.Rect{X: bounds.X, Y: bounds.Y + bounds.H - 2, W: bounds.W, H: 3}, l.ctx.th.Link)
				}
			}
		})
	}
	if item.WidthPct > 0 && result.status == imgReady {
		wrapper.Style(s.Width(s.Length(max(0, width) * imageDisplayWidthPercent(item) / 100)))
	}
	if len(styles.wrapper) > 0 {
		wrapper.Style(styles.wrapper...)
	}
	wrapper.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		if ev.Mods&ui.Cmd != 0 && item.Link != "" && l.ctx.onLink != nil {
			l.ctx.onLink(item.Link)
			return
		}
		if ev.Mods != 0 {
			return
		}
		if hasItemRange && l.focusEditor != nil {
			if _, _, curItem, _, ok := resolveCurrent(); ok {
				l.focusEditor()
				scroll := l.st.ScrollY()
				l.st.Select(curItem.End, curItem.End)
				l.st.SetScrollY(scroll)
			}
		}
		if ev.Clicks == 2 {
			view()
		}
	})
	buildMenu := func(menu *ui.Menu) {
		ready := result.status == imgReady
		stylePopoverMenu(menu)
		menu.Item(l10n.T("复制图片")).Disabled(!ready).OnClick(func() { copyLiveImage(c, result.src) })
		menu.Item(l10n.T("查看图片")).Disabled(!ready).OnClick(view)
		menu.Separator()
		menu.Submenu(l10n.T("缩放图片"), func(sub *ui.Menu) {
			stylePopoverMenu(sub)
			selected := item.Zoom * 100
			if selected <= 0 {
				selected = 100
			}
			for _, percent := range []int{25, 33, 50, 67, 100, 150, 200} {
				sub.Item(strconv.Itoa(percent) + "%").Radio(float32(percent) == selected).OnClick(func() {
					setZoom(float32(percent))
				})
			}
			sub.Item(l10n.T("自定义")).OnClick(func() {
				zoomText.Set(strconv.FormatFloat(float64(selected), 'f', -1, 32))
				zoomOpen.Set(true)
			})
		}).Disabled(!ready || l.st.ReadOnly)
		curSnap, curLB, curItem, _, hasBlock := resolveCurrent()
		menu.Submenu(l10n.T("对齐方式"), func(sub *ui.Menu) {
			stylePopoverMenu(sub)
			for _, option := range []struct {
				label string
				align mdxmd.ImageAlign
			}{
				{"左对齐", mdxmd.ImageAlignStart},
				{"居中对齐", mdxmd.ImageAlignCenter},
				{"右对齐", mdxmd.ImageAlignEnd},
			} {
				sub.Item(l10n.T(option.label)).Radio(hasBlock && curLB.images.Align == option.align).OnClick(func() {
					setAlign(option.align)
				})
			}
		}).Disabled(!hasBlock || l.st.ReadOnly)
		menu.Item(l10n.T("查看源码")).Disabled(!hasSource || l.st.ReadOnly).OnClick(func() {
			sourceText.Set(source)
			sourceOpen.Set(true)
		})
		menu.Separator()
		menu.Item(l10n.T("删除图片")).Danger().Disabled(!hasItemRange || !hasBlock || l.st.ReadOnly).OnClick(func() {
			l.removeImage(curItem, curLB.images, curSnap.Version())
		})
	}
	wrapper.PopoverMenu(buildMenu)
	wrapper.Children(func() {
		ui.Dynamic(func() {
			display := item
			display.Link = ""
			if display.WidthPct > 0 && result.status == imgReady {
				display = imageFillWidth(display)
			}
			renderImageItem(display, result, nil, retry, styles.image...)
		})
	})

	place := ui.Placement{Side: ui.SideBottom, Offset: 8}
	imageSourceTitle := "Markdown"
	if strings.HasPrefix(strings.TrimSpace(source), "<") {
		imageSourceTitle = "HTML"
	}
	l.attachLiveSourcePopover(c, wrapper, sourceOpen, sourceText, liveSourcePopoverSpec{
		title:      imageSourceTitle,
		fieldLabel: l10n.T("图片源码"),
		place:      place,
	})
	ui.PopoverBase(wrapper, zoomOpen, func(panel ui.Element) {
		liveImagePanelStyle(panel, 150)
		invalid := ui.NewSignal(false)
		ui.TextInput(zoomText).Placeholder("5%–400%").
			OnSubmit(func() {
				pct, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(zoomText.Peek()), "%")), 32)
				if err == nil && pct >= 5 && pct <= 400 {
					zoomOpen.Set(false)
					setZoom(float32(pct))
				} else {
					invalid.Set(true)
				}
			}).Label(l10n.T("自定义缩放")).
			Style(s.Width(s.Fill), s.Radius(6), s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary), s.CaretColor(appPalette.TextPrimary), s.FontSize(12.5), liveImagePopoverContentMotion()).
			Focus()
		ui.Show(invalid, func() {
			ui.Text(l10n.T("请输入 5%–400%")).Style(s.FontSize(11), s.TextColor(appPalette.TextMuted))
		})
	}, place)
}

func (l *liveReader) liveImageBlockTarget(item mdxmd.ImageItem) (liveBlock, int, bool) {
	for _, block := range l.projection.blocks {
		for index, candidate := range block.images.Items {
			if candidate.Start == item.Start && candidate.End == item.End {
				return block, index, true
			}
		}
	}
	return liveBlock{}, 0, false
}

func liveImagePanelStyle(panel ui.Element, width float32) {
	const exitTime = 110 * time.Millisecond
	panel.Style(
		s.Width(width), s.Padding(6), s.Gap(4), s.Radius(appPalette.PopoverRadius),
		s.Background(appPalette.SurfaceElevated), s.BorderWidth(1), s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.PopoverBorder),
		popoverElevation(),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: exitTime, ExitEase: ui.EaseOut,
		}),
		s.Enter(s.Translate(0, -3), s.Opacity(0)),
		s.Exit(s.Translate(0, -2), s.Opacity(0)),
	)
}

func liveImagePopoverContentMotion() s.Attr {
	return s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut}}),
		s.Exit(s.Opacity(0.9)),
	)
}

func copyLiveImage(c *ui.Context, src ui.ImageSource) {
	c.Post(func() {
		w, h := imageNaturalSize(src)
		if w > 0 && h > 0 {
			scale := min(1, 2048/max(w, h))
			w, h = w*scale, h*scale
		}
		picture := ui.Render(func() {
			theme := ui.LightTheme()
			theme.Background = s.Transparent
			ui.Current().SetTheme(theme)
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
				Draw(func(p *ui.Painter, r ui.Rect) { p.Image(src, r, ui.Contain) })
		}, max(1, int(w+0.5)), max(1, int(h+0.5)), 1)
		go func() {
			var encoded bytes.Buffer
			err := png.Encode(&encoded, picture)
			c.Post(func() {
				if err != nil {
					c.Toast(l10n.T("无法复制图片"))
					return
				}
				c.Clipboard().SetData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, encoded.Bytes()))))
				c.Toast(l10n.T("已复制图片"))
			})
		}()
	})
}

func openLiveImageWindowWithTheme(title string, src ui.ImageSource, appearance windowAppearance) {
	if !mygo.App.IsReady() {
		return
	}
	if strings.TrimSpace(title) == "" {
		title = l10n.T("查看图片")
	}
	var window *mygo.Window
	closeWindow := func() { window.Close() }
	window = mygo.NewWindow(mygo.WindowOptions{
		Title:           title,
		Width:           1100,
		Height:          760,
		BackgroundColor: "light-dark(#FFFFFF, #1C1C1E)",
		Content: ui.View(func() {
			applyWindowTheme(ui.Current(), appearance)
			ui.Shortcut(ui.Cmd, ui.KeyW, closeWindow)
			ui.Shortcut(0, ui.KeyEscape, closeWindow)
			liveImageViewer(title, src)
		}),
	})
}

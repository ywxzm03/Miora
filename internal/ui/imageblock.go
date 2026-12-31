package ui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/media"
)

type imageLoadStatus uint8

const (
	imgLoading imageLoadStatus = iota
	imgReady
	imgFailed
)

type imageLoadResult struct {
	status imageLoadStatus
	src    ui.ImageSource
}

func imageBlockView(loader *media.Loader, baseDir string, blk mdxmd.ImageBlock, onLink func(string), onLoad func()) {
	imageBlockLayout(blk, func(item mdxmd.ImageItem) {
		imageItemView(loader, baseDir, item, onLink, onLoad)
	})
}

func imageBlockLayout(blk mdxmd.ImageBlock, render func(mdxmd.ImageItem)) {
	align := imageAlignToStyle(blk.Align)
	if blk.Inline {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(align),
		).Children(func() {
			for _, item := range blk.Items {
				render(item)
			}
		})
		return
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(10),
		s.Align(align),
	).Children(func() {
		for _, item := range blk.Items {
			render(item)
		}
	})
}

func imageItemView(loader *media.Loader, baseDir string, item mdxmd.ImageItem, onLink func(string), onLoad func()) {
	loadImageItem(loader, baseDir, item, onLoad, func(result imageLoadResult, retry func()) {
		renderImageItem(item, result, onLink, retry)
	})
}

func loadImageItem(loader *media.Loader, baseDir string, item mdxmd.ImageItem, onLoad func(), render func(imageLoadResult, func())) {
	c := ui.Current()

	initial := imageLoadResult{status: imgLoading}
	if cached, ok := loader.Peek(baseDir, item.Src); ok {
		initial = imageLoadResult{status: imgReady, src: cached}
	}
	state := ui.NewSignal(initial)

	alive := true
	var cancel context.CancelFunc
	ui.OnCleanup(func() {
		alive = false
		if cancel != nil {
			cancel()
		}
	})

	startLoad := func() {
		if cancel != nil {
			cancel()
		}
		ctx, cancelFn := context.WithCancel(context.Background())
		cancel = cancelFn
		go func() {
			src, err := loader.Load(ctx, baseDir, item.Src)
			if ctx.Err() != nil {
				return
			}
			res := imageLoadResult{status: imgReady, src: src}
			if err != nil {
				res = imageLoadResult{status: imgFailed}
			}
			c.Post(func() {
				if alive {
					state.Set(res)
					if onLoad != nil {
						onLoad()
					}
				}
			})
		}()
	}

	if initial.status == imgLoading {
		startLoad()
	}

	ui.Dynamic(func() {
		render(state.Get(), func() {
			state.Set(imageLoadResult{status: imgLoading})
			if onLoad != nil {
				onLoad()
			}
			startLoad()
		})
	})
}

func renderImageItem(item mdxmd.ImageItem, result imageLoadResult, onLink func(string), retry func(), extraStyle ...s.Attr) {
	switch result.status {
	case imgReady:
		renderLoadedImage(item, result.src, onLink, extraStyle...)
	case imgFailed:
		kind, _ := media.Classify(item.Src)
		renderFailedImage(item, kind == media.KindRemote, retry)
	default:
		renderLoadingImage(item)
	}
}

func renderLoadedImage(item mdxmd.ImageItem, src ui.ImageSource, onLink func(string), extraStyle ...s.Attr) {
	fit := ui.Contain
	if (item.Width > 0 || item.WidthPct > 0) && item.Height > 0 {
		fit = ui.FillBox
	}
	imgStyle := imageDisplayStyle(item, src)
	label := item.Alt
	if label == "" {
		label = l10n.T("图片")
	}

	emit := func() {
		var el *ui.ImageElement
		switch v := src.(type) {
		case *ui.Bitmap:
			el = ui.Image(v)
		case *ui.SVG:
			el = ui.Image(v)
		default:
			el = ui.Image(func() ui.ImageSource { return src })
		}
		el.Fit(fit).Style(imgStyle).Label(label)
		if len(extraStyle) > 0 {
			el.Style(extraStyle...)
		}
		if item.Title != "" {
			el.Tooltip(item.Title)
		}
	}

	if item.Link != "" {
		link := item.Link
		box := ui.Box().
			Role(ui.RoleLink).
			Label(label).
			Style(s.Cursor(s.CursorPointer), s.MaxWidth(s.Percent(100))).
			OnClick(func() { onLink(link) })
		if item.WidthPct > 0 {
			box.Style(s.Width(s.Percent(imageDisplayWidthPercent(item))))
			item = imageFillWidth(item)
			imgStyle = imageDisplayStyle(item, src)
		}
		if item.Title != "" {
			box.Tooltip(item.Title)
		}
		box.Children(emit)
		return
	}
	emit()
}

func renderLoadingImage(item mdxmd.ImageItem) {
	caption := l10n.T("加载图片中…")
	if alt := strings.TrimSpace(item.Alt); alt != "" && len([]rune(alt)) <= 24 {
		caption = l10n.F("加载图片中 · %s", alt)
	}
	ui.Row().
		Role(ui.RoleImage).
		Label(caption).
		Style(
			s.Align(s.Center),
			s.Gap(8),
			s.Padding(9, 14),
			s.Radius(8),
			s.Background(appPalette.SidebarBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
		).
		Children(func() {
			ui.Icon(icons.Image).Style(s.Width(15), s.Height(15), s.TextColor(appPalette.TextMuted))
			ui.Text(caption).Style(s.FontSize(12.5), s.TextColor(appPalette.TextMuted)).Unselectable()
		})
}

func renderFailedImage(item mdxmd.ImageItem, canRetry bool, onRetry func()) {
	title := l10n.T("图片加载失败")
	if alt := strings.TrimSpace(item.Alt); alt != "" {
		title = l10n.F("图片加载失败 · %s", alt)
	}
	ui.Row().
		Role(ui.RoleImage).
		Label(title).
		Style(
			s.Align(s.Center),
			s.Gap(10),
			s.Padding(9, 14),
			s.Radius(8),
			s.MaxWidth(s.Percent(100)),
			s.Background(appPalette.CardBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Dashed),
			s.BorderColor(appPalette.ButtonBorder),
		).
		Children(func() {
			ui.Icon(icons.ImageBroken).Style(s.Width(16), s.Height(16), s.TextColor(appPalette.TextMuted), s.NoShrink(true))
			ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(12.5),
					s.TextColor(appPalette.TextSecondary),
					s.SingleLine(true),
					s.Ellipsis("..."),
				).Unselectable()
				if src := strings.TrimSpace(item.Src); src != "" && !strings.HasPrefix(strings.ToLower(src), "data:") {
					ui.Text(src).Style(
						s.FontSize(11.5),
						s.TextColor(appPalette.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("..."),
					).Unselectable()
				}
			})
			if canRetry {
				ui.Box().
					Role(ui.RoleButton).
					Label(l10n.T("重试加载图片")).
					Style(
						s.Padding(3, 9),
						s.Radius(6),
						s.NoShrink(true),
						s.Background(appPalette.ControlBg),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(appPalette.ButtonBorder),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(appPalette.HoverBg)),
					).
					OnClick(onRetry).
					Children(func() {
						ui.Text(l10n.T("重试")).Style(s.FontSize(12), s.TextColor(appPalette.TextPrimary)).Unselectable()
					})
			}
		})
}

func imageDisplayStyle(item mdxmd.ImageItem, src ui.ImageSource) s.Attr {
	dispW, dispH := imageUnscaledDisplaySize(item, src)
	scale := imageDisplayScale(item)
	dispW, dispH = dispW*scale, dispH*scale

	radius := float32(6)
	if dispH > 0 && dispH <= 40 {
		radius = 3
	}

	attrs := []s.Attr{s.MaxWidth(s.Percent(100)), s.Radius(radius)}
	switch {
	case item.WidthPct > 0:
		attrs = append(attrs, s.Width(s.Percent(imageDisplayWidthPercent(item))))
	case dispW > 0 && (item.Width > 0 || item.Height > 0 || scale != 1):
		attrs = append(attrs, s.Width(s.Length(dispW)))
	}
	if item.WidthPct > 0 && item.Height > 0 {
		attrs = append(attrs, s.Height(s.Length(dispH)))
	} else if dispW > 0 && dispH > 0 {
		attrs = append(attrs, s.Height(s.Auto), s.AspectRatio(dispW/dispH))
	}
	return s.Of(attrs...)
}

func imageUnscaledDisplaySize(item mdxmd.ImageItem, src ui.ImageSource) (w, h float32) {
	natW, natH := imageNaturalSize(src)
	w, h = natW, natH
	if item.Width > 0 && item.Height > 0 {
		w, h = item.Width, item.Height
	} else if item.Width > 0 {
		w = item.Width
		if natW > 0 && natH > 0 {
			h = w * (natH / natW)
		}
	} else if item.Height > 0 {
		h = item.Height
		if natW > 0 && natH > 0 {
			w = h * (natW / natH)
		}
	}
	return w, h
}

func imageDisplayScale(item mdxmd.ImageItem) float32 {
	if item.Zoom <= 0 {
		return 1
	}
	return min(4, max(0.05, item.Zoom))
}

func imageDisplayWidthPercent(item mdxmd.ImageItem) float32 {
	return imageDisplayWidthPercentAtScale(item, imageDisplayScale(item))
}

func imageDisplayWidthPercentAtScale(item mdxmd.ImageItem, scale float32) float32 {
	return min(100, item.WidthPct*scale)
}

func imageFillWidth(item mdxmd.ImageItem) mdxmd.ImageItem {
	item.Height *= imageDisplayScale(item)
	item.WidthPct, item.Zoom = 100, 0
	return item
}

func imageNaturalSize(src ui.ImageSource) (w, h float32) {
	switch v := src.(type) {
	case *ui.Bitmap:
		if v != nil {
			iw, ih := v.Size()
			return float32(iw), float32(ih)
		}
	case *ui.SVG:
		if v != nil {
			return v.Size()
		}
	}
	return 0, 0
}

func imageAlignToStyle(a mdxmd.ImageAlign) s.Alignment {
	switch a {
	case mdxmd.ImageAlignCenter:
		return s.Center
	case mdxmd.ImageAlignEnd:
		return s.End
	default:
		return s.Start
	}
}

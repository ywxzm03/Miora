package ui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	mdxmd "mdx/internal/markdown"
	"mdx/internal/media"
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
	errMsg string
}

func imageBlockView(loader *media.Loader, baseDir string, blk mdxmd.ImageBlock, onLink func(string)) {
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
				imageItemView(loader, baseDir, item, onLink)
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
			imageItemView(loader, baseDir, item, onLink)
		}
	})
}

func imageItemView(loader *media.Loader, baseDir string, item mdxmd.ImageItem, onLink func(string)) {
	c := ui.Current()
	kind, _ := media.Classify(item.Src)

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
			if err != nil || src == nil {
				msg := ""
				if err != nil {
					msg = err.Error()
				}
				res = imageLoadResult{status: imgFailed, errMsg: msg}
			}
			c.Post(func() {
				if alive {
					state.Set(res)
				}
			})
		}()
	}

	if initial.status == imgLoading {
		startLoad()
	}

	ui.Dynamic(func() {
		res := state.Get()
		switch res.status {
		case imgReady:
			renderLoadedImage(item, res.src, onLink)
		case imgFailed:
			renderFailedImage(item, kind == media.KindRemote, func() {
				state.Set(imageLoadResult{status: imgLoading})
				startLoad()
			})
		default:
			renderLoadingImage(item)
		}
	})
}

func renderLoadedImage(item mdxmd.ImageItem, src ui.ImageSource, onLink func(string)) {
	fit := ui.Contain
	if item.Width > 0 && item.Height > 0 {
		fit = ui.FillBox
	}
	imgStyle := imageDisplayStyle(item, src)
	label := item.Alt
	if label == "" {
		label = "图片"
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
		if item.Title != "" {
			el.Tooltip(item.Title)
		}
	}

	if item.Link != "" && onLink != nil {
		link := item.Link
		box := ui.Box().
			Role(ui.RoleLink).
			Label(label).
			Style(s.Cursor(s.CursorPointer), s.MaxWidth(s.Percent(100))).
			OnClick(func() { onLink(link) })
		if item.Title != "" {
			box.Tooltip(item.Title)
		}
		box.Children(emit)
		return
	}
	emit()
}

func renderLoadingImage(item mdxmd.ImageItem) {
	caption := "加载图片中…"
	if alt := strings.TrimSpace(item.Alt); alt != "" && len([]rune(alt)) <= 24 {
		caption = "加载图片中 · " + alt
	}
	ui.Row().
		Role(ui.RoleImage).
		Label(caption).
		Style(
			s.Align(s.Center),
			s.Gap(8),
			s.Padding(9, 14),
			s.Radius(8),
			s.Background(lightPalette.SidebarBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(lightPalette.BorderSubtle),
		).
		Children(func() {
			ui.Icon(iconImage).Style(s.Width(15), s.Height(15), s.TextColor(lightPalette.TextMuted))
			ui.Text(caption).Style(s.FontSize(12.5), s.TextColor(lightPalette.TextMuted)).Unselectable()
		})
}

func renderFailedImage(item mdxmd.ImageItem, canRetry bool, onRetry func()) {
	title := "图片加载失败"
	if alt := strings.TrimSpace(item.Alt); alt != "" {
		title = "图片加载失败 · " + alt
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
			s.Background(s.Hex("#FAFAFC")),
			s.BorderWidth(1),
			s.BorderStyle(s.Dashed),
			s.BorderColor(lightPalette.ButtonBorder),
		).
		Children(func() {
			ui.Icon(iconImageBroken).Style(s.Width(16), s.Height(16), s.TextColor(lightPalette.TextMuted), s.NoShrink(true))
			ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(12.5),
					s.TextColor(lightPalette.TextSecondary),
					s.SingleLine(true),
					s.Ellipsis("..."),
				).Unselectable()
				if src := strings.TrimSpace(item.Src); src != "" && !strings.HasPrefix(strings.ToLower(src), "data:") {
					ui.Text(src).Style(
						s.FontSize(11.5),
						s.TextColor(lightPalette.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("..."),
					).Unselectable()
				}
			})
			if canRetry && onRetry != nil {
				ui.Box().
					Role(ui.RoleButton).
					Label("重试加载图片").
					Style(
						s.Padding(3, 9),
						s.Radius(6),
						s.NoShrink(true),
						s.Background(lightPalette.EditorBg),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(lightPalette.ButtonBorder),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(lightPalette.HoverBg)),
					).
					OnClick(onRetry).
					Children(func() {
						ui.Text("重试").Style(s.FontSize(12), s.TextColor(lightPalette.TextPrimary)).Unselectable()
					})
			}
		})
}

func imageDisplayStyle(item mdxmd.ImageItem, src ui.ImageSource) s.Attr {
	natW, natH := imageNaturalSize(src)
	dispW, dispH := natW, natH
	customSize := false

	if item.Zoom > 0 && natW > 0 && natH > 0 {
		z := min(max(item.Zoom, 0.05), 4.0)
		dispW, dispH = natW*z, natH*z
		customSize = true
	}
	if item.Width > 0 && item.Height > 0 {
		dispW, dispH = item.Width, item.Height
		customSize = true
	} else if item.Width > 0 {
		dispW = item.Width
		if natW > 0 && natH > 0 {
			dispH = dispW * (natH / natW)
		}
		customSize = true
	} else if item.Height > 0 {
		dispH = item.Height
		if natW > 0 && natH > 0 {
			dispW = dispH * (natW / natH)
		}
		customSize = true
	}

	radius := float32(6)
	if dispH > 0 && dispH <= 40 {
		radius = 3
	}

	attrs := []s.Attr{s.MaxWidth(s.Percent(100)), s.Radius(radius)}
	switch {
	case item.WidthPct > 0:
		attrs = append(attrs, s.Width(s.Percent(item.WidthPct)))
	case customSize && dispW > 0:
		attrs = append(attrs, s.Width(s.Length(dispW)))
	}
	if dispW > 0 && dispH > 0 {
		attrs = append(attrs, s.Height(s.Auto), s.AspectRatio(dispW/dispH))
	}
	return s.Of(attrs...)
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

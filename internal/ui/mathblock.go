package ui

import (
	"strings"

	"github.com/caelyreth/untie/display"
	"github.com/caelyreth/untie/geometry"
	"github.com/caelyreth/untie/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/markdownview"

	"github.com/ywxzm03/Miora/internal/media"
)

func displayMathView(mathRenderer *media.MathRenderer, th *markdown.Theme, tex string) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		ui.Column().
			Role(ui.RoleImage).
			Label(l10n.T("数学公式")).
			Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(14, 16),
				s.Radius(8),
				s.Background(th.CodeBlockBackground),
				s.BorderWidth(1),
				s.BorderStyle(s.Solid),
				s.BorderColor(appPalette.ButtonBorder),
			).
			Children(func() {
				emptyMathPlaceholderView(th)
			})
		return
	}

	ui.Column().
		Role(ui.RoleImage).
		Label(l10n.T("数学公式")).
		Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(10, 0),
		).
		Children(func() {
			displayMathContent(mathRenderer, th, trimmed)
		})
}

// mathBaseFontSize 统一以基准字号排版公式并按目标字号矢量缩放，避免切换字号时重复排版和复制缓存
const mathBaseFontSize float32 = 16

func displayMathContent(mathRenderer *media.MathRenderer, th *markdown.Theme, tex string) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		emptyMathPlaceholderView(th)
		return
	}

	targetSize := th.FontSize * 1.18
	box, err := mathRenderer.Render(trimmed, true, mathBaseFontSize)
	if err != nil {
		renderMathFallback(th, trimmed)
		return
	}

	scale := targetSize / mathBaseFontSize
	leftPad, ascent, totalW, totalH := mathBoxMetricsScaled(box, scale)
	ink := th.Text
	ui.Box().Style(
		s.MaxWidth(s.Percent(100)),
		s.Overflow(s.ScrollX),
		s.Padding(2, 12),
	).Children(func() {
		ui.Box().
			Style(s.Width(totalW), s.Height(totalH), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawUntieBoxScaled(p, box, r.X+leftPad, r.Y+ascent, scale, ink)
			})
	})
}

func emptyMathPlaceholderView(th *markdown.Theme) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(
			s.Padding(2, 7),
			s.Radius(5),
			s.Background(appPalette.PillBg),
		).Children(func() {
			ui.Text("f(x)").Style(
				s.Font(th.CodeFont),
				s.FontSize(12),
				s.LineHeight(1.2),
				s.Italic(true),
				s.TextColor(appPalette.TextSecondary),
				s.LetterSpacing(0),
			).Unselectable()
		})
		ui.Text(l10n.T("点击输入数学公式")).Style(
			s.FontSize(13),
			s.LineHeight(1.3),
			s.TextColor(appPalette.TextSecondary),
			s.LetterSpacing(0),
		).Unselectable()
	})
}

func inlineMathObject(mathRenderer *media.MathRenderer, ink s.Color, tex string, size float32) (markdown.InlineObject, bool) {
	box, err := mathRenderer.Render(tex, false, mathBaseFontSize)
	if err != nil {
		return markdown.InlineObject{}, false
	}

	scale := size / mathBaseFontSize
	leftPad, ascent, totalW, totalH := mathBoxMetricsScaled(box, scale)
	descent := max(float32(0), totalH-ascent)
	return markdown.InlineObject{
		Width:  totalW,
		Height: ascent,
		Depth:  descent,
		Draw: func(p *ui.Painter, r ui.Rect) {
			drawUntieBoxScaled(p, box, r.X+leftPad, r.Y+ascent, scale, ink)
		},
	}, true
}

func renderMathFallback(th *markdown.Theme, tex string) {
	ui.Column().
		Style(
			s.Width(s.Fill),
			s.Padding(8, 12),
			s.Radius(6),
			s.Background(appPalette.DangerBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.DangerBorder),
		).
		Children(func() {
			ui.Text(tex).Style(
				s.Font(th.CodeFont),
				s.FontSize(th.FontSize*th.CodeSize),
				s.TextColor(appPalette.DangerText),
				s.LetterSpacing(0),
			)
		})
}

func mathBoxMetricsScaled(box *display.Box, scale float32) (leftPad, ascent, totalW, totalH float32) {
	bounds := box.Bounds()
	ascent = max(box.Ascent, -bounds.Y) * scale
	descent := max(box.Descent, bounds.Y+bounds.Height) * scale
	leftPad = max(float32(0), -bounds.X) * scale
	rightEnd := max(box.Width, bounds.X+bounds.Width) * scale
	totalW = max(float32(1), leftPad+rightEnd)
	totalH = max(float32(1), ascent+descent)
	return leftPad, ascent, totalW, totalH
}

func drawUntieBoxScaled(p *ui.Painter, box *display.Box, originX, baselineY, scale float32, ink s.Color) {
	var path ui.Path
	_ = render.Walk(box, func(cmd render.Command) error {
		color := resolveUntiePaint(cmd.Paint, ink)
		switch cmd.Kind {
		case render.CommandPath:
			if len(cmd.Path.Segments) == 0 {
				return nil
			}
			path.Reset()
			ox := originX + cmd.At.X*scale
			oy := baselineY + cmd.At.Y*scale
			em := cmd.Em * scale
			for _, seg := range cmd.Path.Segments {
				switch seg.Op {
				case geometry.SegMoveTo:
					pt := seg.Points[0]
					path.MoveTo(ox+pt.X*em, oy+pt.Y*em)
				case geometry.SegLineTo:
					pt := seg.Points[0]
					path.LineTo(ox+pt.X*em, oy+pt.Y*em)
				case geometry.SegQuadTo:
					c, pt := seg.Points[0], seg.Points[1]
					path.QuadTo(ox+c.X*em, oy+c.Y*em, ox+pt.X*em, oy+pt.Y*em)
				case geometry.SegCubeTo:
					c1, c2, pt := seg.Points[0], seg.Points[1], seg.Points[2]
					path.CubeTo(ox+c1.X*em, oy+c1.Y*em, ox+c2.X*em, oy+c2.Y*em, ox+pt.X*em, oy+pt.Y*em)
				case geometry.SegClose:
					path.Close()
				}
			}
			p.FillPath(&path, color)
		case render.CommandRule:
			if cmd.Rect.Width > 0 && cmd.Rect.Height > 0 {
				p.Fill(ui.Rect{
					X: originX + cmd.Rect.X*scale,
					Y: baselineY + cmd.Rect.Y*scale,
					W: cmd.Rect.Width * scale,
					H: cmd.Rect.Height * scale,
				}, color, 0)
			}
		}
		return nil
	})
}

func resolveUntiePaint(paint display.Paint, ink s.Color) s.Color {
	if paint.HasExplicit {
		return s.RGBA(paint.Explicit.R, paint.Explicit.G, paint.Explicit.B, float32(paint.Explicit.A)/255.0)
	}
	switch paint.Role {
	case display.RoleError:
		return ld("#CF222E", "#FF6467")
	case display.RolePlaceholder:
		return ld("#9A6700", "#FFB900")
	default:
		return ink
	}
}

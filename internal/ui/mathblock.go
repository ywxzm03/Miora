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

func displayMathContent(mathRenderer *media.MathRenderer, th *markdown.Theme, tex string) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		emptyMathPlaceholderView(th)
		return
	}

	box, err := mathRenderer.Render(trimmed, true, th.FontSize*1.18)
	if err != nil {
		renderMathFallback(th, trimmed)
		return
	}

	leftPad, ascent, totalW, totalH := mathBoxMetrics(box)
	ink := th.Text
	ui.Box().Style(
		s.MaxWidth(s.Percent(100)),
		s.Overflow(s.ScrollX),
		s.Padding(2, 12),
	).Children(func() {
		ui.Box().
			Style(s.Width(totalW), s.Height(totalH), s.NoShrink(true)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawUntieBox(p, box, r.X+leftPad, r.Y+ascent, ink)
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
	box, err := mathRenderer.Render(tex, false, size)
	if err != nil {
		return markdown.InlineObject{}, false
	}

	leftPad, ascent, totalW, totalH := mathBoxMetrics(box)
	descent := max(float32(0), totalH-ascent)
	return markdown.InlineObject{
		Width:  totalW,
		Height: ascent,
		Depth:  descent,
		Draw: func(p *ui.Painter, r ui.Rect) {
			drawUntieBox(p, box, r.X+leftPad, r.Y+ascent, ink)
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

func mathBoxMetrics(box *display.Box) (leftPad, ascent, totalW, totalH float32) {
	bounds := box.Bounds()
	ascent = max(box.Ascent, -bounds.Y)
	descent := max(box.Descent, bounds.Y+bounds.Height)
	leftPad = max(float32(0), -bounds.X)
	rightEnd := max(box.Width, bounds.X+bounds.Width)
	totalW = max(float32(1), leftPad+rightEnd)
	totalH = max(float32(1), ascent+descent)
	return leftPad, ascent, totalW, totalH
}

func drawUntieBox(p *ui.Painter, box *display.Box, originX, baselineY float32, ink s.Color) {
	var path ui.Path
	_ = render.Walk(box, func(cmd render.Command) error {
		color := resolveUntiePaint(cmd.Paint, ink)
		switch cmd.Kind {
		case render.CommandPath:
			if len(cmd.Path.Segments) == 0 {
				return nil
			}
			path.Reset()
			for _, seg := range cmd.Path.Segments {
				switch seg.Op {
				case geometry.SegMoveTo:
					pt := seg.Points[0]
					path.MoveTo(originX+cmd.At.X+pt.X*cmd.Em, baselineY+cmd.At.Y+pt.Y*cmd.Em)
				case geometry.SegLineTo:
					pt := seg.Points[0]
					path.LineTo(originX+cmd.At.X+pt.X*cmd.Em, baselineY+cmd.At.Y+pt.Y*cmd.Em)
				case geometry.SegQuadTo:
					c, pt := seg.Points[0], seg.Points[1]
					path.QuadTo(
						originX+cmd.At.X+c.X*cmd.Em, baselineY+cmd.At.Y+c.Y*cmd.Em,
						originX+cmd.At.X+pt.X*cmd.Em, baselineY+cmd.At.Y+pt.Y*cmd.Em,
					)
				case geometry.SegCubeTo:
					c1, c2, pt := seg.Points[0], seg.Points[1], seg.Points[2]
					path.CubeTo(
						originX+cmd.At.X+c1.X*cmd.Em, baselineY+cmd.At.Y+c1.Y*cmd.Em,
						originX+cmd.At.X+c2.X*cmd.Em, baselineY+cmd.At.Y+c2.Y*cmd.Em,
						originX+cmd.At.X+pt.X*cmd.Em, baselineY+cmd.At.Y+pt.Y*cmd.Em,
					)
				case geometry.SegClose:
					path.Close()
				}
			}
			p.FillPath(&path, color)
		case render.CommandRule:
			if cmd.Rect.Width > 0 && cmd.Rect.Height > 0 {
				p.Fill(ui.Rect{
					X: originX + cmd.Rect.X,
					Y: baselineY + cmd.Rect.Y,
					W: cmd.Rect.Width,
					H: cmd.Rect.Height,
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
		return ld("#CF222E", "#FF7B72")
	case display.RolePlaceholder:
		return ld("#9A6700", "#E3B341")
	default:
		return ink
	}
}

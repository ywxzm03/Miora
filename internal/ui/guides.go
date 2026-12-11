package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type guideSpec struct {
	indent      float32
	railOffset  float32
	tailEnd     float32
	curveRadius float32
	strokeWidth float32
	stubStartY  float32
}

var (
	// fileGuideSpec aligns each vertical rail directly beneath the parent folder's chevron
	// and extends the curved horizontal tail right up to the left edge of the file pill.
	fileGuideSpec = guideSpec{
		indent:      22,
		railOffset:  8,
		tailEnd:     22,
		curveRadius: 7,
		strokeWidth: 1.25,
		stubStartY:  10.5,
	}

	// outlineGuideSpec aligns each vertical rail directly beneath the first character of
	// its parent heading (pillPadL=10 + 2pt) and extends the tail just before the child pill.
	outlineGuideSpec = guideSpec{
		indent:      24,
		railOffset:  12,
		tailEnd:     22.5,
		curveRadius: 6.5,
		strokeWidth: 1.25,
		stubStartY:  13,
	}
)

// treeGuideDrawer returns a Draw callback for a tree row container that renders ancestor rails,
// the rounded quarter-circle branch elbow, and an optional downward stub for expanded parents.
// At depth d, guides holds continuation flags for ancestor columns 0..d-2.
func treeGuideDrawer(depth int, guides []bool, isLast, drawStub bool, spec guideSpec, lineColor s.Color) func(*ui.Painter, ui.Rect) {
	if depth == 0 && !drawStub {
		return nil
	}
	g := append([]bool(nil), guides...)

	return func(p *ui.Painter, r ui.Rect) {
		if r.H <= 0 {
			return
		}
		var path ui.Path
		midY := r.Y + r.H*0.5
		rad := min(spec.curveRadius, r.H*0.42)

		// Continuous vertical rails for ancestor levels that still have following siblings.
		for d := 0; d < depth-1 && d < len(g); d++ {
			if !g[d] {
				continue
			}
			x := r.X + float32(d)*spec.indent + spec.railOffset
			path.MoveTo(x, r.Y)
			path.LineTo(x, r.Y+r.H)
		}

		// Immediate parent rail with rounded quarter-circle elbow into the current row.
		if depth > 0 {
			x := r.X + float32(depth-1)*spec.indent + spec.railOffset
			endX := r.X + float32(depth-1)*spec.indent + spec.tailEnd
			if isLast {
				path.MoveTo(x, r.Y)
				path.LineTo(x, midY-rad)
				path.QuadTo(x, midY, x+rad, midY)
				path.LineTo(endX, midY)
			} else {
				path.MoveTo(x, r.Y)
				path.LineTo(x, r.Y+r.H)
				path.MoveTo(x, midY-rad)
				path.QuadTo(x, midY, x+rad, midY)
				path.LineTo(endX, midY)
			}
		}

		// Downward rounded-cap stub beneath an expanded parent so it connects to its first child.
		if drawStub {
			startY := midY + spec.stubStartY
			if startY < r.Y+r.H {
				sx := r.X + float32(depth)*spec.indent + spec.railOffset
				path.MoveTo(sx, startY)
				path.LineTo(sx, r.Y+r.H)
			}
		}

		p.StrokePath(&path, spec.strokeWidth, lineColor)
	}
}

func treeRowIndent(depth int, indent float32) {
	if depth > 0 {
		ui.Box().Style(s.Width(float32(depth)*indent), s.Height(1), s.NoShrink(true))
	}
}

func selectablePillStyle(active bool, base s.Attr) s.Attr {
	if active {
		return s.Of(base, s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary))
	}
	return s.Of(base, s.TextColor(lightPalette.TextSecondary), s.Hover(s.Background(lightPalette.HoverBg)))
}

func selectableRowTextStyle(active bool) s.Attr {
	w := s.Weight(400)
	if active {
		w = s.Weight(500)
	}
	return s.Of(
		s.FontSize(14),
		s.FontWeight(w),
		s.SingleLine(true),
		s.Ellipsis("..."),
		s.Grow(1),
		s.MinWidth(0),
	)
}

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
	// 文件树引导线
	fileGuideSpec = guideSpec{
		indent:      16,
		railOffset:  10,
		tailEnd:     0,
		curveRadius: 6,
		strokeWidth: 1,
		stubStartY:  9,
	}

	// 大纲引导线
	outlineGuideSpec = guideSpec{
		indent:      18,
		railOffset:  10,
		tailEnd:     17,
		curveRadius: 5.5,
		strokeWidth: 1,
		stubStartY:  10,
	}
)

// treeGuideDrawer 绘制祖先竖线、圆角分支和展开节点的下延线。
// guides 表示各祖先列是否继续。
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

		// 仍有后续兄弟节点的祖先竖线
		for d := 0; d < depth-1 && d < len(g); d++ {
			if !g[d] {
				continue
			}
			x := r.X + float32(d)*spec.indent + spec.railOffset
			path.MoveTo(x, r.Y)
			path.LineTo(x, r.Y+r.H)
		}

		// 父级竖线与进入当前行的圆角分支
		if depth > 0 {
			x := r.X + float32(depth-1)*spec.indent + spec.railOffset
			endX := r.X + float32(depth-1)*spec.indent + spec.tailEnd
			if spec.tailEnd == 0 {
				endY := r.Y + r.H
				if isLast {
					endY = midY
				}
				path.MoveTo(x, r.Y)
				path.LineTo(x, endY)
			} else if isLast {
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

		// 展开节点的下延线，连接到首个子节点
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

func selectableRowTextStyle(active bool) s.Attr {
	w := s.Weight(400)
	if active {
		w = s.Weight(500)
	}
	return s.Of(
		s.FontSize(interfaceFontSize),
		s.FontWeight(w),
		s.SingleLine(true),
		s.Ellipsis("..."),
		s.Grow(1),
		s.MinWidth(0),
	)
}

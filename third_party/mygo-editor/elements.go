package editor

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// elemKey names an element of the app's in the text: a block by its id,
// or a replacement by where it starts or by its persistent content id.
type elemKey struct {
	block   bool
	content bool
	id      int
	clip    bool
}

// elemNode is an element of the app's the editor placed: made as it came
// into view, its Content run once, and removed as it leaves it. What
// Content made with bindings is owner's, which goes with it, as a List
// row's does (#3046).
type elemNode struct {
	el    ui.Element
	clip  ui.Element
	owner *reactive.Owner
	pass  int
	rect  ui.Rect
}

// newElemNode makes an element with mk in an owner of its own under
// parent, the owner the view was made in: what it makes goes with the
// element (drop), or with the view.
func newElemNode(parent *reactive.Owner, mk func() ui.Element) *elemNode {
	n := &elemNode{}
	run := func() { n.owner = reactive.NewOwner() }
	if parent != nil {
		parent.Run(run)
	} else {
		run()
	}
	n.owner.Run(func() { n.el = mk() })
	return n
}

// drop removes the element, and disposes what its content made.
func (n *elemNode) drop() {
	if n.clip.Valid() {
		n.clip.Remove()
	} else {
		n.el.Remove()
	}
	n.owner.Dispose()
}

// placeElements places the elements of the replacements and the blocks
// in view, making those coming into view and removing those leaving it,
// and measures the blocks, whose heights the lines around them follow.
func (ed *editor) placeElements(h float32) {
	v := &ed.view
	if ed.elems == nil {
		ed.elems = map[elemKey]*elemNode{}
	}
	ed.elemPass++
	if v.contents > 0 || len(v.blocks) > 0 {
		y0, y1 := ed.scrollY, ed.scrollY+float64(h)
		if ed.o.fitContent {
			y0, y1 = ed.shownY[0], ed.shownY[1]
		}
		var placed []placed
		placed = ed.placeReplacements(y0, y1, placed)
		placed = ed.placeBlocks(y0, y1, placed)
		remeasure := false
		for _, p := range placed {
			if p.block {
				if p.blockIndex >= len(v.blocks) {
					continue
				}
				b := &v.blocks[p.blockIndex]
				n := ed.elem(elemKey{block: true, id: b.id}, b.Label, b.Interactive, func(e ui.Element) {
					current := b.Block
					current.owner, current.id = ed, b.id
					b.Content(e, current)
				})
				x := ed.textX - ed.gutterW
				_, bh := n.el.MeasureWithin(p.rect.W, 1e30)
				if bh > 0 && b.rowHeight(v.lineHeight) != bh {
					b.height, b.measured = bh, true
					v.blocksStale = true
					remeasure = true
				}
				rect := ui.Rect{X: ed.gutterW + x, Y: p.rect.Y, W: p.rect.W, H: max(bh, p.rect.H)}
				n.rect = rect
				n.el.Place(rect.X, rect.Y, rect.W, rect.H)
				continue
			}
			r, ok := v.replacementAt(p.start)
			if !ok || r.Content == nil {
				continue
			}
			line := v.text.LineOf(r.Start)
			bounds := ui.Rect{W: ed.r.W, H: h}
			clip := ed.lineClip(line, bounds)
			rect := ui.Rect{X: ed.textX + p.rect.X - ed.scrollX, Y: float32(float64(p.rect.Y) - ed.scrollY), W: p.rect.W, H: p.rect.H}
			clipped := clip != bounds
			visible := rect
			if clipped {
				visible.X = max(rect.X, clip.X)
				visible.W = min(rect.X+rect.W, clip.X+clip.W) - visible.X
				if visible.W <= 0 {
					continue
				}
			}
			key := elemKey{id: r.Start, clip: clipped}
			if r.contentID != 0 {
				key.id, key.content = r.contentID, true
			}
			n := ed.elem(key, r.Label, r.Interactive, func(e ui.Element) { r.Content(e, r) })
			if r.AccessWidth > 0 {
				n.el.Access(func(node *platform.AccessNode) {
					node.Bounds.X += float64(r.AccessLeft)
					node.Bounds.W = float64(r.AccessWidth)
				})
			}
			n.rect = visible
			if clipped {
				n.clip.Place(visible.X, visible.Y, visible.W, visible.H)
				n.el.Place(rect.X-visible.X, 0, rect.W, rect.H)
			} else {
				n.el.Place(rect.X, rect.Y, rect.W, rect.H)
			}
		}
		if remeasure {
			// The lines around the blocks measured move: placed again.
			ed.update()
		}
	}
	for k, n := range ed.elems {
		if n.pass != ed.elemPass {
			n.drop()
			delete(ed.elems, k)
		}
	}
}

// elem returns the element of k, made with content if it is not.
func (ed *editor) elem(k elemKey, label string, interactive bool, content func(e ui.Element)) *elemNode {
	n := ed.elems[k]
	if n == nil {
		var clip ui.Element
		n = newElemNode(ed.owner, func() (el ui.Element) {
			ed.elemBox.Children(func() {
				makeContent := func() {
					el = ui.Box()
					ed.describeElement(el, label, interactive)
					el.Children(func() { content(el) })
				}
				if k.clip {
					clip = ui.Box().Style(style.Overflow(style.Clip)).Placer(placedByEditor{})
					clip.Children(makeContent)
				} else {
					makeContent()
				}
			})
			return el
		})
		n.clip = clip
		ed.elems[k] = n
	}
	n.pass = ed.elemPass
	return n
}

// describeElement gives an element of the app's over the text its role,
// name, and default arrow cursor so non-editable overlays do not inherit
// the editor's text cursor.
func (ed *editor) describeElement(e ui.Element, label string, interactive bool) {
	if label != "" {
		// A picture of what the text says, or what holds the controls
		// that act on it; Content can say otherwise.
		role := ui.RoleImage
		if interactive {
			role = ui.RoleGroup
		}
		e.Role(role).Label(label)
	}
	e.Style(style.Cursor(style.CursorDefault))
}

func (ed *editor) elemAt(x, y float32) bool {
	p := ui.Point{X: x, Y: y}
	for _, n := range ed.elems {
		if n.rect.W > 0 && n.rect.H > 0 && n.rect.Contains(p) {
			return true
		}
	}
	return false
}

// dropElems removes the elements of the blocks, or the replacements, for
// those set anew to make theirs with their Content.
func (ed *editor) dropElems(blocks bool) {
	for k, n := range ed.elems {
		if k.block == blocks {
			n.drop()
			delete(ed.elems, k)
		}
	}
}

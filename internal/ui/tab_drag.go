package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

const (
	tabListGap            float32 = 3
	tabDragThreshold      float32 = 5
	tabDragHysteresis     float32 = 2
	tabDragRubberLimit    float32 = 12
	tabDragEdgeZone       float32 = 32
	tabDragEdgeMaxSpeed   float32 = 380
	tabDragSettlingZIndex         = 3
	tabDragActiveZIndex           = 4
)

var (
	tabSlideSpring = &ui.Transition{
		Position:  true,
		Colors:    true,
		Shadow:    true,
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.14}},
	}

	tabDragStyleTransition = &ui.Transition{
		Colors:    true,
		Shadow:    true,
		Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
	}

	tabDragReleaseSpring = ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.16},
	}

	tabWheelScrollMotion = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.EaseOut,
	}

	tabDragBg = ld("#FFFFFF", "#333333")

	tabDragElevation = s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: appPalette.InnerRimHighlight, Inset: true},
		s.BoxShadow{Y: 2, Blur: 8, Color: appPalette.PopoverShadow1},
	)
)

type tabSlot struct {
	id string
	x  float32
	w  float32
}

type tabDragItem struct {
	el    ui.Element
	dragX *ui.Animated
}

// tabDragController 协调标签条内的弹性拖动排序、边界阻尼与边缘自动滚屏
type tabDragController struct {
	app        *app.App
	stripEl    ui.Element
	scroll     *ui.ScrollState
	items      map[string]*tabDragItem
	draggingID *ui.Signal[string]
	settlingID *ui.Signal[string]

	pressID       string
	pressWinX     float32
	pressContentX float32
	startSlotX    float32
	lastWinX      float32
	scrollTargetX float32
	hasScrollGoal bool
	active        bool
	suppressClick string
	edgeLoop      *ui.FrameLoop
}

func newTabDragController(a *app.App, scroll *ui.ScrollState) *tabDragController {
	return &tabDragController{
		app:        a,
		scroll:     scroll,
		items:      make(map[string]*tabDragItem),
		draggingID: ui.NewSignal(""),
		settlingID: ui.NewSignal(""),
	}
}

func (c *tabDragController) register(id string, item *tabDragItem) {
	c.items[id] = item
}

func (c *tabDragController) unregister(id string, item *tabDragItem) {
	if c.items[id] == item {
		delete(c.items, id)
	}
	if c.pressID == id || c.draggingID.Peek() == id {
		c.finishDrag(false)
	}
	if c.settlingID.Peek() == id {
		c.settlingID.Set("")
	}
}

func (c *tabDragController) isDragging() bool {
	return c.draggingID.Peek() != ""
}

func (c *tabDragController) isDraggingID(id string) bool {
	return c.draggingID.Get() == id
}

func (c *tabDragController) isElevatedID(id string) bool {
	return c.draggingID.Get() == id || c.settlingID.Get() == id
}

func (c *tabDragController) consumeSuppressedClick(id string) bool {
	if c.suppressClick == id {
		c.suppressClick = ""
		return true
	}
	return false
}

func (c *tabDragController) onSettled(id string) {
	if c.settlingID.Peek() == id && c.draggingID.Peek() != id {
		c.settlingID.Set("")
	}
}

// handlePointer 处理单个标签的左键按压、越阈值起拖、换位与弹性松手
func (c *tabDragController) handlePointer(id string, closeEl *ui.Element, ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if pointInElement(closeEl, ev.Window) {
			return
		}
		c.beginPress(id, ev.Window.X)
	case ui.PointerMove:
		if ev.Button != 0 || c.pressID != id {
			return
		}
		c.handleMove(ev.Window.X)
	case ui.PointerRelease, ui.PointerCancel:
		if c.pressID != id {
			return
		}
		c.finishDrag(ev.Kind == ui.PointerRelease)
	}
}

func (c *tabDragController) beginPress(id string, winX float32) {
	c.stopEdgeScroll()
	c.pressID = id
	c.pressWinX = winX
	c.lastWinX = winX
	c.active = false
	c.hasScrollGoal = false
	c.suppressClick = ""
}

func (c *tabDragController) handleMove(winX float32) {
	c.lastWinX = winX
	if !c.active {
		if float32(math.Abs(float64(winX-c.pressWinX))) < tabDragThreshold {
			return
		}
		// 1. 越过位移死区，正式起拖并顺带激活目标标签
		slots, idx, _ := c.measureSlots(c.pressID)
		if idx < 0 {
			return
		}
		item := c.items[c.pressID]
		if item == nil {
			return
		}
		stripLeft := c.stripEl.LayoutBounds().X
		scrollX := c.scroll.X()
		c.active = true
		c.pressContentX = c.pressWinX - stripLeft + scrollX
		// 若标签正处于上一次回弹途中，保留其视觉偏移无缝衔接
		c.startSlotX = slots[idx].x + item.dragX.Peek()
		c.draggingID.Set(c.pressID)
		c.settlingID.Set("")
		if c.app.ActiveTabID.Peek() != c.pressID {
			c.app.SelectTab(c.pressID)
		}
		c.startEdgeScroll()
	}

	scrollX := c.scroll.X()
	if c.hasScrollGoal {
		scrollX = c.scrollTargetX
	}
	c.applyDragAt(winX, scrollX)
}

func (c *tabDragController) applyDragAt(winX, scrollX float32) {
	id := c.pressID
	item := c.items[id]
	if !c.active || item == nil {
		return
	}
	slots, idx, totalW := c.measureSlots(id)
	if idx < 0 {
		return
	}

	// 2. 计算轨道内带橡皮筋阻尼的目标左边缘位置
	stripLeft := c.stripEl.LayoutBounds().X
	curContentX := winX - stripLeft + scrollX
	rawLeft := c.startSlotX + (curContentX - c.pressContentX)
	w := slots[idx].w
	visLeft := rubberClamp(rawLeft, 0, totalW-w, tabDragRubberLimit)
	visRight := visLeft + w

	// 3. 按方向越过邻居中心且留出滞回阈值时实时换位
	for idx+1 < len(slots) {
		next := slots[idx+1]
		if visRight <= next.x+next.w*0.5+tabDragHysteresis {
			break
		}
		if !c.app.MoveTab(idx, idx+1) {
			break
		}
		slots = moveTabSlot(slots, idx, idx+1)
		idx++
	}
	for idx > 0 {
		prev := slots[idx-1]
		if visLeft >= prev.x+prev.w*0.5-tabDragHysteresis {
			break
		}
		if !c.app.MoveTab(idx, idx-1) {
			break
		}
		slots = moveTabSlot(slots, idx, idx-1)
		idx--
	}

	// 4. 用相对新槽位的残差偏移抵消布局变化，保持标签紧贴指针零跳帧
	item.dragX.Jump(visLeft - slots[idx].x)
}

func (c *tabDragController) finishDrag(suppressClick bool) {
	id := c.pressID
	wasActive := c.active
	c.stopEdgeScroll()
	c.pressID = ""
	c.active = false
	c.hasScrollGoal = false

	if !wasActive {
		return
	}
	if suppressClick {
		c.suppressClick = id
	}
	c.draggingID.Set("")
	item := c.items[id]
	if item == nil {
		c.settlingID.Set("")
		return
	}
	if item.dragX.Peek() == 0 {
		c.settlingID.Set("")
		return
	}
	c.settlingID.Set(id)
	item.dragX.Animate(0, tabDragReleaseSpring)
}

func (c *tabDragController) startEdgeScroll() {
	if c.edgeLoop != nil {
		c.edgeLoop.Start()
		return
	}
	c.edgeLoop = ui.OnFrame(func(f ui.Frame) bool {
		if !c.active {
			return false
		}
		maxX := c.scroll.MaxX()
		if maxX <= 0 {
			c.hasScrollGoal = false
			return true
		}
		bounds := c.stripEl.LayoutBounds()
		if bounds.W <= 0 {
			return true
		}
		dt := float32(f.Delta.Seconds())
		if dt <= 0 || dt > 0.1 {
			dt = 1.0 / 60.0
		}
		cur := c.scroll.X()
		if c.hasScrollGoal {
			cur = c.scrollTargetX
		}
		var velocity float32
		leftEdge := bounds.X + tabDragEdgeZone
		rightEdge := bounds.X + bounds.W - tabDragEdgeZone
		if c.lastWinX < leftEdge && cur > 0 {
			ratio := min(1, (leftEdge-c.lastWinX)/tabDragEdgeZone)
			velocity = -tabDragEdgeMaxSpeed * ratio
		} else if c.lastWinX > rightEdge && cur < maxX {
			ratio := min(1, (c.lastWinX-rightEdge)/tabDragEdgeZone)
			velocity = tabDragEdgeMaxSpeed * ratio
		}
		if velocity == 0 {
			c.hasScrollGoal = false
			return true
		}
		next := min(maxX, max(0, cur+velocity*dt))
		if next == cur {
			c.hasScrollGoal = false
			return true
		}
		c.scrollTargetX = next
		c.hasScrollGoal = true
		c.scroll.ScrollTo(next, 0)
		c.applyDragAt(c.lastWinX, next)
		return true
	})
}

func (c *tabDragController) stopEdgeScroll() {
	if c.edgeLoop != nil {
		c.edgeLoop.Stop()
	}
}

func (c *tabDragController) measureSlots(targetID string) ([]tabSlot, int, float32) {
	tabs := c.app.Tabs.Peek()
	if len(tabs) == 0 {
		return nil, -1, 0
	}
	slots := make([]tabSlot, len(tabs))
	var x float32
	targetIdx := -1
	for i, t := range tabs {
		item := c.items[t.ID]
		if item == nil {
			return nil, -1, 0
		}
		w := item.el.LayoutBounds().W
		if w <= 0 {
			return nil, -1, 0
		}
		slots[i] = tabSlot{id: t.ID, x: x, w: w}
		if t.ID == targetID {
			targetIdx = i
		}
		x += w
		if i+1 < len(tabs) {
			x += tabListGap
		}
	}
	return slots, targetIdx, x
}

func moveTabSlot(slots []tabSlot, from, to int) []tabSlot {
	moved := slots[from]
	if from < to {
		copy(slots[from:to], slots[from+1:to+1])
	} else {
		copy(slots[to+1:from+1], slots[to:from])
	}
	slots[to] = moved
	var x float32
	for i := range slots {
		slots[i].x = x
		x += slots[i].w + tabListGap
	}
	return slots
}

// rubberClamp 将位置约束在 [lo, hi] 内，超出时施加平滑橡皮筋阻尼
func rubberClamp(v, lo, hi, limit float32) float32 {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		over := lo - v
		return lo - limit*over/(over+limit*2)
	}
	if v > hi {
		over := v - hi
		return hi + limit*over/(over+limit*2)
	}
	return v
}

func pointInElement(el *ui.Element, p ui.Point) bool {
	if el == nil {
		return false
	}
	b := el.LayoutBounds()
	return b.W > 0 && b.H > 0 && p.X >= b.X && p.X <= b.X+b.W && p.Y >= b.Y && p.Y <= b.Y+b.H
}

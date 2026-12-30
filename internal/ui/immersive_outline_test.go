package ui

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/settings"
)

func TestVisibleTickWindowClamping(t *testing.T) {
	if s, e := visibleTickWindow(5, 2, 10, -1); s != 0 || e != 5 {
		t.Fatalf("small list window = [%d,%d), want [0,5)", s, e)
	}
	if s, e := visibleTickWindow(50, 0, 10, -1); s != 0 || e != 10 {
		t.Fatalf("top boundary window = [%d,%d), want [0,10)", s, e)
	}
	if s, e := visibleTickWindow(50, 25, 10, -1); s != 20 || e != 30 {
		t.Fatalf("middle window = [%d,%d), want [20,30)", s, e)
	}
	if s, e := visibleTickWindow(50, 49, 10, -1); s != 40 || e != 50 {
		t.Fatalf("bottom boundary window = [%d,%d), want [40,50)", s, e)
	}
	if s, e := visibleTickWindow(50, 0, 10, 18); s != 18 || e != 28 {
		t.Fatalf("manual window = [%d,%d), want [18,28)", s, e)
	}
}

func TestImmersiveOutlineLeftTicksAndFocusLens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immersive-lens.md")
	source := "# 第一章 导言\n\n" + strings.Repeat("第一章正文段落。\n\n", 25) +
		"## 第二章 背景\n\n" + strings.Repeat("第二章正文段落。\n\n", 25) +
		"### 第三章 架构设计\n\n" + strings.Repeat("第三章正文段落。\n\n", 25) +
		"## 第四章 细节\n\n" + strings.Repeat("第四章正文段落。\n\n", 25) +
		"# 第五章 总结\n\n" + strings.Repeat("第五章正文段落。\n\n", 25)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) { c.Theme = settings.ThemeLight })

	tt := ui.NewTester(NewView(a), DefaultWindowWidth, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 5
	})

	// 非沉浸模式不显示刻度条
	if _, ok := tt.Find("目录"); ok {
		t.Fatal("immersive outline ticks should not appear outside immersive mode")
	}

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration + 40*time.Millisecond)

	tickBounds, ok := tt.Find("目录")
	if !ok {
		t.Fatal("missing immersive outline ticks in immersive mode")
	}
	if tickBounds.X != 0 {
		t.Fatalf("tick hotzone should anchor to left edge, got bounds %+v", tickBounds)
	}
	if math.Abs(float64(tickBounds.Center().Y-350)) > 2 {
		t.Fatalf("tick strip center Y = %g, want ~350", tickBounds.Center().Y)
	}

	// 验证左侧刻度条实际绘制了非白色像素，且常态不显示任何聚光标题
	img := tt.Image()
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	painted := 0
	for y := int(tickBounds.Y); y < int(tickBounds.Y+tickBounds.H); y++ {
		for x := int(tickBounds.X); x < int(tickBounds.X+tickBounds.W); x++ {
			if img.RGBAAt(x, y) != white {
				painted++
			}
		}
	}
	if painted == 0 {
		t.Fatalf("expected painted tick pixels inside %+v", tickBounds)
	}
	if tt.HasText("第三章 架构设计") {
		t.Fatal("focus lens should remain hidden before hovering ticks")
	}

	// 悬停到第 3 条刻度（索引 2）：仅局部显露第 2、3、4 条，不显露第 1、5 条
	slotY := func(slot int) float32 {
		return tickBounds.Y + tickSlotCenterY(slot)
	}
	tt.MoveTo(ui.Point{X: 16, Y: slotY(2)})
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)

	for _, want := range []string{"第二章 背景", "第三章 架构设计", "第四章 细节"} {
		if !tt.HasText(want) {
			t.Fatalf("expected focus lens to show %q, got texts %q", want, tt.Texts())
		}
	}
	for _, hidden := range []string{"第一章 导言", "第五章 总结"} {
		if tt.HasText(hidden) {
			t.Fatalf("focus lens should not show distant heading %q, got texts %q", hidden, tt.Texts())
		}
	}

	focusBounds, ok := tt.Find("第三章 架构设计")
	if !ok {
		t.Fatal("missing focused heading bounds")
	}
	if math.Abs(float64(focusBounds.Center().Y-slotY(2))) > 2 {
		t.Fatalf("focused title center Y = %g, want ~%g", focusBounds.Center().Y, slotY(2))
	}
	if focusBounds.X < immersiveLensLeftOffset {
		t.Fatalf("focused title should appear to the right of ticks, got %+v", focusBounds)
	}

	// 滑到第 5 条刻度并点击跳转
	tt.MoveTo(ui.Point{X: 16, Y: slotY(4)})
	tt.Advance(immersiveLensMoveMotion.Duration + 40*time.Millisecond)
	if !tt.HasText("第五章 总结") || !tt.HasText("第四章 细节") || tt.HasText("第二章 背景") {
		t.Fatalf("unexpected lens texts at slot 4: %q", tt.Texts())
	}

	tt.ClickAt(ui.Point{X: 16, Y: slotY(4)})
	tt.Advance(outlineScrollMotion.Duration + 50*time.Millisecond)
	tab := a.ActiveTab()
	if got := tab.ActiveHeading.Peek(); got != 4 {
		t.Fatalf("ActiveHeading after tick click = %d, want 4", got)
	}
	if tab.Editor.ScrollY() <= 0 {
		t.Fatalf("expected editor to scroll after clicking tick, got ScrollY=%g", tab.Editor.ScrollY())
	}

	// 移回正文后聚光文字淡出隐藏
	tt.MoveTo(ui.Point{X: 580, Y: 350})
	tt.Advance(immersiveLensFadeMotion.Duration + 50*time.Millisecond)
	if tt.HasText("第五章 总结") {
		t.Fatalf("focus lens should fade out when pointer leaves ticks, got %q", tt.Texts())
	}
	assertNoReactiveIssues(t, tt)
}

func TestImmersiveOutlineScrollSyncTypingAndGutterHide(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immersive-sync.md")
	source := "# 第一章\n\n" + strings.Repeat("段落文本。\n\n", 40) +
		"# 第二章\n\n" + strings.Repeat("段落文本。\n\n", 40)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), DefaultWindowWidth, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 2
	})

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration + 40*time.Millisecond)

	tab := a.ActiveTab()
	if got := tab.ActiveHeading.Peek(); got != 0 {
		t.Fatalf("initial ActiveHeading = %d, want 0", got)
	}

	// 沉浸模式下滚轮向下浏览，实时更新 ActiveHeading 并重绘左侧刻度条
	beforeBounds, ok := tt.Find("目录")
	if !ok {
		t.Fatal("missing tick strip before scroll")
	}
	beforeImg := tt.Image()
	secondLine := tab.Outline.Peek().Items[1].SourceLine - 1
	targetY := float32(tab.Editor.LineTop(secondLine))
	tt.Scroll(ui.Point{X: 580, Y: 350}, 0, targetY+40)
	tt.Advance(readerWheelDuration + 60*time.Millisecond)
	if got := tab.ActiveHeading.Peek(); got != 1 {
		t.Fatalf("ActiveHeading after immersive scroll = %d, want 1", got)
	}
	afterImg := tt.Image()
	changed := 0
	for y := int(beforeBounds.Y); y < int(beforeBounds.Y+beforeBounds.H); y++ {
		for x := int(beforeBounds.X); x < int(beforeBounds.X+beforeBounds.W); x++ {
			if beforeImg.RGBAAt(x, y) != afterImg.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Fatal("expected left tick strip pixels to repaint when ActiveHeading changes on scroll")
	}

	// 悬停显露聚光文字后直接打字，聚光应立即收起；移动鼠标后再恢复
	pt := ui.Point{X: 16, Y: beforeBounds.Y + tickSlotCenterY(1)}
	tt.MoveTo(pt)
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)
	if !tt.HasText("第二章") {
		t.Fatal("expected focus lens open before typing")
	}

	tt.Type("a")
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)
	if tt.HasText("第二章") {
		t.Fatal("focus lens should collapse when user starts typing")
	}

	tt.MoveTo(ui.Point{X: pt.X + 1, Y: pt.Y})
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)
	if !tt.HasText("第二章") {
		t.Fatal("focus lens should reappear after moving pointer on tick strip")
	}

	// 阅读宽度过大导致左侧留白不足时自动隐藏刻度条与聚光
	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) {
		c.ReadingWidth = settings.MaxReadingWidth
	})
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)
	if _, ok := tt.Find("目录"); ok {
		t.Fatal("immersive outline should hide when left gutter is too narrow")
	}

	// 无标题文档在沉浸模式下不渲染刻度条
	plainPath := filepath.Join(t.TempDir(), "plain.md")
	if err := os.WriteFile(plainPath, []byte("纯正文无标题\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) {
		c.ReadingWidth = settings.DefaultReadingWidth
	})
	a.OpenFile(plainPath)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && filepath.Base(tab.Path) == "plain.md"
	})
	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration + 40*time.Millisecond)
	if _, ok := tt.Find("目录"); ok {
		t.Fatal("document without headings should not show immersive outline")
	}
	assertNoReactiveIssues(t, tt)
}

func TestImmersiveOutlineLongDocWheelScrollsTickWindow(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 45; i++ {
		fmt.Fprintf(&b, "## 章节 %02d\n\n正文段落。\n\n", i)
	}
	path := filepath.Join(t.TempDir(), "long-headings.md")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), DefaultWindowWidth, 520)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 45
	})

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration + 40*time.Millisecond)

	tickBounds, ok := tt.Find("目录")
	if !ok {
		t.Fatal("missing tick strip for long document")
	}
	// 停在刻度最顶部槽位，先确认看到“章节 01”，随后在刻度条上向下滚动滚轮应浏览到后续章节且不带动正文
	topPt := ui.Point{X: 16, Y: tickBounds.Y + tickSlotCenterY(0)}
	tt.MoveTo(topPt)
	tt.Advance(immersiveLensFadeMotion.Duration + 40*time.Millisecond)
	if !tt.HasText("章节 01") {
		t.Fatalf("expected top slot to show 章节 01, got %q", tt.Texts())
	}

	scrollBefore := a.ActiveTab().Editor.ScrollY()
	tt.Scroll(topPt, 0, 240)
	tt.Advance(immersiveLensMoveMotion.Duration + 40*time.Millisecond)
	if tt.HasText("章节 01") {
		t.Fatalf("expected tick window to scroll past 章节 01, got %q", tt.Texts())
	}
	if got := a.ActiveTab().Editor.ScrollY(); got != scrollBefore {
		t.Fatalf("scrolling tick strip should not scroll editor: before=%g after=%g", scrollBefore, got)
	}
	assertNoReactiveIssues(t, tt)
}

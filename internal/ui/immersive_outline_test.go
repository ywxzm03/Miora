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

func TestImmersiveOutlineSpringWaveAndReel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "immersive-reel.md")
	source := "# 第一章 导言\n\n" + strings.Repeat("第一章正文段落。\n\n", 18) +
		"## 第二章 背景\n\n" + strings.Repeat("第二章正文段落。\n\n", 18) +
		"### 第三章 架构设计\n\n" + strings.Repeat("第三章正文段落。\n\n", 18) +
		"## 第四章 细节\n\n" + strings.Repeat("第四章正文段落。\n\n", 18) +
		"### 第五章 交互动效\n\n" + strings.Repeat("第五章正文段落。\n\n", 18) +
		"## 第六章 性能\n\n" + strings.Repeat("第六章正文段落。\n\n", 18) +
		"# 第七章 总结\n\n" + strings.Repeat("第七章正文段落。\n\n", 18)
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
		return tab != nil && len(tab.Outline.Peek().Items) == 7
	})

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
	if tt.HasText("第四章 细节") {
		t.Fatal("reel should remain hidden before hovering ticks")
	}

	slotY := func(slot int) float32 {
		return tickBounds.Y + tickSlotCenterY(slot)
	}

	// 悬停到第 4 条刻度（索引 3）：羽化卷轴展示围绕中心窗口，不展示远处第 1 / 第 7 条
	tt.MoveTo(ui.Point{X: 18, Y: slotY(3)})
	tt.Advance(240 * time.Millisecond)

	for _, want := range []string{"第三章 架构设计", "第四章 细节", "第五章 交互动效"} {
		if !tt.HasText(want) {
			t.Fatalf("expected reel to show %q, got texts %q", want, tt.Texts())
		}
	}
	for _, hidden := range []string{"第一章 导言", "第七章 总结"} {
		if tt.HasText(hidden) {
			t.Fatalf("reel should not mount distant heading %q, got texts %q", hidden, tt.Texts())
		}
	}

	// 同一槽内仅微移 4px，波形与卷轴立即连续响应（无 12px 量化死区）
	beforeMicro := tt.Image()
	tt.MoveTo(ui.Point{X: 18, Y: slotY(3) + 4})
	tt.Advance(48 * time.Millisecond)
	afterMicro := tt.Image()
	microDiff := 0
	for y := int(tickBounds.Y); y < int(tickBounds.Y+tickBounds.H); y++ {
		for x := int(tickBounds.X); x < int(tickBounds.X+tickBounds.W); x++ {
			if beforeMicro.RGBAAt(x, y) != afterMicro.RGBAAt(x, y) {
				microDiff++
			}
		}
	}
	if microDiff == 0 {
		t.Fatal("expected continuous wave repaint on sub-slot 4px pointer movement")
	}

	// 滑到第 7 条刻度并点击跳转
	tt.MoveTo(ui.Point{X: 18, Y: slotY(6)})
	tt.Advance(220 * time.Millisecond)
	if !tt.HasText("第七章 总结") {
		t.Fatalf("expected reel to show 第七章 总结 at last slot, got %q", tt.Texts())
	}

	tt.ClickAt(ui.Point{X: 18, Y: slotY(6)})
	tt.Advance(outlineScrollMotion.Duration + 50*time.Millisecond)
	tab := a.ActiveTab()
	if got := tab.ActiveHeading.Peek(); got != 6 {
		t.Fatalf("ActiveHeading after tick click = %d, want 6", got)
	}
	if tab.Editor.ScrollY() <= 0 {
		t.Fatalf("expected editor to scroll after clicking tick, got ScrollY=%g", tab.Editor.ScrollY())
	}

	// 离开后阻尼回落：先柔和衰减，完全收敛后聚光消失
	tt.MoveTo(ui.Point{X: 580, Y: 350})
	tt.Advance(400 * time.Millisecond)
	if tt.HasText("第七章 总结") {
		t.Fatalf("reel should fade out after pointer leaves ticks, got %q", tt.Texts())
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

	pt := ui.Point{X: 18, Y: beforeBounds.Y + tickSlotCenterY(1)}
	tt.MoveTo(pt)
	tt.Advance(immersiveLensFadeMotion.Duration + 60*time.Millisecond)
	if !tt.HasText("第二章") {
		t.Fatal("expected reel open before typing")
	}

	tt.Type("a")
	tt.Advance(immersiveLensFadeMotion.Duration + 60*time.Millisecond)
	if tt.HasText("第二章") {
		t.Fatal("reel should collapse when user starts typing")
	}

	tt.MoveTo(ui.Point{X: pt.X + 1, Y: pt.Y})
	tt.Advance(immersiveLensFadeMotion.Duration + 60*time.Millisecond)
	if !tt.HasText("第二章") {
		t.Fatal("reel should reappear after moving pointer on tick strip")
	}

	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) {
		c.ReadingWidth = settings.MaxReadingWidth
	})
	tt.Advance(immersiveLensFadeMotion.Duration + 60*time.Millisecond)
	if _, ok := tt.Find("目录"); ok {
		t.Fatal("immersive outline should hide when left gutter is too narrow")
	}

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
	topPt := ui.Point{X: 18, Y: tickBounds.Y + tickSlotCenterY(0)}
	tt.MoveTo(topPt)
	tt.Advance(immersiveLensFadeMotion.Duration + 60*time.Millisecond)
	if !tt.HasText("章节 01") {
		t.Fatalf("expected top slot to show 章节 01, got %q", tt.Texts())
	}

	scrollBefore := a.ActiveTab().Editor.ScrollY()
	tt.Scroll(topPt, 0, 240)
	tt.Advance(220 * time.Millisecond)
	if tt.HasText("章节 01") {
		t.Fatalf("expected tick window to scroll past 章节 01, got %q", tt.Texts())
	}
	if got := a.ActiveTab().Editor.ScrollY(); got != scrollBefore {
		t.Fatalf("scrolling tick strip should not scroll editor: before=%g after=%g", scrollBefore, got)
	}
	assertNoReactiveIssues(t, tt)
}

func TestImmersiveOutlineDarkSweepNoLightFallbackFlicker(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "## 章节 %02d\n\n正文段落。\n\n", i)
	}
	path := filepath.Join(t.TempDir(), "dark-sweep.md")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	a.UpdateGeneralConfig(func(c *settings.GeneralConfig) { c.Theme = settings.ThemeDark })

	tt := ui.NewTester(NewView(a), DefaultWindowWidth, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 12
	})

	a.ToggleImmersiveMode()
	tt.Advance(workspaceMotion.Duration + 40*time.Millisecond)

	tickBounds, ok := tt.Find("目录")
	if !ok {
		t.Fatal("missing immersive outline ticks in dark mode")
	}

	// 连续扫过超过全局 LightDark 上限（224）的帧步，校验深色刻度始终高亮，不回退成浅色深灰导致闪烁
	topY := tickBounds.Y + tickSlotCenterY(0)
	bottomY := tickBounds.Y + tickSlotCenterY(11)
	for step := range 260 {
		frac := float32(step%130) / 129.0
		if step >= 130 {
			frac = 1 - frac
		}
		y := topY + (bottomY-topY)*frac
		tt.MoveTo(ui.Point{X: 18, Y: y})
		tt.Advance(16 * time.Millisecond)
	}

	// 停在第 6 条刻度并稳定后，刻度中心像素应明显亮于背景（绝不是浅色主题的 #2C2C31）
	targetY := tickBounds.Y + tickSlotCenterY(5)
	tt.MoveTo(ui.Point{X: 18, Y: targetY})
	tt.Advance(220 * time.Millisecond)
	img := tt.Image()
	var maxLuma uint8
	for y := int(targetY) - 2; y <= int(targetY)+2; y++ {
		for x := int(immersiveTickLeftInset); x < int(immersiveTickLeftInset)+24; x++ {
			c := img.RGBAAt(x, y)
			if c.R > maxLuma {
				maxLuma = c.R
			}
		}
	}
	if maxLuma < 200 {
		t.Fatalf("dark hovered tick peak luminance = %d, want >= 200 (must not fall back to light color)", maxLuma)
	}
	assertNoReactiveIssues(t, tt)
}

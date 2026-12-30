package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/platform"
	"github.com/ywxzm03/Miora/internal/settings"
)

func TestFileFooterMenusFollowThemeAndLightOverride(t *testing.T) {
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.SetDark(true)
	tt.SetSystemMenus(true)
	a.OpenFolderPath(t.TempDir())
	waitApp(t, tt, func() bool { return a.HasRoots.Peek() && tt.HasText("文件") })

	checkMenuBg := func(want color.RGBA) {
		t.Helper()
		for _, label := range []string{"导入与新建", "最近打开", "文件操作"} {
			tt.MoveTo(ui.Point{X: 100, Y: 680})
			button, ok := tt.Find(label)
			if !ok {
				t.Fatalf("missing button %q", label)
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			menu, ok := tt.AccessByRole(ui.RoleMenu, label)
			if !ok || tt.SystemMenu() != nil {
				t.Fatalf("%q did not open an in-app menu", label)
			}
			if menu.Bounds.Y+menu.Bounds.H > button.Y {
				t.Fatalf("%q menu bounds %+v are not above button %+v", label, menu.Bounds, button)
			}
			frame := tt.Image()
			x, y := int(menu.Bounds.X+menu.Bounds.W/2), int(menu.Bounds.Y)+3
			if pixel := frame.RGBAAt(x, y); pixel != want {
				t.Fatalf("%q menu background = %v, want %v", label, pixel, want)
			}
			tt.Key(0, ui.KeyEscape)
		}
	}

	darkBg := mioraDarkUITheme.Resolve(appPalette.SurfaceElevated)
	checkMenuBg(color.RGBA{R: darkBg.R, G: darkBg.G, B: darkBg.B, A: darkBg.A})

	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Theme = settings.ThemeLight })
	tt.Frame()
	checkMenuBg(color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func TestFileFooterPinnedWhenEmptyAndThreePartMenus(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "CSAPP")
	other := filepath.Join(dir, "其他笔记")
	createdFolder := filepath.Join(t.TempDir(), "自选文件夹")
	createdFile := filepath.Join(t.TempDir(), "自选文件.md")
	for _, path := range []string{root, other, createdFolder} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dialogs := &blankMenuDialogs{
		paths:    map[string]string{"新建文件夹": createdFolder},
		savePath: createdFile,
	}
	a := app.New(app.Config{Dialogs: dialogs})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.Frame()

	// 空态时跳过欢迎页，底栏三段按钮常驻显示
	for _, label := range []string{"导入与新建", "最近打开", "文件操作"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("empty workspace should keep %q visible", label)
		}
	}
	if err := tt.Click("最近打开"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("暂无最近打开") || tt.HasText("打开文件夹…") {
		t.Fatalf("empty recent menu should show placeholder only, got %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)

	// 打开目录后，底栏恢复悬停下部 1/3 显隐
	a.OpenFolderPath(other)
	a.OpenFolderPath(root)
	waitApp(t, tt, func() bool { return tt.HasText("CSAPP") && tt.HasText("其他笔记") })

	const (
		footerAdd     = "导入与新建"
		footerRecent  = "最近打开"
		footerActions = "文件操作"
	)
	moveToFooter := func() {
		t.Helper()
		tt.MoveTo(ui.Point{X: 180, Y: 687})
		waitApp(t, tt, func() bool { return tt.HasText(footerActions) })
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	chooseFrom := func(menuLabel, itemLabel string) {
		t.Helper()
		moveToFooter()
		click(menuLabel)
		bounds, ok := tt.Find(itemLabel)
		if !ok {
			t.Fatalf("missing action %q in %q: %q", itemLabel, menuLabel, tt.Texts())
		}
		tt.MoveTo(bounds.Center())
		click(itemLabel)
	}

	tt.MoveTo(ui.Point{X: 180, Y: 450})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should stay hidden above the lower third")
	}
	tt.MoveTo(ui.Point{X: 180, Y: 500})
	if !tt.HasText(footerActions) {
		t.Fatal("file toolbar should show in the lower third")
	}
	tt.Resize(1080, 800)
	tt.Frame()
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should hide when resizing puts the pointer above the lower third")
	}
	tt.Resize(1080, 700)
	tt.MoveTo(ui.Point{X: 560, Y: 390})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should hide after leaving the footer")
	}

	// 验证左侧 + 菜单项（导入文件夹、导入文件、新建文件夹、新建文件）
	moveToFooter()
	click(footerAdd)
	for _, want := range []string{"导入文件夹…", "导入文件…", "新建文件夹", "新建文件"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("missing %q in add menu: %q", want, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEscape)

	// 通过 + 菜单新建文件夹与文件走路径选择器，不写入当前选中的 CSAPP 目录
	chooseFrom(footerAdd, "新建文件夹")
	waitApp(t, tt, func() bool { return tt.HasText("自选文件夹") })
	chooseFrom(footerAdd, "新建文件")
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "自选文件.md" })
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("selected CSAPP folder should stay empty, entries=%v err=%v", entries, err)
	}

	// 验证右侧 ⋮ 菜单仅保留打开/导出/设置，不含新建、复制路径与打开于访达
	moveToFooter()
	click(footerActions)
	for _, removed := range []string{"新建文件", "新建文件夹", "复制路径", "复制相对路径", platform.FileManagerActionLabel()} {
		if tt.HasText(removed) {
			t.Fatalf("actions menu should not contain %q: %q", removed, tt.Texts())
		}
	}
	for _, item := range []struct {
		label string
		mods  ui.Modifiers
		key   ui.Key
	}{
		{"打开文件", ui.Cmd, ui.KeyO},
		{"打开文件夹", ui.Cmd | ui.Shift, ui.KeyO},
		{"设置", ui.Cmd, ui.KeyComma},
	} {
		row, ok := tt.AccessByRole(ui.RoleMenuItem, item.label)
		shortcut, shown := tt.Find(ui.ShortcutText(item.mods, item.key))
		if !ok || !shown || shortcut.X < row.Bounds.X || shortcut.X+shortcut.W > row.Bounds.X+row.Bounds.W ||
			shortcut.Center().X <= row.Bounds.Center().X ||
			shortcut.Center().Y < row.Bounds.Y || shortcut.Center().Y > row.Bounds.Y+row.Bounds.H {
			t.Fatalf("shortcut is missing from the right side of %q: row %+v, shortcut %+v", item.label, row.Bounds, shortcut)
		}
	}
	tt.Key(0, ui.KeyEscape)

	// 验证中间「最近打开」菜单只列历史项，不含打开文件夹/文件选项
	moveToFooter()
	click(footerRecent)
	if tt.HasText("打开文件夹…") || tt.HasText("打开文件…") {
		t.Fatalf("recent menu should not contain open actions: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)

	tt.MoveTo(ui.Point{X: 120, Y: 40})
	click("切换侧栏视图")
	tt.MoveTo(ui.Point{X: 180, Y: 687})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar appeared on the outline page")
	}
	assertNoReactiveIssues(t, tt)
}

func TestFooterMenuCloseRestoresSelectedFileTreeFocus(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("a.md") && tt.HasText("b.md") })
	if err := tt.Click("a.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "a.md" })

	for _, label := range []string{"导入与新建", "最近打开", "文件操作"} {
		tt.MoveTo(ui.Point{X: 180, Y: 687})
		waitApp(t, tt, func() bool { return tt.HasText(label) })
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		menu, ok := tt.AccessByRole(ui.RoleMenu, label)
		if !ok || !menu.Focused {
			t.Fatalf("%q menu did not take keyboard focus", label)
		}
		tt.Key(0, ui.KeyEscape)
		waitApp(t, tt, func() bool { return fileTreeRowFocused(tt, "a.md") })
	}

	assertNoReactiveIssues(t, tt)
}

func TestFileFooterRevealAndHideMotion(t *testing.T) {
	dir := t.TempDir()
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return a.HasRoots.Peek() })
	tt.Advance(220 * time.Millisecond)

	// Enter: footer rises smoothly from below into its resting position.
	tt.MoveTo(ui.Point{X: 120, Y: 680})
	if !tt.Animating() {
		t.Fatal("revealing the file footer should animate")
	}
	tt.Advance(40 * time.Millisecond)
	mid, ok := tt.Find("最近打开")
	if !ok {
		t.Fatal("missing footer button during reveal")
	}
	tt.Advance(220 * time.Millisecond)
	settled, ok := tt.Find("最近打开")
	if !ok {
		t.Fatal("missing footer button after reveal")
	}
	if mid.Y <= settled.Y {
		t.Fatalf("footer should glide upward on reveal: mid.Y=%g settled.Y=%g", mid.Y, settled.Y)
	}

	// Exit: leaving lower third starts an exit animation rather than snapping away.
	tt.MoveTo(ui.Point{X: 120, Y: 200})
	if tt.HasText("最近打开") {
		t.Fatal("exiting footer should be hidden from accessibility/text queries immediately")
	}
	if !tt.Animating() {
		t.Fatal("hiding the file footer should animate out")
	}

	// Re-entering mid-exit smoothly revives the footer without snapping to the end.
	tt.Advance(60 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 120, Y: 680})
	revived, ok := tt.Find("最近打开")
	if !ok {
		t.Fatal("footer did not revive on re-hover")
	}
	if revived.Y <= settled.Y {
		t.Fatalf("revived footer should return from its mid-exit offset: revived.Y=%g settled.Y=%g", revived.Y, settled.Y)
	}
	tt.Advance(220 * time.Millisecond)
	if end, _ := tt.Find("最近打开"); end.Y != settled.Y {
		t.Fatalf("revived footer did not settle back: got %g, want %g", end.Y, settled.Y)
	}

	// ReduceMotion settles vertical offset immediately.
	tt.SetReduceMotion(true)
	tt.MoveTo(ui.Point{X: 120, Y: 200})
	tt.Advance(220 * time.Millisecond)
	tt.MoveTo(ui.Point{X: 120, Y: 680})
	tt.Frame()
	if reduced, ok := tt.Find("最近打开"); !ok || reduced.Y != settled.Y {
		t.Fatalf("reduced-motion footer reveal = %+v (ok=%v), want Y=%g", reduced, ok, settled.Y)
	}

	assertNoReactiveIssues(t, tt)
}

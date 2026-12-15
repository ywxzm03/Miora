package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
	"mdx/internal/settings"
)

func TestFileFooterMenusFollowThemeAndLightOverride(t *testing.T) {
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	tt.SetDark(true)
	tt.SetSystemMenus(true)
	a.OpenFolderPath(t.TempDir())
	waitApp(t, tt, func() bool { return a.WorkspaceRoot.Peek() != "" && tt.HasText("文件") })

	checkMenuBg := func(want color.RGBA) {
		t.Helper()
		for _, label := range []string{"切换文件夹", "文件操作"} {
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

	darkBg := mdxDarkUITheme.Resolve(appPalette.SurfaceElevated)
	checkMenuBg(color.RGBA{R: darkBg.R, G: darkBg.G, B: darkBg.B, A: darkBg.A})

	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.Theme = settings.ThemeLight })
	tt.Frame()
	checkMenuBg(color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

func TestFileFooterHoverMenusAndWorkspaceActions(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "CSAPP")
	other := filepath.Join(dir, "其他笔记")
	for _, path := range []string{root, other} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFolderPath(other)
	a.OpenFolderPath(root)
	waitApp(t, tt, func() bool { return tt.HasText("CSAPP") })

	const footerActions = "文件操作"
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
	chooseAction := func(label string) {
		t.Helper()
		moveToFooter()
		click(footerActions)
		bounds, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing action %q: %q", label, tt.Texts())
		}
		tt.MoveTo(bounds.Center())
		click(label)
	}

	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should be hidden before hover")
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
	tt.MoveTo(ui.Point{X: 180, Y: 450})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should hide when moving back above the lower third")
	}
	moveToFooter()
	saveScreenshot(t, tt, "file-footer-hover")
	tt.MoveTo(ui.Point{X: 560, Y: 390})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar should hide after leaving the footer")
	}

	moveToFooter()
	click("切换文件夹")
	click("其他笔记")
	waitApp(t, tt, func() bool { return filepath.Base(a.WorkspaceRoot.Peek()) == "其他笔记" })
	moveToFooter()
	click("切换文件夹")
	click("CSAPP")
	waitApp(t, tt, func() bool { return filepath.Base(a.WorkspaceRoot.Peek()) == "CSAPP" })

	chooseAction("新建文件夹")
	waitApp(t, tt, func() bool { return tt.HasText("Untitled") })
	chooseAction("新建文件")
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "Untitled.md" })

	chooseAction("复制相对路径")
	if got := tt.Clipboard(); got != filepath.Join("Untitled", "Untitled.md") {
		t.Fatalf("relative path clipboard = %q", got)
	}
	chooseAction("复制路径")
	want, err := fileio.CanonicalPath(filepath.Join(root, "Untitled", "Untitled.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != want {
		t.Fatalf("absolute path clipboard = %q, want %q", got, want)
	}
	if err := tt.Focus("Code editor"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != want {
		t.Fatalf("copy path shortcut from editor = %q, want %q", got, want)
	}

	moveToFooter()
	click(footerActions)
	saveScreenshot(t, tt, "file-footer-actions")
	for _, item := range []struct {
		label string
		mods  ui.Modifiers
		key   ui.Key
	}{
		{"打开文件", ui.Cmd, ui.KeyO},
		{"打开文件夹", ui.Cmd | ui.Shift, ui.KeyO},
		{"复制路径", ui.Cmd | ui.Shift, ui.KeyC},
	} {
		row, ok := tt.AccessByRole(ui.RoleMenuItem, item.label)
		shortcut, shown := tt.Find(ui.ShortcutText(item.mods, item.key))
		if !ok || !shown || shortcut.X <= row.Bounds.Center().X ||
			shortcut.Center().Y < row.Bounds.Y || shortcut.Center().Y > row.Bounds.Y+row.Bounds.H {
			t.Fatalf("shortcut is missing from the right side of %q: row %+v, shortcut %+v", item.label, row.Bounds, shortcut)
		}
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

	for _, label := range []string{"切换文件夹", "文件操作"} {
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

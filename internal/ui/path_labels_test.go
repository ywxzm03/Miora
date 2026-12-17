package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

func TestLongPathLabels(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"归档-" + strings.Repeat("跨平台笔记", 8), strings.Repeat("历史资料", 10)} {
		parent = filepath.Join(parent, name)
	}
	folder := "研发资料-" + strings.Repeat("阅读器界面", 12) + "归档"
	root := filepath.Join(parent, folder)
	short := filepath.Join(parent, "笔记")
	for _, dir := range []string{root, short} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	title := strings.Repeat("文件路径与标签样式", 8) + "收尾章.md"
	file := filepath.Join(root, title)
	if err := os.WriteFile(file, []byte("# UI 验收\n\n使用超长文件名与深层目录检查标题省略。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	a.RecentItems.Set([]app.RecentItem{
		{Path: root, IsDir: true},
		{Path: short, IsDir: true},
	})
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)

	a.OpenFolderPath(root)
	waitApp(t, tt, func() bool { return a.HasRoots.Peek() })
	tt.MoveTo(ui.Point{X: 130, Y: 745})

	t.Run("recent-menu", func(t *testing.T) {
		if err := tt.Click("最近打开"); err != nil {
			t.Fatal(err)
		}
		menu, ok := tt.AccessByRole(ui.RoleMenu, "最近打开")
		if !ok || math.Abs(float64(menu.Bounds.W-204)) > 0.5 {
			t.Errorf("recent menu width = %g, want 204 DIPs", menu.Bounds.W)
		}
		tt.Key(0, ui.KeyEscape)
		a.RecentItems.Set([]app.RecentItem{{Path: string(filepath.Separator) + "笔记", IsDir: true}})
		tt.MoveTo(ui.Point{X: 130, Y: 745})
		if err := tt.Click("最近打开"); err != nil {
			t.Fatal(err)
		}
		shortMenu, ok := tt.AccessByRole(ui.RoleMenu, "最近打开")
		if !ok || math.Abs(float64(shortMenu.Bounds.W-menu.Bounds.W)) > 0.5 {
			t.Errorf("recent menu width changed with its content: short=%+v long=%+v", shortMenu.Bounds, menu.Bounds)
		}
		tt.Key(0, ui.KeyEscape)
	})

	t.Run("tab", func(t *testing.T) {
		a.OpenFile(file)
		waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
		display := func() (string, ui.Rect) {
			t.Helper()
			rect, ok := tt.Find("标签 " + title)
			if !ok {
				t.Fatal("missing tab label with full filename")
			}
			for _, text := range tt.Texts() {
				if strings.HasSuffix(text, "...收尾章.md") && strings.HasPrefix(text, "文件") {
					return text, rect
				}
			}
			t.Error("missing tab title with a retained three-character suffix")
			return "", rect
		}
		a.ToggleSidebarOpen()
		tt.Advance(workspaceMotion.Duration)
		tt.Resize(1160, 760)
		tt.MoveTo(ui.Point{X: 1130, Y: 16})
		wideText, wide := display()
		tt.Resize(700, 600)
		tt.MoveTo(ui.Point{X: 670, Y: 16})
		narrowText, narrow := display()
		if wide.W > 1160*0.78+0.5 || narrow.W > 700*0.78+0.5 || len(narrowText) >= len(wideText) {
			t.Errorf("tab did not narrow with window: wide=%+v %q narrow=%+v %q", wide, wideText, narrow, narrowText)
		}
		close, closeOK := tt.Find("关闭 " + title)
		controls, controlsOK := tt.Find("切换侧边栏")
		if !closeOK || !controlsOK || close.X+close.W > controls.X {
			t.Errorf("close button overlaps header controls: close=%+v controls=%+v", close, controls)
		}
	})
	assertNoReactiveIssues(t, tt)
}

package ui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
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
	a.RecentDirs.Set([]string{root, short})
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)

	t.Run("welcome", func(t *testing.T) {
		row, ok := tt.Find(root)
		text, textOK := tt.Find(folder)
		if !ok || !textOK || text.X+text.W > row.X+row.W-38 {
			t.Errorf("recent folder title overlaps the chevron area: title=%+v row=%+v", text, row)
		}
		tt.MoveTo(row.Center())
		frame := tt.Image()
		x := int(row.X + row.W + 1)
		y := int(row.Y)
		bg := frame.RGBAAt(x, y)
		for dy := range int(row.H) {
			if frame.RGBAAt(x, y+dy) != bg {
				t.Error("recent folder text paints past the row's right edge")
				break
			}
		}
		previewScreenshot(t, tt, "long-path-01-welcome")
	})
	if err := tt.Click(root); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.WorkspaceRoot.Peek() != "" })
	tt.MoveTo(ui.Point{X: 130, Y: 745})
	t.Run("footer", func(t *testing.T) {
		button, ok := tt.Find("切换文件夹")
		if !ok {
			t.Fatal("missing folder switcher")
		}
		frame := tt.Image()
		left, right := int(button.X), int(button.X+button.W)
		y := int(button.Center().Y)
		bg := frame.RGBAAt(left+2, y)
		first, last := right, left
		for dy := -8; dy <= 8; dy++ {
			for x := left + 2; x < right-2; x++ {
				if frame.RGBAAt(x, y+dy) != bg {
					first, last = min(first, x), max(last, x)
				}
			}
		}
		if first >= last || first-left < 10 || right-last < 10 || math.Abs(float64(first+last-left-right)) > 5 {
			t.Errorf("footer text pixels are not centered inside the button: text=%d–%d button=%d–%d", first, last, left, right)
		}
		previewScreenshot(t, tt, "long-path-02-footer")
	})
	t.Run("folder-menu", func(t *testing.T) {
		if err := tt.Click("切换文件夹"); err != nil {
			t.Fatal(err)
		}
		menu, ok := tt.AccessByRole(ui.RoleMenu, "切换文件夹")
		if !ok || math.Abs(float64(menu.Bounds.W-204)) > 0.5 {
			t.Errorf("folder menu width = %g, want 204 DIPs", menu.Bounds.W)
		}
		previewScreenshot(t, tt, "long-path-03-folder-menu")
		tt.Key(0, ui.KeyEscape)
		a.RecentDirs.Set([]string{string(filepath.Separator) + "笔记"})
		tt.MoveTo(ui.Point{X: 130, Y: 745})
		if err := tt.Click("切换文件夹"); err != nil {
			t.Fatal(err)
		}
		shortMenu, ok := tt.AccessByRole(ui.RoleMenu, "切换文件夹")
		if !ok || math.Abs(float64(shortMenu.Bounds.W-menu.Bounds.W)) > 0.5 {
			t.Errorf("folder menu width changed with its content: short=%+v long=%+v", shortMenu.Bounds, menu.Bounds)
		}
		previewScreenshot(t, tt, "long-path-06-folder-menu-short")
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
		previewScreenshot(t, tt, "long-path-04-tab-wide")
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
		previewScreenshot(t, tt, "long-path-05-tab-narrow")
	})
	assertNoReactiveIssues(t, tt)
}

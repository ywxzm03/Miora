package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
)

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
	moveToFooter()
	previewScreenshot(t, tt, "file-footer-hover")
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
	tt.Type("参考资料")
	click("创建")
	waitApp(t, tt, func() bool { return tt.HasText("参考资料") })
	chooseAction("新建文件")
	tt.Type("Chapter-01")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "Chapter-01.md" })

	chooseAction("复制相对路径")
	if got := tt.Clipboard(); got != "Chapter-01.md" {
		t.Fatalf("relative path clipboard = %q", got)
	}
	chooseAction("复制路径")
	want, err := fileio.CanonicalPath(filepath.Join(root, "Chapter-01.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != want {
		t.Fatalf("absolute path clipboard = %q, want %q", got, want)
	}

	moveToFooter()
	click(footerActions)
	previewScreenshot(t, tt, "file-footer-actions")
	for _, label := range []string{"打开文件", "打开文件夹"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing %q", label)
		}
	}
	tt.Key(0, ui.KeyEscape)
	click("切换侧栏视图")
	tt.MoveTo(ui.Point{X: 180, Y: 687})
	if tt.HasText(footerActions) {
		t.Fatal("file toolbar appeared on the outline page")
	}
	assertNoReactiveIssues(t, tt)
}

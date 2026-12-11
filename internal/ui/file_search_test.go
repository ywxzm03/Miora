package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestFileSearchTypingAndOpeningResult(t *testing.T) {
	dir := t.TempDir()
	const nested = "课程"
	const target = "Chapter-08 算法 [v2].md"
	const other = "Chapter-09 算法.md"
	if err := os.Mkdir(filepath.Join(dir, nested), 0o755); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(dir, nested, target)
	for _, path := range []string{deep, filepath.Join(dir, other)} {
		if err := os.WriteFile(path, []byte("# 文档\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText(nested) && tt.HasText(other) })
	if tt.HasText(target) {
		t.Fatal("nested file should begin in a collapsed folder")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}

	tt.Type("ALGORITHM 算法")
	waitApp(t, tt, func() bool { return tt.HasText("无匹配结果") })
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("[v2] chapter-08")
	waitApp(t, tt, func() bool { return tt.HasText(target) && tt.HasText(nested) && !tt.HasText(other) })

	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	waitApp(t, tt, func() bool { return tt.HasText(nested) && tt.HasText(other) && !tt.HasText(target) })

	tt.Type("08 算法")
	waitApp(t, tt, func() bool { return tt.HasText(target) && !tt.HasText(other) })
	if err := tt.Click(target); err != nil {
		t.Fatal(err)
	}
	canonical, err := filepath.EvalSymlinks(deep)
	if err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && tab.Path == canonical
	})
	assertNoReactiveIssues(t, tt)
}

package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/fileio"
)

func TestRemoveRecentItemFromFooterMenu(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("文件夹目录", 12)
	dir := filepath.Join(parent, strings.Repeat("长期归档", 16), name)
	other := filepath.Join(parent, "笔记")
	for _, path := range []string{dir, other} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	store := fileio.NewRecentFileStore(filepath.Join(parent, "recent.json"))
	if err := store.Save([]string{dir, other}); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{Recent: store})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)

	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return a.HasRoots.Peek() })
	tt.MoveTo(ui.Point{X: 130, Y: 745})
	if err := tt.Click("最近打开"); err != nil {
		t.Fatal(err)
	}

	ft := func(label string) ui.Rect {
		t.Helper()
		bounds, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		return bounds
	}
	row := ft(name)
	removeLabel := "从最近打开移除 " + dir
	if _, ok := tt.Find(removeLabel); ok {
		t.Fatal("remove action is visible before hovering trailing area")
	}
	tt.MoveTo(row.Center())
	if _, ok := tt.Find(removeLabel); ok {
		t.Fatal("remove action is visible at row center")
	}
	right := ui.Point{X: row.X + row.W - 24, Y: row.Center().Y}
	tt.MoveTo(right)
	ft(removeLabel)

	if err := tt.Click(removeLabel); err != nil {
		t.Fatal(err)
	}
	got := a.RecentItems.Peek()
	if len(got) != 1 || got[0].Path != other {
		t.Fatalf("recent items = %+v, want [%s]", got, other)
	}
	if _, ok := tt.AccessByRole(ui.RoleMenu, "最近打开"); !ok {
		t.Fatal("removing recent item closed the menu")
	}
	waitApp(t, tt, func() bool {
		paths, err := store.Load()
		return err == nil && slices.Equal(paths, []string{other})
	})
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("removing history affected the folder on disk: %v", err)
	}

	last := ft("笔记")
	tt.MoveTo(ui.Point{X: last.X + last.W - 24, Y: last.Center().Y})
	if err := tt.Click("从最近打开移除 " + other); err != nil {
		t.Fatal(err)
	}
	if len(a.RecentItems.Peek()) != 0 {
		t.Fatal("last entry was not removed")
	}
	if !tt.HasText("暂无最近打开") {
		t.Fatalf("empty recent menu should show placeholder, got %q", tt.Texts())
	}
	waitApp(t, tt, func() bool {
		paths, err := store.Load()
		return err == nil && len(paths) == 0
	})
	assertNoReactiveIssues(t, tt)
}

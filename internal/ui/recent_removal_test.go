package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
)

func TestRemoveRecentFolderFromWelcomeAndFolderMenu(t *testing.T) {
	for _, inMenu := range []bool{false, true} {
		surface := "welcome"
		if inMenu {
			surface = "folder-menu"
		}
		t.Run(surface, func(t *testing.T) {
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

			rowLabel, rightInset, wantRoot := dir, float32(44), ""
			if inMenu {
				a.OpenFolderPath(dir)
				waitApp(t, tt, func() bool { return a.WorkspaceRoot.Peek() == dir })
				tt.MoveTo(ui.Point{X: 130, Y: 745})
				if err := tt.Click("切换文件夹"); err != nil {
					t.Fatal(err)
				}
				rowLabel, rightInset, wantRoot = name, 24, dir
			}
			ft := func(label string) ui.Rect {
				t.Helper()
				bounds, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing %q", label)
				}
				return bounds
			}
			row := ft(rowLabel)
			label := "从最近打开移除 " + dir
			listPosition := func() float32 {
				if inMenu {
					menu, ok := tt.AccessByRole(ui.RoleMenu, "切换文件夹")
					if !ok {
						t.Fatal("folder menu closed during animation")
					}
					return menu.Bounds.Y
				}
				return -ft(other).Y
			}
			assertHidden := func() {
				t.Helper()
				if _, ok := tt.Find(label); ok {
					t.Fatal("remove action is visible away from the trailing area")
				}
			}
			assertHidden()
			tt.MoveTo(row.Center())
			assertHidden()
			if !inMenu {
				tt.MoveTo(ui.Point{X: row.X + row.W - 20, Y: row.Center().Y})
				assertHidden()
			}
			right := ui.Point{X: row.X + row.W - rightInset, Y: row.Center().Y}
			tt.MoveTo(right)
			remove := ft(label)
			if !inMenu {
				title := ft(name)
				if title.X+title.W+6 > remove.X {
					t.Fatalf("title crowds remove action: title=%+v button=%+v", title, remove)
				}
				chevron := ft("打开最近文件夹 " + dir)
				if remove.X >= chevron.X {
					t.Fatalf("remove action must sit left of chevron: remove=%+v chevron=%+v", remove, chevron)
				}
			}
			tt.MoveTo(row.Center())
			assertHidden()
			tt.MoveTo(right)
			previewScreenshot(t, tt, "recent-remove-"+surface+"-hover")

			start := listPosition()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			if inMenu {
				if got := a.RecentDirs.Peek(); !slices.Equal(got, []string{other}) {
					t.Fatalf("folder-menu removal should be immediate, recent folders = %v", got)
				}
				if _, ok := tt.AccessByRole(ui.RoleMenuItemRadio, rowLabel); ok {
					t.Fatal("folder-menu removal left the row visible")
				}
				if _, ok := tt.AccessByRole(ui.RoleMenu, "切换文件夹"); !ok {
					t.Fatal("folder-menu removal closed the menu")
				}
			} else {
				before := tt.Image()
				tt.Advance(48 * time.Millisecond)
				tt.Advance(56 * time.Millisecond)
				if !slices.Contains(a.RecentDirs.Peek(), dir) {
					t.Fatal("entry disappeared before the welcome-row animation finished")
				}
				if slices.Equal(before.Pix, tt.Image().Pix) {
					t.Fatal("welcome entry did not animate after removing it")
				}
				middle := listPosition()
				tt.Advance(200 * time.Millisecond)
				end := listPosition()
				if !(start+1 < middle && middle < end-1) {
					t.Fatalf("remaining layout should move through an intermediate position: start=%g middle=%g end=%g", start, middle, end)
				}
			}
			if got := a.RecentDirs.Peek(); !slices.Equal(got, []string{other}) {
				t.Fatalf("recent folders = %v, want just %s", got, other)
			}
			var stillVisible bool
			if inMenu {
				_, stillVisible = tt.AccessByRole(ui.RoleMenuItemRadio, rowLabel)
			} else {
				_, stillVisible = tt.Find(rowLabel)
			}
			if stillVisible {
				t.Fatal("removed entry is still visible")
			}
			waitApp(t, tt, func() bool {
				dirs, err := store.Load()
				return err == nil && slices.Equal(dirs, []string{other})
			})
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("removing the history affected the folder: %v", err)
			}
			if got := a.WorkspaceRoot.Peek(); got != wantRoot {
				t.Fatalf("removing the history changed the workspace to %q", got)
			}
			if inMenu {
				if _, ok := tt.AccessByRole(ui.RoleMenu, "切换文件夹"); !ok {
					t.Fatal("removing the entry closed the folder menu")
				}
				ft("笔记")
			}
			previewScreenshot(t, tt, "recent-remove-"+surface+"-after")

			lastLabel := other
			if inMenu {
				lastLabel = "笔记"
			}
			last := ft(lastLabel)
			tt.MoveTo(ui.Point{X: last.X + last.W - rightInset, Y: last.Center().Y})
			if err := tt.Click("从最近打开移除 " + other); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)
			if len(a.RecentDirs.Peek()) != 0 {
				t.Fatal("last entry was not removed")
			}
			if inMenu {
				ft("打开文件夹…")
				if _, ok := tt.AccessByRole(ui.RoleMenuItemRadio, lastLabel); ok {
					t.Fatal("folder menu still shows the last removed entry")
				}
			} else if tt.HasText("最近打开") {
				t.Fatal("welcome page still shows the empty recent list")
			}
			waitApp(t, tt, func() bool {
				dirs, err := store.Load()
				return err == nil && len(dirs) == 0
			})
			assertNoReactiveIssues(t, tt)
		})
	}
}

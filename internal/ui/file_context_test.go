package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
	"mdx/internal/platform"
)

func TestFileTreeContextMenusForFolderFileAndBlank(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "guides")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rootFile := filepath.Join(dir, "intro.md")
	subFile := filepath.Join(subDir, "setup.md")
	if err := os.WriteFile(rootFile, []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subFile, []byte("# Setup\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	canonRoot, err := fileio.CanonicalPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	canonSub, err := fileio.CanonicalPath(subDir)
	if err != nil {
		t.Fatal(err)
	}
	canonSubFile, err := fileio.CanonicalPath(subFile)
	if err != nil {
		t.Fatal(err)
	}

	var revealed []struct {
		path string
		dir  bool
	}
	origOpen := openInFileManager
	openInFileManager = func(path string, directory bool) error {
		revealed = append(revealed, struct {
			path string
			dir  bool
		}{path: path, dir: directory})
		return nil
	}
	t.Cleanup(func() { openInFileManager = origOpen })

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a.Shutdown() })

	tt := ui.NewTester(NewView(a), 860, 560)
	tt.SetDark(true)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("guides") && tt.HasText("intro.md") })

	// Expand subfolder so both subfolder and nested file are visible.
	if err := tt.Click("guides"); err != nil {
		t.Fatalf("expand guides: %v", err)
	}
	waitApp(t, tt, func() bool { return tt.HasText("setup.md") })
	// Open nested file so we also verify rename/delete reconcile open tabs.
	if err := tt.Click("setup.md"); err != nil {
		t.Fatalf("open setup.md: %v", err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "setup.md" })

	clickMenu := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("menu item %q not found", label)
		}
		tt.MoveTo(r.Center())
		if err := tt.Click(label); err != nil {
			t.Fatalf("click menu item %q: %v", label, err)
		}
	}

	fmLabel := platform.FileManagerActionLabel()

	// 1. Right-click subfolder: verify exact menu items, white bg in dark OS, red "删除", and top-level reveal/create base.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatalf("right click folder: %v", err)
	}
	wantFolderMenu := []string{createFile, "重命名", "复制路径", "复制相对路径", fmLabel, "删除"}
	assertDrawnMenu(t, tt, wantFolderMenu)
	assertRedMenuItem(t, tt, "删除")
	if copyRect, ok := tt.Find("复制路径"); ok {
		tt.MoveTo(copyRect.Center())
		assertBlueMenuHighlight(t, tt, "复制路径")
	}
	if delRect, ok := tt.Find("删除"); ok {
		tt.MoveTo(delRect.Center())
		assertBlueMenuHighlight(t, tt, "删除")
	}
	clickMenu(fmLabel)
	if len(revealed) != 1 || revealed[0].path != canonRoot || !revealed[0].dir {
		t.Fatalf("folder reveal must target top-level workspace root (%q, true), got %+v", canonRoot, revealed)
	}

	// Copy absolute & relative path on subfolder.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu("复制路径")
	if got := tt.Clipboard(); got != canonSub {
		t.Fatalf("folder copied path = %q, want %q", got, canonSub)
	}
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu("复制相对路径")
	if got := tt.Clipboard(); got != "guides" {
		t.Fatalf("folder copied relative path = %q, want guides", got)
	}

	// New file from folder context menu creates Untitled.md directly under top-level root and focuses inline rename.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled.md") })
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Fatal("creating a file should edit inline, not open a modal dialog")
	}
	// Stem "Untitled" is pre-selected, so typing replaces the stem while preserving .md.
	tt.Type("daily")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("daily.md") })
	if _, err := os.Stat(filepath.Join(dir, "daily.md")); err != nil {
		t.Fatalf("expected inline-renamed daily.md under top-level root, err=%v", err)
	}
	if a.ActiveTab() == nil || a.ActiveTab().Title != "daily.md" {
		t.Fatalf("expected active tab renamed to daily.md, got %+v", a.ActiveTab())
	}

	// Creating again and pressing Escape keeps Untitled.md; creating once more increments to Untitled 1.md.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled.md") })
	tt.Key(0, ui.KeyEscape)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if _, err := os.Stat(filepath.Join(dir, "Untitled.md")); err != nil {
		t.Fatalf("expected Untitled.md kept after Escape, err=%v", err)
	}
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled 1.md") })
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if _, err := os.Stat(filepath.Join(dir, "Untitled 1.md")); err != nil {
		t.Fatalf("expected Untitled 1.md created under top-level root, err=%v", err)
	}

	// 2. Right-click file: verify exact menu items, red "删除", file-targeted reveal, copy paths, rename, delete.
	if err := tt.RightClick("setup.md"); err != nil {
		t.Fatalf("right click file: %v", err)
	}
	wantFileMenu := []string{"重命名", "复制路径", "复制相对路径", fmLabel, "删除"}
	assertDrawnMenu(t, tt, wantFileMenu)
	assertRedMenuItem(t, tt, "删除")
	clickMenu(fmLabel)
	if len(revealed) != 2 || revealed[1].path != canonSubFile || revealed[1].dir {
		t.Fatalf("file reveal must target selected file (%q, false), got %+v", canonSubFile, revealed[1])
	}

	if err := tt.RightClick("setup.md"); err != nil {
		t.Fatal(err)
	}
	clickMenu("复制相对路径")
	if got := tt.Clipboard(); got != filepath.Join("guides", "setup.md") {
		t.Fatalf("file copied relative path = %q, want %q", got, filepath.Join("guides", "setup.md"))
	}

	// Rename file inline (no dialog) and verify open tab updates its title.
	if err := tt.RightClick("setup.md"); err != nil {
		t.Fatal(err)
	}
	clickMenu("重命名")
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Fatal("renaming a file should edit inline, not open a modal dialog")
	}
	tt.Type("install")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("install.md") && !tt.HasText("setup.md") })
	if tab := a.TabByID(filepath.Join(canonSub, "install.md")); tab == nil || tab.Title != "install.md" {
		t.Fatalf("expected open tab to be renamed to install.md, tabs=%v", a.Tabs.Peek())
	}

	// Delete file and verify disk removal + tab closed.
	if err := tt.RightClick("install.md"); err != nil {
		t.Fatal(err)
	}
	clickMenu("删除")
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("confirm delete file: %v", err)
	}
	waitApp(t, tt, func() bool { return !tt.HasText("install.md") })
	if _, err := os.Stat(filepath.Join(subDir, "install.md")); !os.IsNotExist(err) {
		t.Fatalf("deleted file still on disk: %v", err)
	}
	if a.TabByID(filepath.Join(canonSub, "install.md")) != nil {
		t.Fatalf("deleted file tab should be closed")
	}

	// Rename subfolder inline by clicking outside to commit, then delete subfolder.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu("重命名")
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	tt.Type("handbook")
	tt.ClickAt(ui.Point{X: 520, Y: 280})
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("handbook") && !tt.HasText("guides") })

	if err := tt.RightClick("handbook"); err != nil {
		t.Fatal(err)
	}
	clickMenu("删除")
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("confirm delete folder: %v", err)
	}
	waitApp(t, tt, func() bool { return !tt.HasText("handbook") })
	if _, err := os.Stat(filepath.Join(dir, "handbook")); !os.IsNotExist(err) {
		t.Fatalf("deleted folder still on disk: %v", err)
	}

	// 3. Right-click blank area below file rows: verify exact 2 items and direct top-level Untitled folder creation + inline rename.
	tt.RightClickAt(ui.Point{X: 110, Y: 430})
	wantBlankMenu := []string{createFile, createFolder}
	assertDrawnMenu(t, tt, wantBlankMenu)
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Type("archive")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("archive") })
	if info, err := os.Stat(filepath.Join(dir, "archive")); err != nil || !info.IsDir() {
		t.Fatalf("expected inline-renamed archive dir in top-level root, err=%v", err)
	}
	tt.RightClickAt(ui.Point{X: 110, Y: 430})
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	tt.RightClickAt(ui.Point{X: 110, Y: 430})
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled 1") })
	tt.Key(0, ui.KeyEscape)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if info, err := os.Stat(filepath.Join(dir, "Untitled 1")); err != nil || !info.IsDir() {
		t.Fatalf("expected Untitled 1 dir created in top-level root, err=%v", err)
	}

	assertNoReactiveIssues(t, tt)
}

func TestCmdDeleteTriggersConfirmDialogForSelectedFileAndFolder(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "guides")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	keepFile := filepath.Join(dir, "keep.md")
	dropFile := filepath.Join(dir, "drop.md")
	if err := os.WriteFile(keepFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dropFile, []byte("# Drop\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("guides") && tt.HasText("drop.md") && tt.HasText("keep.md") })

	// 1. Select file in file tree and press Cmd+Backspace (macOS Cmd+Delete) -> confirm dialog appears.
	if err := tt.Click("drop.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "drop.md" })
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if !tt.HasText("确认删除") || !tt.HasText("删除文件") {
		t.Fatalf("expected delete confirmation dialog on Cmd+Backspace, texts=%q", tt.Texts())
	}
	// Cancel keeps file intact.
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dropFile); err != nil {
		t.Fatalf("cancelled delete should keep file: %v", err)
	}

	// 2. Cmd+Delete (forward delete / Windows Ctrl+Delete) -> focus lands on "确认删除", pressing Enter deletes file.
	tt.Key(ui.Cmd, ui.KeyDelete)
	if !tt.HasText("确认删除") {
		t.Fatalf("expected delete confirmation dialog on Cmd+Delete, texts=%q", tt.Texts())
	}
	if !tt.Focused("确认删除") {
		t.Fatal("expected focus on 确认删除 button")
	}
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return !tt.HasText("drop.md") })
	if _, err := os.Stat(dropFile); !os.IsNotExist(err) {
		t.Fatalf("expected drop.md deleted, err=%v", err)
	}

	// 3. Select folder and press Cmd+Backspace -> folder confirm dialog focuses "确认删除", Enter deletes folder.
	if err := tt.Click("guides"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if !tt.HasText("删除文件夹") || !tt.Focused("确认删除") {
		t.Fatalf("expected folder delete dialog focused on 确认删除, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return !tt.HasText("guides") })
	if _, err := os.Stat(subDir); !os.IsNotExist(err) {
		t.Fatalf("expected guides folder deleted, err=%v", err)
	}

	// 4. Focusing the right-hand editor must keep Cmd+Backspace as text editing, NOT delete the file.
	if err := tt.Click("keep.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "keep.md" })
	tt.ClickAt(ui.Point{X: 560, Y: 240})
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if tt.HasText("确认删除") {
		t.Fatal("Cmd+Backspace inside focused editor must not open file delete dialog")
	}

	assertNoReactiveIssues(t, tt)
}

func TestDoubleClickFileAndFolderTriggersInlineRename(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "guides")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "setup.md"), []byte("# Setup\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootFile := filepath.Join(dir, "intro.md")
	if err := os.WriteFile(rootFile, []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("guides") && tt.HasText("intro.md") })

	// 1. Double-click a file row -> enters inline rename and renames file + open tab.
	fileRect, ok := tt.Find("intro.md")
	if !ok {
		t.Fatal("intro.md not found")
	}
	tt.ClickCount(fileRect.Center(), 1)
	tt.ClickCount(fileRect.Center(), 2)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	tt.Type("readme")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("readme.md") && !tt.HasText("intro.md") })
	if _, err := os.Stat(filepath.Join(dir, "readme.md")); err != nil {
		t.Fatalf("expected readme.md on disk: %v", err)
	}
	if a.ActiveTab() == nil || a.ActiveTab().Title != "readme.md" {
		t.Fatalf("expected active tab renamed to readme.md, got %+v", a.ActiveTab())
	}

	// 2. Double-click a folder row with children (node rebuilds after click 1) -> enters inline rename.
	dirRect, ok := tt.Find("guides")
	if !ok {
		t.Fatal("guides not found")
	}
	tt.ClickCount(dirRect.Center(), 1)
	tt.ClickCount(dirRect.Center(), 2)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	tt.Type("docs")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("docs") && !tt.HasText("guides") })
	if info, err := os.Stat(filepath.Join(dir, "docs")); err != nil || !info.IsDir() {
		t.Fatalf("expected docs folder on disk: %v", err)
	}

	assertNoReactiveIssues(t, tt)
}

func assertDrawnMenu(t *testing.T, tt *ui.Tester, want []string) {
	t.Helper()
	menu, ok := tt.AccessByRole(ui.RoleMenu, "")
	if !ok || tt.SystemMenu() != nil {
		t.Fatalf("expected drawn in-app context menu, ok=%v system=%v", ok, tt.SystemMenu() != nil)
	}
	tree := tt.Access()
	var got []string
	for _, n := range tree.Nodes {
		if ui.AccessRole(n.Role) == ui.RoleMenuItem {
			got = append(got, n.Label)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("drawn context menu = %v, want %v", got, want)
	}
	frame := tt.Image()
	x, y := int(menu.Bounds.X+menu.Bounds.W/2), int(menu.Bounds.Y)+3
	if pixel := frame.RGBAAt(x, y); pixel != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("context menu background = %v, want white", pixel)
	}
}

func assertRedMenuItem(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("menu item %q not found", label)
	}
	img := tt.Image()
	red := 0
	for y := max(0, int(r.Y)); y < min(img.Bounds().Max.Y, int(r.Y+r.H)); y++ {
		for x := max(0, int(r.X)); x < min(img.Bounds().Max.X, int(r.X+r.W)); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 165 && c.G < 90 && c.B < 95 {
				red++
			}
		}
	}
	if red < 12 {
		t.Fatalf("expected red danger pixels on menu item %q, got %d in %+v", label, red, r)
	}
}

func assertBlueMenuHighlight(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("menu item %q not found", label)
	}
	img := tt.Image()
	blue, white := 0, 0
	for y := max(0, int(r.Y)); y < min(img.Bounds().Max.Y, int(r.Y+r.H)); y++ {
		for x := max(0, int(r.X)); x < min(img.Bounds().Max.X, int(r.X+r.W)); x++ {
			c := img.RGBAAt(x, y)
			if c.B > 220 && c.R < 40 && c.G > 90 && c.G < 160 {
				blue++
			}
			if c.R > 220 && c.G > 220 && c.B > 220 {
				white++
			}
		}
	}
	if blue < 100 || white < 12 {
		t.Fatalf("expected blue highlight and white text on hovered menu item %q, got blue=%d white=%d in %+v", label, blue, white, r)
	}
}

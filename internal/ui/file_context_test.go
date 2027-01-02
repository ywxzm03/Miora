package ui

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/workspace"
)

type stubFileManager struct {
	open func(path string, directory bool) error
}

func (s stubFileManager) ActionLabel() string { return "打开于访达" }

func (s stubFileManager) Open(path string, directory bool) error {
	if s.open != nil {
		return s.open(path, directory)
	}
	return nil
}

func TestFileTreeExpansionRequiresMarkdownOrChildFolder(t *testing.T) {
	dir := t.TempDir()
	plainFolder := filepath.Join(dir, "plain")
	containerFolder := filepath.Join(dir, "container")
	nestedFolder := filepath.Join(containerFolder, "nested")
	docsFolder := filepath.Join(dir, "docs")
	for _, path := range []string{nestedFolder, docsFolder} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(plainFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainFolder, "notes.txt"), []byte("plain text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsFolder, "chapter.md"), []byte("# Chapter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	canonicalPath := func(path string) string {
		t.Helper()
		canon, err := fileio.CanonicalPath(path)
		if err != nil {
			t.Fatal(err)
		}
		return canon
	}
	plainCanon := canonicalPath(plainFolder)
	containerCanon := canonicalPath(containerFolder)
	nestedCanon := canonicalPath(nestedFolder)
	docsCanon := canonicalPath(docsFolder)

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1160, 760)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)

	waitApp(t, tt, func() bool {
		rows := a.FileRows.Peek()
		plainReady := false
		containerReady := false
		docsReady := false
		for _, row := range rows {
			switch row.Path {
			case plainCanon:
				plainReady = !row.HasChildren
			case containerCanon:
				containerReady = row.HasChildren
			case docsCanon:
				docsReady = row.HasChildren
			}
		}
		return plainReady && containerReady && docsReady
	})

	if err := tt.Click("container"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool {
		for _, row := range a.FileRows.Peek() {
			if row.Path == nestedCanon {
				return !row.HasChildren
			}
		}
		return false
	})
}

func waitFileDraft(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	waitApp(t, tt, func() bool {
		field, ok := tt.AccessByRole(ui.RoleTextField, "重命名")
		return ok && field.Focused && field.Value == name
	})
}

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
	a := app.New(app.Config{
		OutlineDebounce: 5 * time.Millisecond,
		FileManager: stubFileManager{open: func(path string, directory bool) error {
			revealed = append(revealed, struct {
				path string
				dir  bool
			}{path: path, dir: directory})
			return nil
		}},
	})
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
	tt.Advance(200 * time.Millisecond)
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

	fmLabel := a.FileManagerActionLabel()

	// 1. Right-click subfolder: verify exact menu items, dark bg in dark OS (follow system), red "删除", and top-level reveal/create base.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatalf("right click folder: %v", err)
	}
	wantFolderMenu := []string{"导入到笔记", createFile, createFolder, "重命名", "复制路径", "复制相对路径", fmLabel, "删除"}
	assertDrawnMenu(t, tt, wantFolderMenu)
	assertRowMenuPosition(t, tt, "guides")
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
	if len(revealed) != 1 || revealed[0].path != canonSub || !revealed[0].dir {
		t.Fatalf("folder reveal must target clicked folder (%q, true), got %+v", canonSub, revealed)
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

	// New file from a folder context menu creates it inside that folder and focuses inline rename.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitFileDraft(t, tt, "Untitled.md")
	if _, err := os.Stat(filepath.Join(subDir, "Untitled.md")); !os.IsNotExist(err) {
		t.Fatalf("draft was written before confirmation: %v", err)
	}
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Fatal("creating a file should edit inline, not open a modal dialog")
	}
	// Stem "Untitled" is pre-selected, so typing replaces the stem while preserving .md.
	tt.Type("daily")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool {
		return a.RenamingPath.Peek() == "" && a.ActiveTab() != nil && a.ActiveTab().Title == "daily.md"
	})
	if _, err := os.Stat(filepath.Join(subDir, "daily.md")); err != nil {
		t.Fatalf("expected inline-renamed daily.md under guides, err=%v", err)
	}

	// Escape discards the draft. Confirming without editing keeps the suggested name.
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitFileDraft(t, tt, "Untitled.md")
	tt.Type("discarded")
	tt.Key(0, ui.KeyEscape)
	waitApp(t, tt, func() bool {
		_, shown := tt.AccessByRole(ui.RoleTextField, "重命名")
		return a.RenamingPath.Peek() == "" && !shown
	})
	if a.ActiveTab() == nil || a.ActiveTab().Title != "daily.md" {
		t.Fatal("cancelling a draft changed the active document")
	}
	if entries, err := os.ReadDir(subDir); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files after cancelling the draft: %v, error: %v", entries, err)
	}
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitFileDraft(t, tt, "Untitled.md")
	tt.ClickAt(ui.Point{X: 110, Y: 430})
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if _, err := os.Stat(filepath.Join(subDir, "Untitled.md")); !os.IsNotExist(err) {
		t.Fatalf("clicking outside committed the draft: %v", err)
	}
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitFileDraft(t, tt, "Untitled.md")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool {
		return a.RenamingPath.Peek() == "" && a.ActiveTab() != nil && a.ActiveTab().Title == "Untitled.md"
	})
	if _, err := os.Stat(filepath.Join(subDir, "Untitled.md")); err != nil {
		t.Fatalf("expected Untitled.md after Enter: %v", err)
	}
	if err := tt.RightClick("guides"); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFile)
	waitFileDraft(t, tt, "Untitled 1.md")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if _, err := os.Stat(filepath.Join(subDir, "Untitled 1.md")); err != nil {
		t.Fatalf("expected Untitled 1.md created under guides, err=%v", err)
	}

	// 2. Right-click file: verify exact menu items, red "删除", file-targeted reveal, copy paths, rename, delete.
	if err := tt.RightClick("setup.md"); err != nil {
		t.Fatalf("right click file: %v", err)
	}
	wantFileMenu := []string{"导入到笔记", createFile, createFolder, "重命名", "复制路径", "复制相对路径", fmLabel, "删除"}
	assertDrawnMenu(t, tt, wantFileMenu)
	assertRowMenuPosition(t, tt, "setup.md")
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
	tt.Advance(200 * time.Millisecond)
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
	tt.Advance(200 * time.Millisecond)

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

	// 3. Right-click root folder to verify Untitled folder creation and incrementing,
	// and right-click blank area to verify its 4-item menu (and that double-click does not open it).
	rootLabel := filepath.Base(dir)
	if err := tt.RightClick(rootLabel); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Type("archive")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("archive") })
	if info, err := os.Stat(filepath.Join(dir, "archive")); err != nil || !info.IsDir() {
		t.Fatalf("expected inline-renamed archive dir in top-level root, err=%v", err)
	}
	if err := tt.RightClick(rootLabel); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if err := tt.RightClick(rootLabel); err != nil {
		t.Fatal(err)
	}
	clickMenu(createFolder)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled 1") })
	tt.Key(0, ui.KeyEscape)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" })
	if info, err := os.Stat(filepath.Join(dir, "Untitled 1")); err != nil || !info.IsDir() {
		t.Fatalf("expected Untitled 1 dir created in top-level root, err=%v", err)
	}

	tt.RightClickAt(ui.Point{X: 110, Y: 430})
	wantBlankMenu := []string{"导入文件夹…", "导入文件…", createFolder, createFile}
	assertDrawnMenu(t, tt, wantBlankMenu)
	tt.Key(0, ui.KeyEscape)

	assertNoReactiveIssues(t, tt)
}

type blankMenuDialogs struct {
	app.DialogService
	paths    map[string]string
	savePath string
}

func (d *blankMenuDialogs) PickFiles(_ context.Context, title string) ([]string, error) {
	return []string{d.paths[title]}, nil
}

func (d *blankMenuDialogs) PickFolder(_ context.Context, title string) (string, error) {
	return d.paths[title], nil
}

func (d *blankMenuDialogs) SaveFile(_ context.Context, _ app.SaveDialogOptions) (string, error) {
	return d.savePath, nil
}

func TestFileTreeBlankAndFooterCreateUseChosenPaths(t *testing.T) {
	selectedDir := t.TempDir()
	importFolder := filepath.Join(t.TempDir(), "imported-dir")
	if err := os.Mkdir(importFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	importFile := filepath.Join(t.TempDir(), "imported.md")
	if err := os.WriteFile(importFile, []byte("# Imported"), 0o644); err != nil {
		t.Fatal(err)
	}
	blankNewFolder := filepath.Join(t.TempDir(), "blank-new-dir")
	if err := os.Mkdir(blankNewFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	footerNewFolder := filepath.Join(t.TempDir(), "footer-new-dir")
	if err := os.Mkdir(footerNewFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	blankNewFile := filepath.Join(t.TempDir(), "blank-new.md")
	footerNewFile := filepath.Join(t.TempDir(), "footer-new.md")

	canon := func(p string) string {
		t.Helper()
		res, err := fileio.CanonicalPath(p)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	dialogs := &blankMenuDialogs{
		paths: map[string]string{
			"导入文件夹":          canon(importFolder),
			"导入 Markdown 文件": canon(importFile),
			"新建文件夹":          canon(blankNewFolder),
		},
		savePath: blankNewFile,
	}

	a := app.New(app.Config{Dialogs: dialogs})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(selectedDir)
	waitApp(t, tt, func() bool { return a.FileTreeSelected.Peek() != "" })
	selected := a.FileTreeSelected.Peek()

	// 空白区单击或双击都不应弹出菜单，只有右键可以弹出
	blank := ui.Point{X: 110, Y: 370}
	tt.ClickCount(blank, 1)
	if _, ok := tt.AccessByRole(ui.RoleMenu, ""); ok {
		t.Fatal("single click opened the blank-area menu")
	}
	tt.ClickCount(blank, 2)
	if _, ok := tt.AccessByRole(ui.RoleMenu, ""); ok {
		t.Fatal("double click opened the blank-area menu")
	}

	// 1. 空白区右键菜单：导入与新建均使用路径选择器，不受当前选中目录影响
	blankCases := []struct {
		label  string
		path   string
		folder bool
	}{
		{"导入文件夹…", canon(importFolder), true},
		{"导入文件…", canon(importFile), false},
		{createFolder, canon(blankNewFolder), true},
		{createFile, blankNewFile, false},
	}
	for _, tc := range blankCases {
		a.FileTreeSelected.Set(selected)
		tt.RightClickAt(blank)
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("blank-area menu action %q: %v", tc.label, err)
		}
		waitApp(t, tt, func() bool {
			wantPath := tc.path
			if !tc.folder {
				var err error
				wantPath, err = fileio.CanonicalPath(tc.path)
				if err != nil {
					return false
				}
			}
			root, isDir, section, ok := a.RootForPath(wantPath)
			return ok && root == wantPath && isDir == tc.folder && section == workspace.SectionNotes
		})
	}

	// 2. 左下角「+」的新建也走路径选择器，不受当前选中目录影响
	dialogs.paths["新建文件夹"] = canon(footerNewFolder)
	dialogs.savePath = footerNewFile
	for _, tc := range []struct {
		label  string
		path   string
		folder bool
	}{
		{createFolder, canon(footerNewFolder), true},
		{createFile, footerNewFile, false},
	} {
		a.FileTreeSelected.Set(selected)
		tt.MoveTo(ui.Point{X: 110, Y: 540})
		waitApp(t, tt, func() bool { return tt.HasText("导入与新建") })
		if err := tt.Click("导入与新建"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("footer add menu action %q: %v", tc.label, err)
		}
		waitApp(t, tt, func() bool {
			wantPath := tc.path
			if !tc.folder {
				var err error
				wantPath, err = fileio.CanonicalPath(tc.path)
				if err != nil {
					return false
				}
			}
			root, isDir, section, ok := a.RootForPath(wantPath)
			return ok && root == wantPath && isDir == tc.folder && section == workspace.SectionNotes
		})
	}

	// 当前选中的旧目录不应被导入，也不应被写入任何 Untitled 新建项
	if a.IsNotePath(selected) {
		t.Fatal("blank-area import mounted the previously selected folder")
	}
	if entries, err := os.ReadDir(selectedDir); err != nil || len(entries) != 0 {
		t.Fatalf("selected folder should stay untouched, entries=%v err=%v", entries, err)
	}
	assertNoReactiveIssues(t, tt)
}

func TestFolderKeyboardArrowsExpandCollapseAndResetNestedState(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "guides")
	nestedDir := filepath.Join(subDir, "nested")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "deep.md"), []byte("# Deep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "anchor.md"), []byte("# Anchor\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("guides") && tt.HasText("anchor.md") && !tt.HasText("nested") })
	waitApp(t, tt, func() bool { return fileTreeRowFocused(tt, filepath.Base(dir)) })
	tt.Key(0, ui.KeyDown)
	if !fileTreeRowFocused(tt, "guides") {
		t.Fatal("Down should focus the folder row")
	}

	collapsedAnchorY := fileRowY(t, tt, "anchor.md")
	tt.Key(0, ui.KeyRight)
	if !tt.Animating() {
		t.Fatal("expanding a folder should start a short fold animation")
	}
	expandedAnchorY := advanceFolderMotion(t, tt, "anchor.md", collapsedAnchorY, true)
	if expandedAnchorY <= collapsedAnchorY {
		t.Fatal("expanding a folder should push the rows below it down")
	}
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("nested") {
		t.Fatal("Right on an expanded folder should keep it expanded")
	}
	tt.Key(0, ui.KeyDown)
	if !fileTreeRowFocused(tt, "nested") {
		t.Fatal("Down should focus the nested folder row")
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("deep.md") {
		t.Fatal("Right should expand the focused nested folder")
	}

	tt.Key(0, ui.KeyUp)
	if !fileTreeRowFocused(tt, "guides") {
		t.Fatal("Up should return focus to the parent folder row")
	}
	tt.Key(0, ui.KeyLeft)
	collapsedAnchorY = advanceFolderMotion(t, tt, "anchor.md", fileRowY(t, tt, "anchor.md"), false)
	if collapsedAnchorY >= expandedAnchorY {
		t.Fatal("collapsing a folder should pull the rows below it up")
	}
	if tt.HasText("nested") || tt.HasText("deep.md") {
		t.Fatal("collapsed parent should hide its nested rows")
	}
	tt.Key(0, ui.KeyLeft)
	if tt.HasText("nested") {
		t.Fatal("Left on a collapsed folder should keep it collapsed")
	}

	tt.Key(0, ui.KeyRight)
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("nested") {
		t.Fatal("expanded parent should show its nested folder again")
	}
	if tt.HasText("deep.md") {
		t.Fatal("re-expanding the parent must leave its former child folders collapsed")
	}
	if _, ok := tt.Find("展开 nested"); !ok {
		t.Fatal("nested folder should show the collapsed arrow after its parent reopens")
	}

	assertNoReactiveIssues(t, tt)
}

func TestCollapsedFolderHidesChildGuide(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "child.md"), []byte("# Child"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("child.md") })

	name := filepath.Base(dir)
	folder, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatal("missing root folder row")
	}
	x := int(folder.Bounds.X + fileGuideSpec.railOffset)
	y := int(folder.Bounds.Y + folder.Bounds.H + 1)
	bg := mioraLightUITheme.Resolve(appPalette.SidebarBg)
	background := color.RGBA{R: bg.R, G: bg.G, B: bg.B, A: bg.A}
	assertGuide := func(visible bool) {
		t.Helper()
		if pixel := tt.Image().RGBAAt(x, y); (pixel != background) != visible {
			t.Fatalf("child guide pixel at (%d, %d) = %v, want visible=%t", x, y, pixel, visible)
		}
	}
	assertGuide(true)
	if err := tt.Click("收起 " + name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(fileTreeFoldTransition.Animation.Duration)
	assertGuide(false)
	if err := tt.Click("展开 " + name); err != nil {
		t.Fatal(err)
	}
	tt.Advance(fileTreeFoldTransition.Animation.Duration)
	assertGuide(true)
	assertNoReactiveIssues(t, tt)
}

func TestFileTreeGuideEndsAfterDeletingLastSibling(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"first.md", "last.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("last.md") })
	tt.Advance(fileTreeFoldTransition.Animation.Duration)
	root, rootOK := tt.AccessByRole(ui.RoleButton, filepath.Base(dir))
	survivor, fileOK := tt.AccessByRole(ui.RoleButton, "first.md")
	if !rootOK || !fileOK {
		t.Fatal("missing folder or surviving file")
	}
	x := int(root.Bounds.X + fileGuideSpec.railOffset)
	y := int(survivor.Bounds.Y + survivor.Bounds.H - 3)
	guidePresent := func() bool {
		img := tt.Image()
		return img.RGBAAt(x, y) != img.RGBAAt(x-3, y)
	}
	if !guidePresent() {
		t.Fatal("expected guide to continue to the last sibling")
	}
	a.DeleteWorkspaceItem(filepath.Join(dir, "last.md"), false, func(error) {})
	waitApp(t, tt, func() bool { return !tt.HasText("last.md") })
	tt.Advance(fileTreeFoldTransition.Animation.Duration)
	if guidePresent() {
		t.Fatal("guide continued below the new last sibling")
	}
}

func advanceFolderMotion(t *testing.T, tt *ui.Tester, row string, startY float32, expanding bool) float32 {
	t.Helper()
	previous := startY
	for range 12 {
		tt.Advance(16 * time.Millisecond)
		current := fileRowY(t, tt, row)
		if expanding && current+0.5 < previous {
			t.Fatalf("%s moved upward during expansion: %.1f -> %.1f", row, previous, current)
		}
		if !expanding && current > previous+0.5 {
			t.Fatalf("%s moved downward during collapse: %.1f -> %.1f", row, previous, current)
		}
		previous = current
	}
	return previous
}

func fileRowY(t *testing.T, tt *ui.Tester, row string) float32 {
	t.Helper()
	bounds, ok := tt.Find(row)
	if !ok {
		t.Fatalf("file row %q not found", row)
	}
	return bounds.Y
}

func TestFileAndFolderMenusCreateInTheSelectedDirectory(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "notes")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(folder, "inside.md")
	if err := os.WriteFile(inside, []byte("# Inside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootFile := filepath.Join(dir, "root.md")
	if err := os.WriteFile(rootFile, []byte("# Root\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("notes") && tt.HasText("root.md") })

	// A collapsed folder expands when its menu creates a child.
	if err := tt.RightClick("notes"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(createFolder); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Type("folder-child")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return tt.HasText("folder-child") && tt.HasText("inside.md") })
	if info, err := os.Stat(filepath.Join(folder, "folder-child")); err != nil || !info.IsDir() {
		t.Fatalf("folder menu did not create inside the folder: %v", err)
	}

	// A file row uses its parent directory for both create actions.
	if err := tt.RightClick("inside.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(createFile); err != nil {
		t.Fatal(err)
	}
	waitFileDraft(t, tt, "Untitled.md")
	tt.Type("nested-file")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return tt.HasText("nested-file.md") })
	if _, err := os.Stat(filepath.Join(folder, "nested-file.md")); err != nil {
		t.Fatalf("file menu did not create in the file parent: %v", err)
	}

	if err := tt.RightClick("inside.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(createFolder); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" && tt.HasText("Untitled") })
	tt.Type("nested-folder")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return tt.HasText("nested-folder") })
	if info, err := os.Stat(filepath.Join(folder, "nested-folder")); err != nil || !info.IsDir() {
		t.Fatalf("file menu did not create a folder in the file parent: %v", err)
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
	waitApp(t, tt, func() bool {
		return a.RenamingPath.Peek() == "" && tt.HasText("readme.md") && !tt.HasText("intro.md") &&
			a.ActiveTab() != nil && a.ActiveTab().Title == "readme.md"
	})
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

func TestFileTreeFocusSurvivesOpenFileAndSupportsArrowNavigation(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool {
		return tt.HasText("a.md") && tt.HasText("b.md") && tt.HasText("c.md")
	})

	if err := tt.Click("a.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "a.md" })
	if !fileTreeRowFocused(tt, "a.md") {
		t.Fatal("opening a file must keep focus in the file tree")
	}

	tt.Key(0, ui.KeyDown)
	if !fileTreeRowFocused(tt, "b.md") {
		t.Fatal("Down must move the file tree selection to the next row")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	wantB, err := fileio.CanonicalPath(filepath.Join(dir, "b.md"))
	if err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != wantB {
		t.Fatalf("copy path shortcut from file tree = %q, want %q", tt.Clipboard(), wantB)
	}
	tt.Key(0, ui.KeyUp)
	if !fileTreeRowFocused(tt, "a.md") {
		t.Fatal("Up must move the file tree selection to the previous row")
	}

	tt.Key(ui.Cmd, ui.KeyN)
	waitFileDraft(t, tt, "Untitled.md")
	if filepath.Dir(a.RenamingPath.Peek()) != filepath.Dir(wantB) {
		t.Fatal("shortcut did not create beside selected file")
	}
	tt.Key(0, ui.KeyEscape)
	assertNoReactiveIssues(t, tt)
}

func TestCmdNCreatesFileFromEditor(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "other"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("b.md") })
	if err := tt.Click("a.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "a.md" })
	tt.Key(0, ui.KeyUp)
	if !fileTreeRowFocused(tt, "other") {
		t.Fatal("expected other selected while a.md is open")
	}
	if err := tt.Click("Code editor"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Code editor") {
		t.Fatal("expected focus in the document editor")
	}

	tt.Key(ui.Cmd, ui.KeyN)
	waitFileDraft(t, tt, "Untitled.md")
	if filepath.Dir(a.RenamingPath.Peek()) != filepath.Dir(a.ActiveTab().Path) {
		t.Fatal("editor shortcut used the tree selection instead of the active file")
	}
	tt.Key(0, ui.KeyEscape)
	if a.RenamingPath.Peek() != "" {
		t.Fatal("escape did not cancel the draft")
	}
	assertNoReactiveIssues(t, tt)
}

func TestFileTreeFocusAfterCreateRenameAndOpenFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "seed.md"), []byte("# Seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("seed.md") })

	if err := tt.Click("seed.md"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "seed.md" })

	// 新建文件夹后，行内重命名完成仍由文件树持有焦点
	if err := tt.RightClick(filepath.Base(dir)); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(createFolder); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	tt.Type("docs")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("docs") })
	waitApp(t, tt, func() bool { return fileTreeRowFocused(tt, "docs") })

	// 快捷键在选中的文件夹内新建文件
	tt.Key(ui.Cmd, ui.KeyN)
	waitFileDraft(t, tt, "Untitled.md")
	tt.Type("notes")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("notes.md") })
	waitApp(t, tt, func() bool { return fileTreeRowFocused(tt, "notes.md") })

	// 重命名后焦点跟随新路径
	if err := tt.RightClick("notes.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	tt.Type("final")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("final.md") })
	waitApp(t, tt, func() bool { return fileTreeRowFocused(tt, "final.md") })

	// 打开另一个文件夹后，焦点落在新文件树的第一行
	next := t.TempDir()
	if err := os.WriteFile(filepath.Join(next, "next.md"), []byte("# Next\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.OpenFolderPath(next)
	waitApp(t, tt, func() bool {
		return tt.HasText("next.md") && fileTreeRowFocused(tt, filepath.Base(next))
	})

	assertNoReactiveIssues(t, tt)
}

func TestFileTreeSelectionPillGlidesAndRespectsReduceMotion(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha.md", "beta.md", "gamma.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("gamma.md") })
	tt.Advance(220 * time.Millisecond)

	if err := tt.Click("alpha.md"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	tt.Advance(220 * time.Millisecond)

	gammaRow, ok := tt.AccessByRole(ui.RoleButton, "gamma.md")
	if !ok {
		t.Fatal("missing gamma.md row")
	}
	sampleX := int(gammaRow.Bounds.X + gammaRow.Bounds.W - 8)
	sampleY := int(gammaRow.Bounds.Center().Y)
	wantSel := mioraLightUITheme.Resolve(fileSelectionBackground)
	selRGBA := color.RGBA{R: wantSel.R, G: wantSel.G, B: wantSel.B, A: wantSel.A}

	// Move selection via keyboard so hover tint does not overlap the sampled pixel.
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	if !tt.Animating() {
		t.Fatal("changing file tree selection should animate the selection pill")
	}
	tt.Advance(40 * time.Millisecond)
	if got := tt.Image().RGBAAt(sampleX, sampleY); got == selRGBA {
		t.Fatalf("selection pill jumped immediately to gamma.md before settling: %v", got)
	}
	tt.Advance(220 * time.Millisecond)
	if got := tt.Image().RGBAAt(sampleX, sampleY); got != selRGBA {
		t.Fatalf("selection pill did not settle on gamma.md: got %v, want %v", got, selRGBA)
	}

	tt.SetReduceMotion(true)
	alphaRow, ok := tt.AccessByRole(ui.RoleButton, "alpha.md")
	if !ok {
		t.Fatal("missing alpha.md row")
	}
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := tt.Image().RGBAAt(int(alphaRow.Bounds.X+alphaRow.Bounds.W-8), int(alphaRow.Bounds.Center().Y)); got != selRGBA {
		t.Fatalf("reduced-motion selection did not settle immediately on alpha.md: got %v, want %v", got, selRGBA)
	}

	assertNoReactiveIssues(t, tt)
}

func TestFileTreeInlineValidationKeepsEditorOpenOnDuplicateName(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha.md", "beta.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("alpha.md") && tt.HasText("beta.md") })
	tt.Advance(220 * time.Millisecond)

	// 1. Duplicate name during draft creation keeps input focused and increments RenameErrorSeq.
	if err := tt.RightClick(filepath.Base(dir)); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(createFile); err != nil {
		t.Fatal(err)
	}
	waitFileDraft(t, tt, "Untitled.md")
	beforeSeq := a.RenameErrorSeq.Peek()
	tt.Type("alpha")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenameErrorSeq.Peek() > beforeSeq })
	if a.RenamingPath.Peek() == "" {
		t.Fatal("duplicate draft name should keep inline input open")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("gamma.md")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("gamma.md") })

	// 2. Duplicate name during inline rename keeps input open so user can correct it without losing input.
	tt.Advance(220 * time.Millisecond)
	if err := tt.RightClick("beta.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() != "" })
	beforeSeq = a.RenameErrorSeq.Peek()
	tt.Type("alpha")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenameErrorSeq.Peek() > beforeSeq })
	if a.RenamingPath.Peek() == "" {
		t.Fatal("duplicate rename should keep inline input open for correction")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("delta.md")
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return a.RenamingPath.Peek() == "" && tt.HasText("delta.md") })

	assertNoReactiveIssues(t, tt)
}

func TestFileTreeDeleteFocusesSiblingThenParent(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "chapter")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01.md", "02.md", "03.md"} {
		if err := os.WriteFile(filepath.Join(sub, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.OpenFolderPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("chapter") })
	if err := tt.Click("chapter"); err != nil {
		t.Fatal(err)
	}
	waitApp(t, tt, func() bool { return tt.HasText("03.md") })
	tt.Advance(220 * time.Millisecond)

	// Deleting middle sibling (02.md) shows relative path in dialog and moves focus to next sibling (03.md).
	if err := tt.Click("02.md"); err != nil {
		t.Fatal(err)
	}
	// 文件异步打开，等标签就绪后再删除，避免删除完成后才打开标签。
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil && a.ActiveTab().Title == "02.md" })
	tt.Key(ui.Cmd, ui.KeyBackspace)
	if !tt.HasText(filepath.Join("chapter", "02.md")) {
		t.Fatalf("expected relative path in delete dialog, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return !tt.HasText("02.md") && fileTreeRowFocused(tt, "03.md") })

	// Deleting last sibling (03.md) moves focus to previous sibling (01.md).
	tt.Advance(220 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return !tt.HasText("03.md") && fileTreeRowFocused(tt, "01.md") })

	// Deleting the remaining child (01.md) returns focus to its parent folder (chapter).
	tt.Advance(220 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	waitApp(t, tt, func() bool { return !tt.HasText("01.md") && fileTreeRowFocused(tt, "chapter") })

	assertNoReactiveIssues(t, tt)
}

func fileTreeRowFocused(tt *ui.Tester, name string) bool {
	row, ok := tt.AccessByRole(ui.RoleButton, name)
	return ok && row.Focused
}

func assertRowMenuPosition(t *testing.T, tt *ui.Tester, rowLabel string) {
	t.Helper()
	row, ok := tt.AccessByRole(ui.RoleButton, rowLabel)
	if !ok {
		t.Fatalf("row %q not found", rowLabel)
	}
	menu, ok := tt.AccessByRole(ui.RoleMenu, "")
	if !ok {
		t.Fatal("row menu not found")
	}
	if menu.Bounds.Y < row.Bounds.Y+row.Bounds.H {
		t.Fatalf("menu at %+v overlaps the selected row %+v", menu.Bounds, row.Bounds)
	}
	rowRight := row.Bounds.X + row.Bounds.W
	menuRight := menu.Bounds.X + menu.Bounds.W
	if menuRight < rowRight-8 || menuRight > rowRight+8 {
		t.Fatalf("menu right edge %.1f is not aligned with row right edge %.1f", menuRight, rowRight)
	}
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
	wantBG := mioraLightUITheme.Resolve(appPalette.SurfaceElevated)
	if corner := frame.RGBAAt(frame.Bounds().Max.X-2, 2); corner.R < 64 && corner.G < 64 && corner.B < 64 {
		wantBG = mioraDarkUITheme.Resolve(appPalette.SurfaceElevated)
	}
	if pixel := frame.RGBAAt(x, y); pixel != (color.RGBA{R: wantBG.R, G: wantBG.G, B: wantBG.B, A: wantBG.A}) {
		t.Fatalf("context menu background = %v, want %v", pixel, wantBG)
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
			if c.R > 165 && int(c.R)-int(c.G) > 60 && int(c.R)-int(c.B) > 60 {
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

func TestFolderHoverCreatesDraftInCollapsedFolder(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "docs")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 860, 560)
	t.Cleanup(tt.Close)
	a.ImportPath(dir)
	waitApp(t, tt, func() bool { return tt.HasText("docs") })
	tt.Advance(220 * time.Millisecond)
	const label = "在 docs 中新建文件"
	if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
		t.Fatal("new file action visible before hover")
	}
	if err := tt.Hover("docs"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(220 * time.Millisecond)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	waitFileDraft(t, tt, "Untitled.md")
	want, err := fileio.CanonicalPath(child)
	if err != nil || filepath.Dir(a.RenamingPath.Peek()) != want {
		t.Fatalf("unexpected draft path %q, want directory %q (%v)", a.RenamingPath.Peek(), want, err)
	}
	tt.Key(0, ui.KeyEscape)
	if entries, err := os.ReadDir(child); err != nil || len(entries) != 0 {
		t.Fatalf("canceled draft changed directory: %v (%v)", entries, err)
	}
	assertNoReactiveIssues(t, tt)
}

package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"mdx/internal/fileio"
)

func TestTreeGuideBitmask(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("ch1/a.md")
	mustWrite("ch1/b.md")
	mustWrite("ch2/c.md")
	mustWrite("root.md")

	idx := NewIndex()
	if err := idx.OpenRoot(dir); err != nil {
		t.Fatalf("OpenRoot failed: %v", err)
	}

	// Expand ch1 only; ch2 stays collapsed.
	ch1Path, err := fileio.CanonicalPath(filepath.Join(dir, "ch1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.ToggleDir(ch1Path); err != nil {
		t.Fatalf("ToggleDir failed: %v", err)
	}

	rows := idx.VisibleRows("", nil)
	// Expected visible order:
	// 0: <root>   depth 0, guides=nil, isLast=true
	// 1: ch1      depth 1, guides=nil, isLast=false
	// 2: a.md     depth 2, guides=[true], isLast=false (rail 0 continues past ch1 to ch2/root.md)
	// 3: b.md     depth 2, guides=[true], isLast=true
	// 4: ch2      depth 1, guides=nil, isLast=false
	// 5: root.md  depth 1, guides=nil, isLast=true
	if len(rows) != 6 {
		t.Fatalf("len(rows) = %d, want 6: %+v", len(rows), rows)
	}
	wantNames := []string{filepath.Base(idx.RootPath), "ch1", "a.md", "b.md", "ch2", "root.md"}
	wantDepths := []int{0, 1, 2, 2, 1, 1}
	wantLast := []bool{true, false, false, true, false, true}
	wantGuides := [][]bool{
		nil,
		nil,
		{true},
		{true},
		nil,
		nil,
	}

	for i, r := range rows {
		if r.Name != wantNames[i] || r.Depth != wantDepths[i] || r.IsLast != wantLast[i] || !slices.Equal(r.Guides, wantGuides[i]) {
			t.Fatalf("row %d = {Name:%q Depth:%d IsLast:%v Guides:%v}, want {Name:%q Depth:%d IsLast:%v Guides:%v}",
				i, r.Name, r.Depth, r.IsLast, r.Guides, wantNames[i], wantDepths[i], wantLast[i], wantGuides[i])
		}
	}
}

func TestSearchMatchesUnexpandedDirs(t *testing.T) {
	dir := t.TempDir()
	deep := filepath.Join(dir, "nested", "inner", "Chapter-08.md")
	if err := os.MkdirAll(filepath.Dir(deep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deep, []byte("# 异常\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := NewIndex()
	if err := idx.OpenRoot(dir); err != nil {
		t.Fatal(err)
	}
	scan, err := fileio.ScanBounded(idx.RootPath, fileio.DefaultScanOptions())
	if err != nil {
		t.Fatal(err)
	}
	idx.ApplyScan(idx.ScanGen, scan)

	// Subdirectory "nested" is still collapsed, yet search must find Chapter-08.md.
	hits := idx.VisibleRows("chapter-08", nil)
	if len(hits) != 1 || hits[0].Name != "Chapter-08.md" {
		t.Fatalf("search hits = %+v, want [Chapter-08.md]", hits)
	}

	// Clearing search restores collapsed tree (root + nested).
	restored := idx.VisibleRows("", nil)
	if len(restored) != 2 || restored[1].Name != "nested" || restored[1].Expanded {
		t.Fatalf("restored rows = %+v", restored)
	}
}

func TestSingleFileModeListsOpenTabs(t *testing.T) {
	idx := NewIndex()
	openFiles := []fileio.DirEntry{
		{Path: "/tmp/a.md", Name: "a.md"},
		{Path: "/tmp/b.md", Name: "b.md"},
	}

	rows := idx.VisibleRows("", openFiles)
	if len(rows) != 2 || rows[0].Name != "a.md" || rows[1].Name != "b.md" {
		t.Fatalf("single-file rows = %+v", rows)
	}

	filtered := idx.VisibleRows("B.MD", openFiles)
	if len(filtered) != 1 || filtered[0].Name != "b.md" {
		t.Fatalf("filtered single-file rows = %+v", filtered)
	}
}

func TestOpenFileParentShowsParentAndSiblingMarkdownOnly(t *testing.T) {
	dir := t.TempDir()
	csapp := filepath.Join(dir, "CSAPP")
	if err := os.MkdirAll(filepath.Join(csapp, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Chapter-01.md", "Chapter-02.md", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(csapp, name), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(csapp, "assets", "nested.md"), []byte("# nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := NewIndex()
	if err := idx.OpenFileParent(csapp); err != nil {
		t.Fatalf("OpenFileParent failed: %v", err)
	}

	rows := idx.VisibleRows("", nil)
	if len(rows) != 3 {
		t.Fatalf("len(rows) = %d, want 3 (parent dir + 2 sibling md): %+v", len(rows), rows)
	}
	if !rows[0].IsDir || rows[0].Name != "CSAPP" || !rows[0].Expanded || rows[0].Depth != 0 {
		t.Fatalf("row 0 = %+v, want expanded CSAPP dir", rows[0])
	}
	if rows[1].Name != "Chapter-01.md" || rows[1].Depth != 1 || rows[1].IsLast {
		t.Fatalf("row 1 = %+v", rows[1])
	}
	if rows[2].Name != "Chapter-02.md" || rows[2].Depth != 1 || !rows[2].IsLast {
		t.Fatalf("row 2 = %+v", rows[2])
	}
}

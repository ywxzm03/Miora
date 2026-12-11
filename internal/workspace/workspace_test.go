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

	rows := idx.VisibleRows("")
	if len(rows) != 6 {
		t.Fatalf("len(rows) = %d, want 6: %+v", len(rows), rows)
	}
	wantNames := []string{filepath.Base(idx.RootPath()), "ch1", "a.md", "b.md", "ch2", "root.md"}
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
	gen, rootPath, opts := idx.NextScan()
	scan, err := fileio.ScanBounded(rootPath, opts)
	if err != nil {
		t.Fatal(err)
	}
	idx.ApplyScan(gen, scan)

	// Subdirectory "nested" is still collapsed, yet search must find Chapter-08.md.
	hits := idx.VisibleRows("chapter-08")
	if len(hits) != 1 || hits[0].Name != "Chapter-08.md" {
		t.Fatalf("search hits = %+v, want [Chapter-08.md]", hits)
	}

	// Clearing search restores collapsed tree (root + nested).
	restored := idx.VisibleRows("")
	if len(restored) != 2 || restored[1].Name != "nested" || restored[1].Expanded {
		t.Fatalf("restored rows = %+v", restored)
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

	rows := idx.VisibleRows("")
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

func TestSearchMatchesAllLiteralFilenameKeywords(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Chapter-08 算法 [v2].md", "Chapter-09 算法.md", "Chapter-08 Intro.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# 文档内容\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	idx := NewIndex()
	if err := idx.OpenFileParent(dir); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"  算法\tCHAPTER-08  ", []string{"Chapter-08 算法 [v2].md"}},
		{"[v2] .MD", []string{"Chapter-08 算法 [v2].md"}},
		{"chapter.*", nil},
		{"算法 Intro", nil},
		{"文档内容", nil},
	} {
		var got []string
		for _, row := range idx.VisibleRows(tc.query) {
			got = append(got, row.Name)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("search %q = %v, want %v", tc.query, got, tc.want)
		}
	}
	if rows := idx.VisibleRows(" \t "); len(rows) != 4 || !rows[0].IsDir {
		t.Fatalf("blank search should restore the tree: %+v", rows)
	}
}

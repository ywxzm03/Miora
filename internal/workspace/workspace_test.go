package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ywxzm03/Miora/internal/fileio"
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
	rootPath, _, _, err := idx.AddTemp(dir)
	if err != nil {
		t.Fatalf("AddTemp failed: %v", err)
	}

	ch1Path, err := fileio.CanonicalPath(filepath.Join(dir, "ch1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.ToggleDir(SectionTemp, ch1Path); err != nil {
		t.Fatalf("ToggleDir failed: %v", err)
	}

	_, _, rows := idx.VisibleSections("", "")
	if len(rows) != 6 {
		t.Fatalf("len(rows) = %d, want 6: %+v", len(rows), rows)
	}
	wantNames := []string{filepath.Base(rootPath), "ch1", "a.md", "b.md", "ch2", "root.md"}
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

func TestSearchMatchesAcrossNotesAndTemps(t *testing.T) {
	base := t.TempDir()
	notesDir := filepath.Join(base, "notes")
	tempDir := filepath.Join(base, "temp")
	deep := filepath.Join(notesDir, "nested", "inner", "Chapter-08.md")
	tempFile := filepath.Join(tempDir, "Chapter-08-draft.md")
	for _, p := range []string{deep, tempFile} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	idx := NewIndex()
	if _, _, err := idx.AddNote(notesDir, false); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := idx.AddTemp(tempFile); err != nil {
		t.Fatal(err)
	}
	for _, task := range idx.NextAllScans() {
		scan, err := fileio.ScanBounded(task.RootPath, task.Options)
		if err != nil {
			t.Fatal(err)
		}
		idx.ApplyScan(task.RootPath, task.Gen, scan)
	}

	_, _, hits := idx.VisibleSections("chapter-08", "")
	if len(hits) != 2 {
		t.Fatalf("search hits = %+v, want 2", hits)
	}
	if hits[0].Name != "Chapter-08.md" || hits[0].SearchDir != filepath.Join("notes", "nested", "inner") {
		t.Fatalf("hit[0] = %+v", hits[0])
	}
	if hits[1].Name != "Chapter-08-draft.md" {
		t.Fatalf("hit[1] = %+v", hits[1])
	}
}

func TestNotesAndTempDedupMergeAndMissing(t *testing.T) {
	base := t.TempDir()
	parent := filepath.Join(base, "book")
	sub := filepath.Join(parent, "ch1")
	doc := filepath.Join(sub, "intro.md")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc, []byte("# intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := NewIndex()
	// 先导入单个子文件，再导入父目录时自动合并子项
	if _, _, err := idx.AddNote(doc, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := idx.AddNote(parent, true); err != nil {
		t.Fatal(err)
	}
	if got := idx.NoteEntries(); len(got) != 1 || filepath.Base(got[0].Path) != "book" {
		t.Fatalf("NoteEntries after parent merge = %+v", got)
	}

	// 已在笔记区的子路径调用 AddTemp 不重复加入临时区
	_, inNotes, added, err := idx.AddTemp(doc)
	_, temps, _ := idx.VisibleSections("", "")
	if err != nil || !inNotes || added || len(temps) != 0 {
		t.Fatalf("AddTemp for note descendant = (inNotes=%v added=%v err=%v hasTemps=%v)", inNotes, added, err, len(temps) != 0)
	}

	// 临时区路径导入笔记区后自动从临时区迁出
	other := filepath.Join(base, "scratch.md")
	if err := os.WriteFile(other, []byte("# scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := idx.AddTemp(other); err != nil {
		t.Fatal(err)
	}
	if _, temps, _ := idx.VisibleSections("", ""); len(temps) == 0 {
		t.Fatal("expected temp entry")
	}
	if _, _, err := idx.AddNote(other, true); err != nil {
		t.Fatal(err)
	}
	if _, temps, _ := idx.VisibleSections("", ""); len(temps) != 0 {
		t.Fatal("importing temp item should move it out of temp section")
	}

	// 启动恢复缺失路径时保留置灰失效节点，并支持移除
	missingPath := filepath.Join(base, "gone-folder")
	idx2 := NewIndex()
	idx2.RestoreNotes([]fileio.MountedEntry{{Path: missingPath, IsDir: true}})
	notes, _, _ := idx2.VisibleSections("", "")
	if len(notes) != 1 || !notes[0].Missing || !notes[0].IsDir || notes[0].Name != "gone-folder" {
		t.Fatalf("missing restored note = %+v", notes)
	}
	if !idx2.RemoveNote(notes[0].Path) || idx2.HasNotes() {
		t.Fatal("RemoveNote should remove missing entry")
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
	if _, _, _, err := idx.AddTemp(dir); err != nil {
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
		_, _, rows := idx.VisibleSections(tc.query, "")
		for _, row := range rows {
			got = append(got, row.Name)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("search %q = %v, want %v", tc.query, got, tc.want)
		}
	}
	if _, _, rows := idx.VisibleSections(" \t ", ""); len(rows) != 4 || !rows[0].IsDir {
		t.Fatalf("blank search should restore the tree: %+v", rows)
	}
}

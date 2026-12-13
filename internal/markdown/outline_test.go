package markdown

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestParseOutlineHierarchyAndDuplicateSlugs(t *testing.T) {
	src := "" +
		"# 程序运行前\n\n" +
		"## 概念\n\n" +
		"### 进程与线程\n\n" +
		"```go\n" +
		"# 代码块内的伪标题\n" +
		"```\n\n" +
		"### 虚拟内存\n\n" +
		"概念\n" +
		"----\n"

	idx := ParseOutline(src, 42)
	if idx.Version != 42 {
		t.Fatalf("Version = %d, want 42", idx.Version)
	}
	if len(idx.Items) != 5 {
		t.Fatalf("len(Items) = %d, want 5: %+v", len(idx.Items), idx.Items)
	}

	wantTexts := []string{"程序运行前", "概念", "进程与线程", "虚拟内存", "概念"}
	wantLevels := []int{1, 2, 3, 3, 2}
	wantLines := []int{1, 3, 5, 11, 13}
	wantSlugs := []string{"程序运行前", "概念", "进程与线程", "虚拟内存", "概念-1"}

	for i, it := range idx.Items {
		if it.Ordinal != i {
			t.Fatalf("item %d Ordinal = %d", i, it.Ordinal)
		}
		if it.Text != wantTexts[i] || it.Level != wantLevels[i] || it.SourceLine != wantLines[i] || it.Slug != wantSlugs[i] {
			t.Fatalf("item %d = %+v, want text=%q level=%d line=%d slug=%q", i, it, wantTexts[i], wantLevels[i], wantLines[i], wantSlugs[i])
		}
	}

	rows := BuildOutlineRows(idx.Items)
	if len(rows) != 5 {
		t.Fatalf("len(rows) = %d, want 5", len(rows))
	}
	// Tree shape:
	// 0: 程序运行前 (depth 0, hasChildren=true, isLast=true)
	//   1: 概念 (depth 1, guides=nil, hasChildren=true, isLast=false)
	//     2: 进程与线程 (depth 2, guides=[true], isLast=false)
	//     3: 虚拟内存 (depth 2, guides=[true], isLast=true)
	//   4: 概念 (depth 1, guides=nil, hasChildren=false, isLast=true)
	if rows[0].Depth != 0 || !rows[0].IsLast || !rows[0].HasChildren {
		t.Fatalf("row 0 = %+v", rows[0])
	}
	if rows[1].Depth != 1 || rows[1].IsLast || !rows[1].HasChildren || len(rows[1].Guides) != 0 {
		t.Fatalf("row 1 = %+v", rows[1])
	}
	if rows[2].Depth != 2 || rows[2].IsLast || !slices.Equal(rows[2].Guides, []bool{true}) {
		t.Fatalf("row 2 = %+v", rows[2])
	}
	if rows[3].Depth != 2 || !rows[3].IsLast || !slices.Equal(rows[3].Guides, []bool{true}) {
		t.Fatalf("row 3 = %+v", rows[3])
	}
	if rows[4].Depth != 1 || !rows[4].IsLast || rows[4].HasChildren || len(rows[4].Guides) != 0 {
		t.Fatalf("row 4 = %+v", rows[4])
	}
}

func TestAnchorBlockResolution(t *testing.T) {
	src := "# One\n\nParagraph\n\n## Dup\n\n## Dup\n"
	idx := ParseOutline(src, 1)
	doc := parser.New(parser.GFM)
	doc.Set(src)

	gotOrd := ResolveAnchorBlock(doc, idx, OutlineAnchor(2))
	if gotOrd < 0 || gotOrd >= doc.Len() || doc.Block(gotOrd).Kind != parser.Heading {
		t.Fatalf("ResolveAnchorBlock(mdx-h:2) = %d, want a heading block", gotOrd)
	}
	ordinal := 0
	for i := 1; i < gotOrd; i++ {
		if doc.Block(i).Kind == parser.Heading {
			ordinal++
		}
	}
	if ordinal != 2 {
		t.Fatalf("ResolveAnchorBlock(mdx-h:2) = %d (ordinal %d), want ordinal 2", gotOrd, ordinal)
	}
	if gotSlug := ResolveAnchorBlock(doc, idx, "dup-1"); gotSlug != gotOrd {
		t.Fatalf("ResolveAnchorBlock(dup-1) = %d, want %d", gotSlug, gotOrd)
	}
	if got := ResolveAnchorBlock(doc, idx, "missing"); got != -1 {
		t.Fatalf("ResolveAnchorBlock(missing) = %d, want -1", got)
	}
}

func TestOutlineMatchesHeadingsOutsideDetails(t *testing.T) {
	src := "# Visible\n\n<details>\n<summary>Fold</summary>\n\n## Collapsed heading\n\n</details>\n\n# After disclosure\n"
	idx := ParseOutline(src, 1)
	if len(idx.Items) != 2 || idx.Items[1].Text != "After disclosure" || idx.Items[1].SourceLine != 10 {
		t.Fatalf("outline disagrees with visible preview headings: %+v", idx.Items)
	}
}

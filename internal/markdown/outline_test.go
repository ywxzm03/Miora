package markdown

import (
	"slices"
	"testing"
)

func TestOutlineIgnoresSingleDashBelowParagraph(t *testing.T) {
	const source = "接入网络\n-\n\n> 引用正文\n> -\n\n真正的标题\n--\n\n## 显式标题\n-\n"
	outline := ParseOutline(source, 1)
	if len(outline.Items) != 2 || outline.Items[0].Text != "真正的标题" || outline.Items[0].SourceLine != 7 || outline.Items[1].Text != "显式标题" {
		t.Fatalf("unexpected outline: %+v", outline.Items)
	}
}

func TestParseOutlineHierarchyAndRepeatedHeadings(t *testing.T) {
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

	for i, it := range idx.Items {
		if it.Ordinal != i {
			t.Fatalf("item %d Ordinal = %d", i, it.Ordinal)
		}
		if it.Text != wantTexts[i] || it.Level != wantLevels[i] || it.SourceLine != wantLines[i] {
			t.Fatalf("item %d = %+v, want text=%q level=%d line=%d", i, it, wantTexts[i], wantLevels[i], wantLines[i])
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

func TestOutlineMatchesHeadingsOutsideDetails(t *testing.T) {
	src := "# Visible\n\n<details>\n<summary>Fold</summary>\n\n## Collapsed heading\n\n</details>\n\n# After disclosure\n"
	idx := ParseOutline(src, 1)
	if len(idx.Items) != 2 || idx.Items[1].Text != "After disclosure" || idx.Items[1].SourceLine != 10 {
		t.Fatalf("outline disagrees with visible preview headings: %+v", idx.Items)
	}
}

func TestParseOutlineFastParity(t *testing.T) {
	src := "---\ntitle: # Not a heading\n---\n\n" +
		"# 顶层 **加粗** 标题\n\n" +
		"```go\n# fence heading\n```\n\n" +
		"$$\n# math heading\n$$\n\n" +
		"<!--\n## commented heading\n-->\n\n" +
		"<details>\n<summary>Fold</summary>\n\n## Hidden\n\n</details>\n\n" +
		"Setext 标题\n---\n\n" +
		"单横线段落\n-\n\n" +
		"> ## 引用标题\n\n" +
		"### 结尾标题 ###\n"

	got := parseOutlineFast(src, 7)
	want := ParseOutline(src, 7)
	if got.Version != want.Version || !slices.Equal(got.Items, want.Items) {
		t.Fatalf("parseOutlineFast mismatch:\ngot:  %+v\nwant: %+v", got.Items, want.Items)
	}

	// 验证任意分块边界下的流式扫描与整串解析完全一致
	chunked := ParseOutlineChunks(64*1024, func(yield func(string) bool) {
		for i := 0; i < len(src); i += 13 {
			if !yield(src[i:min(i+13, len(src))]) {
				return
			}
		}
	}, 7)
	if chunked.Version != want.Version || !slices.Equal(chunked.Items, want.Items) {
		t.Fatalf("ParseOutlineChunks mismatch:\ngot:  %+v\nwant: %+v", chunked.Items, want.Items)
	}
}

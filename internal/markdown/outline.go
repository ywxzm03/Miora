package markdown

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// HeadingItem 表示从文档解析出的单个标题扁平记录。
type HeadingItem struct {
	Ordinal    int
	Level      int
	Text       string
	SourceLine int
}

// OutlineIndex 表示某版本文档的大纲索引。
type OutlineIndex struct {
	Version uint64
	Items   []HeadingItem
}

// OutlineRow 表示大纲面板渲染用的一行（含树形圆角引导线元数据）。
type OutlineRow struct {
	Item        HeadingItem
	Depth       int
	Guides      []bool
	IsLast      bool
	HasChildren bool
}

// ParseOutline parses Markdown with PreviewExtensions and extracts heading text and source lines.
func ParseOutline(src string, version uint64) OutlineIndex {
	src = NormalizePreviewMarkdown(src)
	doc := parser.New(PreviewExtensions)
	doc.Set(src)

	idx := OutlineIndex{Version: version}

	// Track line numbers incrementally in a single forward scan across src.
	line := 1
	cursor := 0
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Heading || IsSingleDashSetextHeading(src, b) {
			continue
		}
		if b.Start > cursor {
			line += strings.Count(src[cursor:b.Start], "\n")
			cursor = b.Start
		}
		text := strings.TrimSpace(parser.PlainText(doc.Inlines(i)))
		ord := len(idx.Items)
		idx.Items = append(idx.Items, HeadingItem{
			Ordinal:    ord,
			Level:      b.Level,
			Text:       text,
			SourceLine: line,
		})
	}
	return idx
}

// IsSingleDashSetextHeading distinguishes a pending list marker from an underline.
func IsSingleDashSetextHeading(src string, b *parser.Block) bool {
	if b.Level != 2 {
		return false
	}
	if tail, ok := strings.CutPrefix(src[b.Start:b.End], "##"); ok && (tail == "" || tail[0] == ' ' || tail[0] == '\t') {
		return false
	}
	// MyGo 的 Setext 块结束于标题正文，下一行才是下划线
	_, rest, _ := strings.Cut(src[b.End:], "\n")
	underline, _, _ := strings.Cut(rest, "\n")
	return strings.TrimLeft(strings.TrimSpace(underline), "> \t") == "-"
}

// HeadingAtLine returns the ordinal of the last heading at or above 1-based line, or -1 if none.
func HeadingAtLine(items []HeadingItem, line int) int {
	if len(items) == 0 || line < items[0].SourceLine {
		return -1
	}
	i := sort.Search(len(items), func(k int) bool {
		return items[k].SourceLine > line
	})
	return items[i-1].Ordinal
}

// BuildOutlineRows normalizes headings into a nested tree and precomputes curved guide lines per row.
func BuildOutlineRows(items []HeadingItem) []OutlineRow {
	if len(items) == 0 {
		return nil
	}
	type node struct {
		item     HeadingItem
		children []*node
	}
	var roots []*node
	var stack []*node
	for _, it := range items {
		n := &node{item: it}
		for len(stack) > 0 && stack[len(stack)-1].item.Level >= it.Level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, n)
		} else {
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, n)
		}
		stack = append(stack, n)
	}

	rows := make([]OutlineRow, 0, len(items))
	var walk func(list []*node, depth int, guides []bool)
	walk = func(list []*node, depth int, guides []bool) {
		for i, n := range list {
			isLast := i == len(list)-1
			var rowGuides []bool
			if len(guides) > 0 {
				rowGuides = append([]bool(nil), guides...)
			}
			rows = append(rows, OutlineRow{
				Item:        n.item,
				Depth:       depth,
				Guides:      rowGuides,
				IsLast:      isLast,
				HasChildren: len(n.children) > 0,
			})
			if len(n.children) > 0 {
				nextGuides := guides
				if depth > 0 {
					nextGuides = append(append([]bool(nil), guides...), !isLast)
				}
				walk(n.children, depth+1, nextGuides)
			}
		}
	}
	walk(roots, 0, nil)
	return rows
}

// FilterOutlineRows returns hierarchical rows when query is empty, or flat matched rows otherwise.
func FilterOutlineRows(items []HeadingItem, query string) []OutlineRow {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return BuildOutlineRows(items)
	}
	var rows []OutlineRow
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Text), q) {
			rows = append(rows, OutlineRow{
				Item:   it,
				Depth:  0,
				IsLast: true,
			})
		}
	}
	return rows
}

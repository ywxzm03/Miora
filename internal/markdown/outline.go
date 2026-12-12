package markdown

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/markdown/parser"
)

const anchorPrefix = "mdx-h:"

// HeadingItem 表示从文档解析出的单个标题扁平记录。
type HeadingItem struct {
	Ordinal    int
	Level      int
	Text       string
	Slug       string
	SourceLine int
}

// OutlineIndex 表示某版本文档的大纲索引与锚点查表。
type OutlineIndex struct {
	Version   uint64
	Items     []HeadingItem
	SlugToOrd map[string]int
}

// OutlineRow 表示大纲面板渲染用的一行（含树形圆角引导线元数据）。
type OutlineRow struct {
	Item        HeadingItem
	Depth       int
	Guides      []bool
	IsLast      bool
	HasChildren bool
}

// OutlineAnchor builds the reserved AnchorBlock name for heading ordinal.
func OutlineAnchor(ordinal int) string {
	return anchorPrefix + strconv.Itoa(ordinal)
}

// headingSlug 生成与 MyGo、GitHub 一致的标题 slug。
func headingSlug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseOutline parses Markdown with PreviewExtensions and extracts headings with deduplicated GitHub slugs.
func ParseOutline(src string, version uint64) OutlineIndex {
	src = NormalizePreviewMarkdown(src)
	doc := parser.New(PreviewExtensions)
	doc.Set(src)

	idx := OutlineIndex{
		Version:   version,
		SlugToOrd: make(map[string]int),
	}
	seen := make(map[string]int)

	// Track line numbers incrementally in a single forward scan across src.
	line := 1
	cursor := 0
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Heading {
			continue
		}
		if b.Start > cursor {
			line += strings.Count(src[cursor:b.Start], "\n")
			cursor = b.Start
		}
		text := strings.TrimSpace(parser.PlainText(doc.Inlines(i)))
		base := headingSlug(text)
		slug := base
		for _, taken := seen[slug]; taken; _, taken = seen[slug] {
			seen[base]++
			slug = base + "-" + strconv.Itoa(seen[base])
		}
		seen[slug] = 0

		ord := len(idx.Items)
		idx.Items = append(idx.Items, HeadingItem{
			Ordinal:    ord,
			Level:      b.Level,
			Text:       text,
			Slug:       slug,
			SourceLine: line,
		})
		if slug != "" {
			idx.SlugToOrd[slug] = ord
		}
	}
	return idx
}

// ResolveAnchorBlock resolves internal outline anchors ("mdx-h:<ord>") and deduplicated slugs against doc.
func ResolveAnchorBlock(doc *parser.Document, idx OutlineIndex, name string) int {
	if raw, ok := strings.CutPrefix(name, anchorPrefix); ok {
		ord, err := strconv.Atoi(raw)
		if err != nil || ord < 0 {
			return -1
		}
		return nthHeadingBlock(doc, ord)
	}
	if ord, ok := idx.SlugToOrd[strings.ToLower(name)]; ok {
		return nthHeadingBlock(doc, ord)
	}
	return -1
}

// HeadingOrdinal returns the 0-based heading ordinal for a heading block index in doc.
func HeadingOrdinal(doc *parser.Document, blockIdx int) int {
	ord := 0
	for i := 1; i < blockIdx; i++ {
		if doc.Block(i).Kind == parser.Heading {
			ord++
		}
	}
	return ord
}

// HeadingOrdinals 一次扫描生成块索引到标题序号的映射
func HeadingOrdinals(doc *parser.Document) []int {
	ordinals := make([]int, doc.Len())
	ord := 0
	for i := 1; i < doc.Len(); i++ {
		if doc.Block(i).Kind != parser.Heading {
			continue
		}
		ordinals[i] = ord
		ord++
	}
	return ordinals
}

func nthHeadingBlock(doc *parser.Document, ord int) int {
	seen := 0
	for i := 1; i < doc.Len(); i++ {
		if doc.Block(i).Kind != parser.Heading {
			continue
		}
		if seen == ord {
			return i
		}
		seen++
	}
	return -1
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

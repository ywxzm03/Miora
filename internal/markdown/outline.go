package markdown

import (
	"sort"
	"strings"
	"unsafe"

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
	// 大文档走单遍流式扫描，避免整篇构建完整 Markdown AST 与百兆临时分配
	if len(src) >= 32*1024 {
		return parseOutlineFast(src, version)
	}
	return parseOutlineAST(src, version)
}

// ParseOutlineChunks 流式解析分块快照的大纲；大文档直接流式扫描，避免整篇拷贝 string
func ParseOutlineChunks(totalBytes int, chunks func(func(string) bool), version uint64) OutlineIndex {
	if totalBytes >= 32*1024 {
		return parseOutlineFastIter(func(yield func(string) bool) {
			var pending []byte
			chunks(func(chunk string) bool {
				for len(chunk) > 0 {
					nl := strings.IndexByte(chunk, '\n')
					if nl < 0 {
						pending = append(pending, chunk...)
						return true
					}
					if len(pending) > 0 {
						pending = append(pending, chunk[:nl]...)
						line := unsafe.String(unsafe.SliceData(pending), len(pending))
						pending = pending[:0]
						if !yield(line) {
							return false
						}
					} else if !yield(chunk[:nl]) {
						return false
					}
					chunk = chunk[nl+1:]
				}
				return true
			})
			if len(pending) > 0 {
				yield(unsafe.String(unsafe.SliceData(pending), len(pending)))
			}
		}, version)
	}
	var b strings.Builder
	b.Grow(totalBytes)
	chunks(func(chunk string) bool {
		b.WriteString(chunk)
		return true
	})
	return parseOutlineAST(b.String(), version)
}

func parseOutlineAST(src string, version uint64) OutlineIndex {
	// 大纲只需结构标题，无需为非标题正文做 bold+code 重写
	norm := src
	if hasCaseInsensitiveSubstr(norm, "<details") || hasCaseInsensitiveSubstr(norm, "<table") || hasCaseInsensitiveSubstr(norm, "<svg") {
		norm = preserveHTMLContainerBlankLines(norm)
	}
	if strings.Contains(src, "<!--") {
		norm = stripPreviewHTMLComments(norm)
	}
	doc := parser.New(PreviewExtensions)
	doc.Set(norm)

	idx := OutlineIndex{Version: version}

	// Track line numbers incrementally in a single forward scan across norm.
	line := 1
	cursor := 0
	for i := 1; i < doc.Len(); i++ {
		b := doc.Block(i)
		if b.Kind != parser.Heading || IsSingleDashSetextHeading(norm, b) {
			continue
		}
		if b.Start > cursor {
			line += strings.Count(norm[cursor:b.Start], "\n")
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

func parseOutlineFast(src string, version uint64) OutlineIndex {
	return parseOutlineFastIter(func(yield func(string) bool) {
		for pos := 0; pos < len(src); {
			nl := strings.IndexByte(src[pos:], '\n')
			if nl < 0 {
				yield(src[pos:])
				return
			}
			if !yield(src[pos : pos+nl]) {
				return
			}
			pos += nl + 1
		}
	}, version)
}

func parseOutlineFastIter(forEachLine func(func(string) bool), version uint64) OutlineIndex {
	idx := OutlineIndex{Version: version}
	var (
		inlineDoc    *parser.Document
		inFront      bool
		fenceChar    byte
		fenceLen     int
		inMath       bool
		inComment    bool
		htmlTag      string
		htmlDepth    int
		prevLineNum  int
		prevParaBuf  []byte
		prevParaOpen bool
		prevBlank    = true
		lineNum      = 0
	)
	plainHeading := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return ""
		}
		if !strings.ContainsAny(raw, "*_`[\\<&~$") {
			// 拷贝标题短串，避免大纲长期引用整份大文件底层字节数组
			return strings.Clone(raw)
		}
		if inlineDoc == nil {
			inlineDoc = parser.New(PreviewExtensions)
		}
		inlineDoc.Set("# " + raw + "\n")
		if inlineDoc.Len() > 1 {
			return strings.Clone(strings.TrimSpace(parser.PlainText(inlineDoc.Inlines(1))))
		}
		return strings.Clone(raw)
	}

	forEachLine(func(rawLine string) bool {
		lineNum++
		line := strings.TrimSuffix(rawLine, "\r")

		// 1. Frontmatter（仅首行 --- 起头）
		if lineNum == 1 && strings.TrimSpace(line) == "---" {
			inFront = true
			prevParaOpen = false
			prevBlank = false
			return true
		}
		if inFront {
			if t := strings.TrimSpace(line); t == "---" || t == "..." {
				inFront = false
			}
			prevParaOpen = false
			prevBlank = false
			return true
		}

		// 2. HTML 注释多行跳过
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
			prevParaOpen = false
			prevBlank = false
			return true
		}

		// 3. <details>/<table>/<svg> 容器跳过
		if htmlDepth > 0 {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "<"+htmlTag) {
				htmlDepth++
			}
			if strings.Contains(lower, "</"+htmlTag+">") {
				htmlDepth--
				if htmlDepth <= 0 {
					htmlDepth = 0
					htmlTag = ""
				}
			}
			prevParaOpen = false
			prevBlank = false
			return true
		}

		// 剥离引用前缀（> ）以处理引用内围栏与标题
		content := stripQuotePrefixForOutline(line)
		leadSpaces := countLeadingSpaces(content)
		trimmed := strings.TrimSpace(content)

		// 4. 围栏代码块跳过
		if fenceLen > 0 {
			if leadSpaces <= 3 && isClosingFenceLine(trimmed, fenceChar, fenceLen) {
				fenceChar, fenceLen = 0, 0
			}
			prevParaOpen = false
			prevBlank = false
			return true
		}

		// 5. 数学块 $$ 跳过
		if inMath {
			if leadSpaces <= 3 && trimmed == "$$" {
				inMath = false
			}
			prevParaOpen = false
			prevBlank = false
			return true
		}

		if trimmed == "" {
			prevParaOpen = false
			prevBlank = true
			return true
		}

		// 缩进代码块（前一行空且缩进 >= 4 空格或 Tab）
		if prevBlank && (leadSpaces >= 4 || (len(content) > 0 && content[0] == '\t')) {
			prevParaOpen = false
			prevBlank = false
			return true
		}

		// 开启围栏代码 / 数学块 / HTML 注释 / HTML 容器
		if leadSpaces <= 3 {
			if ch, n, ok := openingFencePrefix(trimmed); ok {
				fenceChar, fenceLen = ch, n
				prevParaOpen = false
				prevBlank = false
				return true
			}
			if strings.HasPrefix(trimmed, "$$") {
				rest := strings.TrimSpace(trimmed[2:])
				if rest == "" || !strings.HasSuffix(rest, "$$") {
					inMath = true
				}
				prevParaOpen = false
				prevBlank = false
				return true
			}
			if strings.HasPrefix(trimmed, "<!--") {
				if !strings.Contains(trimmed[4:], "-->") {
					inComment = true
				}
				prevParaOpen = false
				prevBlank = false
				return true
			}
			if tag := previewHTMLContainerTag(trimmed); tag != "" {
				if !strings.Contains(strings.ToLower(trimmed), "</"+tag+">") {
					htmlTag = tag
					htmlDepth = 1
				}
				prevParaOpen = false
				prevBlank = false
				return true
			}
		}

		// 6. ATX 标题 (#..######)
		if leadSpaces <= 3 && len(trimmed) > 0 && trimmed[0] == '#' {
			level := 0
			for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
				level++
			}
			if level > 0 && (level == len(trimmed) || trimmed[level] == ' ' || trimmed[level] == '\t') {
				text := stripATXClosingHashes(trimmed[level:])
				idx.Items = append(idx.Items, HeadingItem{
					Ordinal:    len(idx.Items),
					Level:      level,
					Text:       plainHeading(text),
					SourceLine: lineNum,
				})
				prevParaOpen = false
				prevBlank = false
				return true
			}
		}

		// 7. Setext 标题下划线（排除单独的 "-"）
		if prevParaOpen && leadSpaces <= 3 && trimmed != "-" {
			if level := setextUnderlineLevel(trimmed); level > 0 {
				idx.Items = append(idx.Items, HeadingItem{
					Ordinal:    len(idx.Items),
					Level:      level,
					Text:       plainHeading(unsafe.String(unsafe.SliceData(prevParaBuf), len(prevParaBuf))),
					SourceLine: prevLineNum,
				})
				prevParaOpen = false
				prevBlank = false
				return true
			}
		}

		// 普通段落首行记录（供 Setext 判断），复用缓冲避免跨块切片别名与多行拼接分配
		if !prevParaOpen {
			prevParaBuf = append(prevParaBuf[:0], trimmed...)
			prevLineNum = lineNum
			prevParaOpen = true
		} else {
			prevParaBuf = append(prevParaBuf, ' ')
			prevParaBuf = append(prevParaBuf, trimmed...)
		}
		prevBlank = false
		return true
	})
	return idx
}

func stripQuotePrefixForOutline(line string) string {
	for {
		i := 0
		for i < len(line) && i < 3 && line[i] == ' ' {
			i++
		}
		if i < len(line) && line[i] == '>' {
			i++
			if i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			line = line[i:]
			continue
		}
		return line
	}
}

func countLeadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func stripATXClosingHashes(s string) string {
	s = strings.TrimSpace(s)
	end := len(s)
	for end > 0 && s[end-1] == '#' {
		end--
	}
	if end == 0 {
		return ""
	}
	if end < len(s) && (s[end-1] == ' ' || s[end-1] == '\t') {
		return strings.TrimSpace(s[:end])
	}
	return s
}

func setextUnderlineLevel(trimmed string) int {
	if len(trimmed) == 0 {
		return 0
	}
	ch := trimmed[0]
	if ch != '=' && ch != '-' {
		return 0
	}
	for i := 1; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return 0
		}
	}
	if ch == '=' {
		return 1
	}
	return 2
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

package markdown

import (
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// ListDepth returns the 0-based nesting depth of a parser.List block.
func ListDepth(d *parser.Document, listIdx int) int {
	depth := 0
	for p := d.Block(listIdx).Parent; p > 0; p = d.Block(p).Parent {
		if d.Block(p).Kind == parser.List {
			depth++
		}
	}
	return depth
}

// InsidePlainQuote reports whether blockIdx is nested inside a non-alert blockquote.
func InsidePlainQuote(d *parser.Document, blockIdx int) bool {
	for p := d.Block(blockIdx).Parent; p > 0; p = d.Block(p).Parent {
		b := d.Block(p)
		if b.Kind == parser.Quote && b.Alert == parser.NoAlert {
			return true
		}
	}
	return false
}

// SourceLineAt returns the 1-based line number of byte offset off in src.
func SourceLineAt(src string, off int) int {
	if off < 0 {
		off = 0
	}
	if off > len(src) {
		off = len(src)
	}
	return 1 + strings.Count(src[:off], "\n")
}

// ExtractChildBlockMarkdown reconstructs standalone Markdown for a single
// non-list child block inside a list item so a nested markdown.View can render
// it identically (while stripping enclosing list and blockquote prefixes).
func ExtractChildBlockMarkdown(d *parser.Document, blockIdx int) string {
	b := d.Block(blockIdx)
	switch b.Kind {
	case parser.Paragraph, parser.HTMLBlock:
		return strings.TrimRight(d.Lines(blockIdx), "\n")
	case parser.Heading:
		level := max(1, min(b.Level, 6))
		return strings.Repeat("#", level) + " " + strings.TrimSpace(d.Lines(blockIdx))
	case parser.ThematicBreak:
		return "---"
	case parser.CodeBlock:
		body := d.Lines(blockIdx)
		if b.Fenced {
			fence := safeBacktickFence(body)
			info := strings.TrimSpace(b.Info())
			if body != "" && !strings.HasSuffix(body, "\n") {
				body += "\n"
			}
			return fence + info + "\n" + body + fence
		}
		return indentLines(body, "    ")
	case parser.Quote, parser.Table:
		return dedentContainerSlice(d, blockIdx)
	default:
		return ""
	}
}

// ExtractLinkRefDefs extracts top-level Markdown link reference definition lines
// (e.g. "[id]: https://example.com") outside fenced code blocks so child views
// rendered for list items can resolve reference links defined elsewhere.
func ExtractLinkRefDefs(src string) string {
	lines := strings.Split(src, "\n")
	var defs []string
	var fenceChar byte
	fenceLen := 0

	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if fenceLen > 0 {
			if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if ch, n, ok := openingFencePrefix(trimmed); ok {
			fenceChar, fenceLen = ch, n
			continue
		}
		if looksLikeLinkRefDef(line) {
			defs = append(defs, line)
		}
	}
	return strings.Join(defs, "\n")
}

func safeBacktickFence(body string) string {
	longest := 2
	cur := 0
	for i := 0; i < len(body); i++ {
		if body[i] == '`' {
			cur++
			if cur > longest {
				longest = cur
			}
		} else {
			cur = 0
		}
	}
	return strings.Repeat("`", longest+1)
}

func indentLines(s, prefix string) string {
	trimmed := strings.TrimRight(s, "\n")
	if trimmed == "" {
		return prefix
	}
	lines := strings.Split(trimmed, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func dedentContainerSlice(d *parser.Document, blockIdx int) string {
	src := d.Source()
	b := d.Block(blockIdx)
	if b.Start < 0 || b.End > len(src) || b.Start >= b.End {
		return ""
	}
	quoteDepth := 0
	for p := b.Parent; p > 0; p = d.Block(p).Parent {
		if d.Block(p).Kind == parser.Quote {
			quoteDepth++
		}
	}
	col := columnOnLine(src, b.Start)
	raw := strings.TrimRight(src[b.Start:b.End], "\r\n")
	lines := strings.Split(raw, "\n")
	for i := 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		line = stripContainerPrefix(line, quoteDepth, col)
		lines[i] = line
	}
	lines[0] = strings.TrimRight(lines[0], "\r")
	return strings.Join(lines, "\n")
}

func columnOnLine(src string, off int) int {
	lineStart := strings.LastIndexByte(src[:off], '\n') + 1
	col := 0
	for i := lineStart; i < off; i++ {
		if src[i] == '\t' {
			col += 4 - col%4
		} else {
			col++
		}
	}
	return col
}

func stripContainerPrefix(line string, quoteDepth, targetCol int) string {
	i, col := 0, 0
	for q := 0; q < quoteDepth; q++ {
		for i < len(line) && line[i] == ' ' && col < targetCol {
			i++
			col++
		}
		if i < len(line) && line[i] == '>' {
			i++
			col++
			if i < len(line) && line[i] == ' ' {
				i++
				col++
			}
		}
	}
	for i < len(line) && col < targetCol {
		if line[i] == ' ' {
			i++
			col++
		} else if line[i] == '\t' {
			i++
			col += 4 - col%4
		} else {
			break
		}
	}
	return line[i:]
}

func openingFencePrefix(trimmed string) (byte, int, bool) {
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.ContainsRune(trimmed[n:], '`') {
		return 0, 0, false
	}
	return ch, n, true
}

func isClosingFenceLine(trimmed string, ch byte, minLen int) bool {
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= minLen && strings.Trim(trimmed[n:], " \t") == ""
}

func looksLikeLinkRefDef(line string) bool {
	s := line
	spaces := 0
	for spaces < len(s) && spaces < 3 && s[spaces] == ' ' {
		spaces++
	}
	s = s[spaces:]
	if len(s) < 5 || s[0] != '[' {
		return false
	}
	closeIdx := strings.Index(s[1:], "]:")
	if closeIdx <= 0 {
		return false
	}
	rest := strings.TrimSpace(s[1+closeIdx+2:])
	return rest != ""
}

package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

type byteReplacement struct {
	start int
	end   int
	text  string
}

type SourceRange struct {
	Start int
	End   int
}

// NormalizePreviewMarkdown 预处理预览源码，严格保持行数以确保源码行映射不变。
// 处理 details/table 内空行、隐藏 HTML 注释，并修正包裹行内代码的 ** 配对。
func NormalizePreviewMarkdown(src string) string {
	out := src
	if hasCaseInsensitiveSubstr(out, "<details") || hasCaseInsensitiveSubstr(out, "<table") || hasCaseInsensitiveSubstr(out, "<svg") {
		out = preserveHTMLContainerBlankLines(out)
	}
	if strings.Contains(src, "<!--") {
		out = stripPreviewHTMLComments(out)
	}
	if strings.Contains(out, "**") && strings.Contains(out, "`") {
		out = rewriteNonFlankingBoldCode(out)
	}
	return out
}

func rewriteNonFlankingBoldCode(src string) string {
	d := parser.New(PreviewExtensions)
	d.Set(src)
	return applyReplacements(src, nonFlankingBoldCodeRewrites(src, d))
}

// PreviewBoldCodeMarkers returns the ** delimiters the preview parser repairs.
func PreviewBoldCodeMarkers(src string, d *parser.Document) []SourceRange {
	if !strings.Contains(src, "**") || !strings.Contains(src, "`") {
		return nil
	}
	rewrites := nonFlankingBoldCodeRewrites(src, d)
	out := make([]SourceRange, 0, len(rewrites))
	for _, rewrite := range rewrites {
		out = append(out, SourceRange{Start: rewrite.start, End: rewrite.end})
	}
	return out
}

func nonFlankingBoldCodeRewrites(src string, d *parser.Document) []byteReplacement {
	var reps []byteReplacement
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
			if b.Start >= b.End {
				continue
			}
			seg := src[b.Start:b.End]
			if !strings.Contains(seg, "**") || !strings.Contains(seg, "`") {
				continue
			}
			reps = appendBoldCodeRewrites(reps, src, b.Start, b.End)
		}
	}
	return reps
}

func stripPreviewHTMLComments(src string) string {
	d := parser.New(PreviewExtensions)
	d.Set(src)

	var reps []byteReplacement
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start >= b.End {
			continue
		}
		switch b.Kind {
		case parser.HTMLBlock:
			// Details bodies are normalized when expanded; table comments are
			// handled by the HTML tokenizer. Do not scan their raw content here.
			if previewHTMLContainerTag(src[b.Start:b.End]) == "" {
				reps = appendHTMLBlockCommentStrips(reps, src, b.Start, b.End)
			}
		case parser.Paragraph, parser.Heading, parser.TableCell:
			for _, in := range d.Inlines(i) {
				if in.Kind == parser.HTML && IsHTMLComment(in.Text) && !strings.ContainsRune(src[in.Start:in.End], '\n') {
					reps = append(reps, byteReplacement{start: in.Start, end: in.End})
				}
			}
		}
	}
	return applyReplacements(src, reps)
}

func appendHTMLBlockCommentStrips(reps []byteReplacement, src string, base, limit int) []byteReplacement {
	seg := src[base:limit]
	var fenceChar byte
	fenceLen := 0

	for i := 0; i < len(seg); {
		if i == 0 || seg[i-1] == '\n' {
			lineEnd := strings.IndexByte(seg[i:], '\n')
			var line string
			if lineEnd < 0 {
				line = seg[i:]
			} else {
				line = seg[i : i+lineEnd]
			}
			trimmed := strings.TrimLeft(strings.TrimRight(line, "\r"), " \t")
			if fenceLen > 0 {
				if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
					fenceChar, fenceLen = 0, 0
				}
				if lineEnd < 0 {
					break
				}
				i += lineEnd + 1
				continue
			}
			if ch, n, ok := openingFencePrefix(trimmed); ok {
				fenceChar, fenceLen = ch, n
				if lineEnd < 0 {
					break
				}
				i += lineEnd + 1
				continue
			}
		}

		if strings.HasPrefix(seg[i:], "<!--") {
			endRel := strings.Index(seg[i+4:], "-->")
			if endRel < 0 {
				end := len(seg)
				reps = append(reps, byteReplacement{
					start: base + i,
					end:   base + end,
					text:  strings.Repeat("\n", strings.Count(seg[i:end], "\n")),
				})
				break
			}
			end := i + 4 + endRel + 3
			reps = append(reps, byteReplacement{
				start: base + i,
				end:   base + end,
				text:  strings.Repeat("\n", strings.Count(seg[i:end], "\n")),
			})
			i = end
			continue
		}
		i++
	}
	return reps
}

func preserveHTMLContainerBlankLines(src string) string {
	lines := strings.Split(src, "\n")
	d := parser.New(PreviewExtensions)
	d.Set(src)

	// 仅真实 HTML 块可作为容器，代码与数学中的标签不算
	modified := false
	line, cursor, firstFreeLine := 0, 0, 0
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind != parser.HTMLBlock {
			continue
		}
		line += strings.Count(src[cursor:b.Start], "\n")
		cursor = b.Start
		if line < firstFreeLine {
			continue
		}

		tag := previewHTMLContainerTag(src[b.Start:b.End])
		if tag == "" {
			continue
		}

		container := src
		if b.Parent > 0 {
			container = src[:d.Block(b.Parent).End]
		}
		quoteDepth := 0
		for parent := b.Parent; parent > 0; parent = d.Block(parent).Parent {
			if d.Block(parent).Kind == parser.Quote {
				quoteDepth++
			}
		}
		openEnd := findTagClose(container, b.Start)
		if openEnd < 0 {
			continue
		}
		closeStart, _ := findMatchingCloseTag(container, openEnd, tag, quoteDepth)
		if closeStart < 0 {
			continue
		}
		endLine := line + strings.Count(src[b.Start:closeStart], "\n")
		if endLine <= line {
			continue
		}
		// Keep the blockquote markers and list indentation on synthetic lines.
		prefix := []byte(src[strings.LastIndexByte(src[:b.Start], '\n')+1 : b.Start])
		for i, ch := range prefix {
			if ch != ' ' && ch != '\t' && ch != '>' {
				prefix[i] = ' '
			}
		}
		for k := line + 1; k < endLine; k++ {
			if strings.Trim(lines[k], " >\t\r") == "" && strings.Count(lines[k], ">") == quoteDepth {
				cr := ""
				if strings.HasSuffix(lines[k], "\r") {
					cr = "\r"
				}
				lines[k] = string(prefix) + mdxBlankLineSentinel + cr
				modified = true
			}
		}
		firstFreeLine = endLine + 1
	}

	if !modified {
		return src
	}
	return strings.Join(lines, "\n")
}

func previewHTMLContainerTag(src string) string {
	if hasTagPrefix(src, "details") {
		return "details"
	}
	if hasTagPrefix(src, "table") {
		return "table"
	}
	if hasTagPrefix(src, "svg") {
		return "svg"
	}
	return ""
}

func hasCaseInsensitiveSubstr(s, lowerNeedle string) bool {
	if len(s) < len(lowerNeedle) {
		return false
	}
	firstLower := lowerNeedle[0]
	firstUpper := firstLower
	if firstLower >= 'a' && firstLower <= 'z' {
		firstUpper = firstLower - 'a' + 'A'
	}
	for i := 0; i <= len(s)-len(lowerNeedle); i++ {
		if (s[i] == firstLower || s[i] == firstUpper) && strings.EqualFold(s[i:i+len(lowerNeedle)], lowerNeedle) {
			return true
		}
	}
	return false
}

func applyReplacements(src string, reps []byteReplacement) string {
	if len(reps) == 0 {
		return src
	}
	var out strings.Builder
	out.Grow(len(src) + len(reps)*8)
	cursor := 0
	for _, r := range reps {
		out.WriteString(src[cursor:r.start])
		out.WriteString(r.text)
		cursor = r.end
	}
	out.WriteString(src[cursor:])
	return out.String()
}

func appendBoldCodeRewrites(reps []byteReplacement, src string, base, limit int) []byteReplacement {
	seg := src[base:limit]
	for i := 0; i < len(seg); {
		switch seg[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(seg, i); end > i {
				i = end
			} else {
				i += countRun(seg, i, '`')
			}
		case '<':
			if end := scanAngleEnd(seg, i); end > i {
				i = end
			} else {
				i++
			}
		case '*':
			run := countRun(seg, i, '*')
			if run != 2 {
				i += run
				continue
			}
			afterOpen, afterOpenSize := utf8.DecodeRuneInString(seg[i+2:])
			if afterOpenSize == 0 || isPreviewSpace(afterOpen) {
				i += 2
				continue
			}
			beforeOpen := prevRuneOrNewline(seg, i)
			closePos, hasCode := findMatchingBoldClose(seg, i+2)
			if closePos < 0 {
				i += 2
				continue
			}
			beforeClose := prevRuneOrNewline(seg, closePos)
			afterClose := nextRuneOrNewline(seg, closePos+2)
			if !canStarOpen(beforeOpen, afterOpen) || !canStarClose(beforeClose, afterClose) {
				if hasCode {
					reps = append(reps,
						byteReplacement{start: base + i, end: base + i + 2, text: "<strong>"},
						byteReplacement{start: base + closePos, end: base + closePos + 2, text: "</strong>"},
					)
					i = closePos + 2
					continue
				}
				i += 2
				continue
			}
			i = closePos + 2
		default:
			i++
		}
	}
	return reps
}

func findMatchingBoldClose(seg string, start int) (closePos int, hasCode bool) {
	for i := start; i < len(seg); {
		switch seg[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(seg, i); end > i {
				hasCode = true
				i = end
			} else {
				i += countRun(seg, i, '`')
			}
		case '<':
			if end := scanAngleEnd(seg, i); end > i {
				i = end
			} else {
				i++
			}
		case '*':
			run := countRun(seg, i, '*')
			if run == 2 {
				beforeClose := prevRuneOrNewline(seg, i)
				if !isPreviewSpace(beforeClose) {
					return i, hasCode
				}
			}
			i += run
		default:
			i++
		}
	}
	return -1, false
}

func countRun(s string, i int, ch byte) int {
	j := i
	for j < len(s) && s[j] == ch {
		j++
	}
	return j - i
}

// scanCodeSpanEnd 返回匹配闭合反引号之后的位置，未匹配时返回 -1。
func scanCodeSpanEnd(s string, start int) int {
	n := countRun(s, start, '`')
	for i := start + n; i < len(s); {
		if s[i] == '`' {
			m := countRun(s, i, '`')
			if m == n {
				return i + m
			}
			i += m
			continue
		}
		i++
	}
	return -1
}

// scanAngleEnd skips an inline HTML tag or autolink starting at '<'.
func scanAngleEnd(s string, start int) int {
	if start+1 >= len(s) {
		return -1
	}
	next := s[start+1]
	if next != '/' && next != '!' && !isASCIIAlpha(next) {
		return -1
	}
	for i := start + 1; i < len(s); i++ {
		if s[i] == '\n' {
			return -1
		}
		if s[i] == '>' {
			return i + 1
		}
	}
	return -1
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func prevRuneOrNewline(s string, i int) rune {
	if i <= 0 {
		return '\n'
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

func nextRuneOrNewline(s string, i int) rune {
	if i >= len(s) {
		return '\n'
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}

// canStarOpen/canStarClose 与 mygo 解析器的 '*' 侧翼规则保持一致。
func canStarOpen(before, after rune) bool {
	if isPreviewSpace(after) {
		return false
	}
	if isPreviewCJK(before) || isPreviewCJK(after) {
		return true
	}
	return !isPreviewPunct(after) || isPreviewSpace(before) || isPreviewPunct(before)
}

func canStarClose(before, after rune) bool {
	if isPreviewSpace(before) {
		return false
	}
	if isPreviewCJK(before) || isPreviewCJK(after) {
		return true
	}
	return !isPreviewPunct(before) || isPreviewSpace(after) || isPreviewPunct(after)
}

func isPreviewSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || unicode.Is(unicode.Zs, r)
}

func isPreviewPunct(r rune) bool {
	if r < utf8.RuneSelf {
		return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", byte(r)) >= 0
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isPreviewCJK(r rune) bool {
	if r < 0x2E80 {
		return r >= 0x2018 && r <= 0x201F
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF)
}

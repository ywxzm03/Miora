package markdown

import (
	"slices"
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

// NormalizePreviewMarkdown rewrites non-flanking **...** pairs wrapping inline
// code spans (such as foo**`test`**bar, C**`main`**, or **`test`**s) into
// <strong>...</strong> for preview rendering so mygo's CommonMark delimiter
// rules do not leave literal asterisks or mis-pair adjacent markers.
//
// Line counts are strictly preserved so source-line mappings (e.g. code block
// fence editing) remain exact. Code blocks, inline code contents, escaped
// asterisks, and standard flanking **...** spans are left untouched.
func NormalizePreviewMarkdown(src string) string {
	if !strings.Contains(src, "**") || !strings.Contains(src, "`") {
		return src
	}

	d := parser.New(parser.GFM)
	d.Set(src)

	var reps []byteReplacement
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
			if b.Start < 0 || b.End > len(src) || b.Start >= b.End {
				continue
			}
			reps = appendBoldCodeRewrites(reps, src, b.Start, b.End)
		}
	}
	if len(reps) == 0 {
		return src
	}

	slices.SortFunc(reps, func(a, b byteReplacement) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})

	var out strings.Builder
	out.Grow(len(src) + len(reps)*8)
	cursor := 0
	for _, r := range reps {
		if r.start < cursor {
			continue
		}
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

// scanCodeSpanEnd returns the byte index right after the closing backtick run
// matching the opening run at start, or -1 if unmatched.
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

// canStarOpen and canStarClose mirror mygo/ui/markdown/parser's '*' flanking rules.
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

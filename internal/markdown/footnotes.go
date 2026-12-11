package markdown

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
)

const PreviewFootnoteAnchorPrefix = "mdx-fn:"

var footnoteLabelPattern = regexp.MustCompile(`\[\^([^\]\r\n]+)\]`)

// LinkInheritedFootnotes reconnects references in a separately parsed preview
// fragment to the document's footnotes while keeping its source line numbers.
func LinkInheritedFootnotes(src string, number func(label string) int) string {
	if number == nil || !strings.Contains(src, "[^") {
		return src
	}
	var defs strings.Builder
	numbers := make(map[string]int)
	for _, match := range footnoteLabelPattern.FindAllStringSubmatch(src, -1) {
		label := parser.NormalizeLabel(match[1])
		if _, seen := numbers[label]; seen {
			continue
		}
		n := number(label)
		numbers[label] = n
		if n > 0 {
			defs.WriteString("\n[^" + match[1] + "]: inherited\n")
		}
	}
	if defs.Len() == 0 {
		return src
	}

	// Temporary definitions let the Markdown parser distinguish references from
	// code, escaped brackets, and footnotes defined locally in the fragment.
	d := parser.New(PreviewExtensions)
	d.Set(src + "\n" + defs.String())
	var replacements []byteReplacement
	for i := 1; i < d.Len() && d.Block(i).Start < len(src); i++ {
		for _, in := range d.Inlines(i) {
			if in.Kind != parser.FootnoteRef || in.End > len(src) {
				continue
			}
			idx, _ := d.Footnote(in.Text)
			if d.Block(idx).Start < len(src) {
				continue
			}
			label := parser.NormalizeLabel(in.Text)
			n := strconv.Itoa(numbers[label])
			link := `<a href="#` + PreviewFootnoteAnchorPrefix + url.PathEscape(label) + `">&#91;` + n + "&#93;</a>"
			replacements = append(replacements, byteReplacement{start: in.Start, end: in.End, text: link})
		}
	}
	return applyReplacements(src, replacements)
}

package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestVirtualSelectAllMatchesMountedCopy(t *testing.T) {
	source := "# Copy fixture\n\n" +
		"Paragraph with **bold**, [a link](https://example.com), `code`, $x_i$, and a note[^1].\n\n" +
		"- alpha\n  - nested **beta**\n- [x] done\n\n" +
		"> [!NOTE]\n> alert body\n\n" +
		"| A | B |\n| - | - |\n| one | two |\n\n" +
		"<details><summary>More</summary>\n\nHidden **body**\n\n</details>\n\n" +
		"```go\nfmt.Println(\"copy\")\n```\n\n" +
		"---\n\n" +
		strings.Repeat("Long paragraph text stays copyable. ", 5000) + "\n\n" +
		"[^1]: footnote text\n"

	mounted := copyAllFormats(t, source, false)
	virtual := copyAllFormats(t, source, true)
	for _, format := range []transfer.Format{transfer.Text, transfer.HTML, transfer.Markdown} {
		if mounted[format] != virtual[format] {
			at := firstDifference(mounted[format], virtual[format])
			t.Fatalf("%s copy differs at byte %d\nmounted: %q\nvirtual: %q", format, at, excerpt(mounted[format], at), excerpt(virtual[format], at))
		}
	}
	if !strings.Contains(virtual[transfer.Markdown], "Long paragraph text stays copyable.") ||
		!strings.Contains(virtual[transfer.Markdown], "[^1]: footnote text") {
		t.Fatal("virtual Markdown copy omitted document content")
	}
}

func firstDifference(a, b string) int {
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func excerpt(s string, at int) string {
	from, to := max(0, at-40), min(len(s), at+80)
	return s[from:to]
}

func copyAllFormats(t *testing.T, source string, virtual bool) map[transfer.Format]string {
	t.Helper()
	var view *ViewElement
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(760)).Children(func() {
			threshold := 0
			if virtual {
				threshold = 1
			}
			view = View(source, &Options{
				Extensions:      parser.Default,
				VirtualizeAfter: threshold,
			})
			view.Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, 1160, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	heading, ok := tt.Find("Copy fixture")
	if !ok {
		t.Fatal("copy fixture heading is not visible")
	}
	tt.ClickAt(ui.Point{X: heading.X + 8, Y: heading.Y + heading.H/2})
	if !tt.Command("selectAll") || !tt.Command("copy") {
		t.Fatal("copy fixture did not take select all and copy")
	}

	data := tt.ClipboardData()
	out := make(map[transfer.Format]string)
	for _, format := range []transfer.Format{transfer.Text, transfer.HTML, transfer.Markdown} {
		raw, err := data.Read(format)
		if err != nil {
			t.Fatalf("read %s: %v", format, err)
		}
		out[format] = string(raw)
	}
	return out
}

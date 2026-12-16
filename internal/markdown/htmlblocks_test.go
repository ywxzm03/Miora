package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestNormalizePreviewMarkdownCommentsAndContainersPreserveLineCount(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Demo",
		"---",
		"",
		"<!-- block comment",
		"second line -->",
		"",
		"Hello <!-- hidden inline --> world `<!-- keep in code -->`.",
		"",
		"```html",
		"<!-- keep in fence -->",
		"```",
		"",
		"<details open>",
		"<summary>展开查看</summary>",
		"",
		"段落 **加粗**",
		"",
		"- 列表项",
		"",
		"</details>",
		"",
		"```go",
		"package main",
		"```",
	}, "\n")

	out := NormalizePreviewMarkdown(src)

	if strings.Count(out, "\n") != strings.Count(src, "\n") {
		t.Fatalf("line count changed: want %d, got %d", strings.Count(src, "\n"), strings.Count(out, "\n"))
	}
	if strings.Contains(out, "block comment") || strings.Contains(out, "hidden inline") {
		t.Fatalf("expected HTML comments outside code to be stripped, got:\n%s", out)
	}
	if !strings.Contains(out, "`<!-- keep in code -->`") {
		t.Fatalf("inline code comment must be preserved, got:\n%s", out)
	}
	if !strings.Contains(out, "<!-- keep in fence -->") {
		t.Fatalf("fenced code comment must be preserved, got:\n%s", out)
	}

	doc := parser.New(PreviewExtensions)
	doc.Set(out)
	var detailsFound bool
	for i := 1; i < doc.Len(); i++ {
		if doc.Block(i).Kind == parser.HTMLBlock {
			if det, ok := ParseDetailsBlock(doc.Lines(i)); ok {
				detailsFound = true
				if !det.Open || det.Summary != "展开查看" {
					t.Fatalf("unexpected details header: %+v", det)
				}
				if !strings.Contains(det.BodyMarkdown, "段落 **加粗**\n\n- 列表项") {
					t.Fatalf("expected restored blank line inside details body, got:\n%q", det.BodyMarkdown)
				}
			}
		}
	}
	if !detailsFound {
		t.Fatalf("expected multi-block <details> to parse as single HTMLBlock")
	}
}

func TestNormalizePreviewMarkdownPreservesLiteralHTML(t *testing.T) {
	for _, src := range []string{
		`A formula $\text{<!-- literal -->}$.`,
		`[link](https://example.com "<!-- literal -->")`,
		"    <details>\n\n    literal\n\n    </details>\n",
		"$$\n<details>\n\nx\n\n</details>\n$$\n",
		"<details>\nA formula $\\text{<!-- literal -->}$.\n</details>\n",
	} {
		if got := NormalizePreviewMarkdown(src); got != src {
			t.Errorf("literal HTML was changed:\nwant %q\ngot  %q", src, got)
		}
	}
}

func TestParseHTMLTableAndResolveGrid(t *testing.T) {
	raw := `<table>
  <thead>
    <tr>
      <th rowspan="2" align="center">项目</th>
      <th colspan="2" style="text-align: right">指标</th>
    </tr>
    <tr>
      <th>A</th>
      <th>B</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td><span style="color: #E11D48">延迟</span></td>
      <td>10ms</td>
      <td><a href="https://example.com">详情</a></td>
    </tr>
  </tbody>
</table>`

	tbl, ok := ParseHTMLTable(raw)
	if !ok {
		t.Fatalf("expected HTML table to parse")
	}
	cells, numRows, numCols := ResolveTableGrid(tbl)
	if numRows != 3 || numCols != 3 {
		t.Fatalf("expected 3x3 grid, got %dx%d", numRows, numCols)
	}
	if len(cells) != 7 {
		t.Fatalf("expected 7 cells, got %d", len(cells))
	}
	// Row 1 cells ("A", "B") must shift past the rowspan=2 cell at (0,0).
	if cells[2].Row != 1 || cells[2].Col != 1 || cells[2].Cell.Content != "A" {
		t.Fatalf("unexpected cell[2]: %+v", cells[2])
	}
	if cells[3].Row != 1 || cells[3].Col != 2 || cells[3].Cell.Content != "B" {
		t.Fatalf("unexpected cell[3]: %+v", cells[3])
	}
	if cells[0].Cell.Align != HTMLAlignCenter || cells[1].Cell.Align != HTMLAlignRight {
		t.Fatalf("unexpected header alignments: %+v %+v", cells[0].Cell.Align, cells[1].Cell.Align)
	}
}

func TestParseSpanAnchorAndCSSColors(t *testing.T) {
	sp, ok := ParseSpanOpenTag(`<span style="color: #ff4500; background-color: rgba(255, 200, 0, 0.25)">`)
	if !ok || !sp.HasColor || !sp.HasBg {
		t.Fatalf("expected color and background to parse, got %+v ok=%v", sp, ok)
	}
	if sp.Color != (RGBAColor{255, 69, 0, 255}) {
		t.Fatalf("unexpected span color: %+v", sp.Color)
	}
	if sp.Bg.R != 255 || sp.Bg.G != 200 || sp.Bg.B != 0 || sp.Bg.A < 60 || sp.Bg.A > 68 {
		t.Fatalf("unexpected span bg: %+v", sp.Bg)
	}

	if c, ok := ParseCSSColor("crimson"); !ok || c != (RGBAColor{0xDC, 0x14, 0x3C, 255}) {
		t.Fatalf("unexpected named color: %+v ok=%v", c, ok)
	}

	a, ok := ParseAnchorOpenTag(`<a href="https://go.dev" title="Go">`)
	if !ok || a.Href != "https://go.dev" || a.Title != "Go" {
		t.Fatalf("unexpected anchor: %+v ok=%v", a, ok)
	}
}

func TestOutlineIgnoresFrontmatterDelimiters(t *testing.T) {
	src := "---\ntitle: Hello\ntags: [a, b]\n---\n\n# 实际标题\n"
	idx := ParseOutline(src, 1)
	if len(idx.Items) != 1 || idx.Items[0].Text != "实际标题" || idx.Items[0].Level != 1 {
		t.Fatalf("frontmatter should not produce heading items, got %+v", idx.Items)
	}
}

func TestHTMLTableGridSpansDoNotOverlap(t *testing.T) {
	tbl, ok := ParseHTMLTable(`<table><tr><td>A</td><td rowspan="2">B</td></tr><tr><td colspan="2">C</td></tr></table>`)
	if !ok {
		t.Fatal("expected to parse table")
	}
	cells, _, cols := ResolveTableGrid(tbl)
	if cells[2].Col != 2 || cols != 4 {
		t.Fatalf("cell C spans an occupied column: %+v, column count %d", cells, cols)
	}
}

func TestHTMLTableLimitsExtremeColumnSpan(t *testing.T) {
	tbl, ok := ParseHTMLTable(`<table><tr><td colspan="1000000000">Extreme</td><td>Next</td></tr></table>`)
	if !ok || len(tbl.Rows) != 1 || len(tbl.Rows[0].Cells) != 2 || tbl.Rows[0].Cells[0].ColSpan > 1000 {
		t.Fatalf("expected the oversized column span to be limited: %+v", tbl)
	}
}

func TestExtractSanitizedSVGBlock(t *testing.T) {
	raw := `<svg width="220" height="50" onclick="alert(1)"><script>bad()</script><rect width="220" height="50" /><a href="javascript:evil()"><text>OK</text></a></svg>`
	got, ok := ExtractSanitizedSVGBlock(raw)
	if !ok {
		t.Fatal("expected valid svg block")
	}
	for _, forbidden := range []string{"<script", "bad()", "onclick", "javascript:"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("sanitized svg still contains %q: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "<rect") || !strings.Contains(got, "OK") {
		t.Fatalf("sanitized svg lost safe content: %s", got)
	}
}

package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestListHelpers(t *testing.T) {
	src := "- outer\n  - nested\n    - deep\n\n> - quoted item\n\n- item with code\n\n  ```go\n  x := 1\n  ```\n\n[ref]: https://example.com\n"
	d := parser.New(parser.GFM)
	d.Set(src)

	var listDepths []int
	var quoteListCount int
	var codeMD string
	var codeLine int

	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.List:
			listDepths = append(listDepths, ListDepth(d, i))
			if InsidePlainQuote(d, i) {
				quoteListCount++
			}
		case parser.CodeBlock:
			codeMD = ExtractChildBlockMarkdown(d, i)
			codeLine = SourceLineAt(d.Source(), b.Start)
		}
	}

	wantDepths := []int{0, 1, 2, 0, 0}
	if len(listDepths) != len(wantDepths) {
		t.Fatalf("listDepths = %v, want %v", listDepths, wantDepths)
	}
	for i := range wantDepths {
		if listDepths[i] != wantDepths[i] {
			t.Fatalf("listDepths = %v, want %v", listDepths, wantDepths)
		}
	}
	if quoteListCount != 1 {
		t.Fatalf("quoteListCount = %d, want 1", quoteListCount)
	}
	if codeLine != 9 {
		t.Fatalf("codeLine = %d, want 9", codeLine)
	}
	if !strings.HasPrefix(codeMD, "```go\n") || !strings.Contains(codeMD, "x := 1") {
		t.Fatalf("codeMD = %q", codeMD)
	}
	if got := ExtractLinkRefDefs(src); got != "[ref]: https://example.com" {
		t.Fatalf("ExtractLinkRefDefs = %q", got)
	}
}

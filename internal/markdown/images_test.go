package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func firstTopBlock(src string) (*parser.Document, int) {
	d := parser.New(parser.GFM)
	d.Set(src)
	return d, 1
}

func TestExtractImageBlockMarkdownAndLinked(t *testing.T) {
	d, i := firstTopBlock("![diagram](assets/fig.png \"Figure 1\")\n")
	blk, ok := ExtractImageBlock(d, i)
	if !ok || len(blk.Items) != 1 {
		t.Fatalf("standalone image: ok=%v items=%+v", ok, blk.Items)
	}
	if blk.Items[0].Src != "assets/fig.png" || blk.Items[0].Alt != "diagram" || blk.Items[0].Title != "Figure 1" {
		t.Fatalf("unexpected item: %+v", blk.Items[0])
	}
	if got := d.Source()[blk.Items[0].Start:blk.Items[0].End]; got != `![diagram](assets/fig.png "Figure 1")` {
		t.Fatalf("markdown image source range = %q", got)
	}

	// Badge row of linked images stays inline.
	d, i = firstTopBlock("[![Go](https://img.shields.io/a)](https://go.dev) [![MIT](https://img.shields.io/b)](https://mit.example)\n")
	blk, ok = ExtractImageBlock(d, i)
	if !ok || len(blk.Items) != 2 || !blk.Inline {
		t.Fatalf("linked badges: ok=%v inline=%v items=%+v", ok, blk.Inline, blk.Items)
	}
	if blk.Items[0].Link != "https://go.dev" || blk.Items[1].Alt != "MIT" {
		t.Fatalf("unexpected badge items: %+v", blk.Items)
	}

	// Paragraph with surrounding text must NOT be claimed as an image-only block.
	d, i = firstTopBlock("Before ![icon](icon.png) after.\n")
	if _, ok := ExtractImageBlock(d, i); ok {
		t.Fatalf("mixed text+image paragraph should not match ExtractImageBlock")
	}
}

func TestExtractLeadingImageBlock(t *testing.T) {
	d, i := firstTopBlock("![a](a.png)\ntext\n")
	blk, end, ok := ExtractLeadingImageBlock(d, i)
	if !ok || len(blk.Items) != 1 || end != len("![a](a.png)") {
		t.Fatalf("leading image: ok=%v end=%d items=%+v", ok, end, blk.Items)
	}

	d, i = firstTopBlock("![a](a.png)\n![b](b.png)\ntext\n")
	blk, _, ok = ExtractLeadingImageBlock(d, i)
	if !ok || len(blk.Items) != 2 || blk.Inline {
		t.Fatalf("images on separate lines: ok=%v inline=%v items=%+v", ok, blk.Inline, blk.Items)
	}

	d, i = firstTopBlock("![a](a.png) ![b](b.png)\ntext\n")
	blk, _, ok = ExtractLeadingImageBlock(d, i)
	if !ok || len(blk.Items) != 2 || !blk.Inline {
		t.Fatalf("images on one line: ok=%v inline=%v items=%+v", ok, blk.Inline, blk.Items)
	}

	d, i = firstTopBlock("Before ![a](a.png)\ntext\n")
	if _, _, ok := ExtractLeadingImageBlock(d, i); ok {
		t.Fatal("text before image should not match ExtractLeadingImageBlock")
	}
	d, i = firstTopBlock("![a](a.png) same line\n")
	if _, _, ok := ExtractLeadingImageBlock(d, i); ok {
		t.Fatal("text on the image line should not match ExtractLeadingImageBlock")
	}
}

func TestExtractImageBlockHTMLVariants(t *testing.T) {
	// Typora zoom syntax.
	d, i := firstTopBlock(`<img src="shot.png" alt="Demo" style="zoom:50%;" />` + "\n")
	blk, ok := ExtractImageBlock(d, i)
	if !ok || len(blk.Items) != 1 {
		t.Fatalf("typora img: ok=%v items=%+v", ok, blk.Items)
	}
	if blk.Items[0].Src != "shot.png" || blk.Items[0].Alt != "Demo" || blk.Items[0].Zoom != 0.5 {
		t.Fatalf("unexpected typora item: %+v", blk.Items[0])
	}
	if got := d.Source()[blk.Items[0].Start:blk.Items[0].End]; got != `<img src="shot.png" alt="Demo" style="zoom:50%;" />` {
		t.Fatalf("typora image source range = %q", got)
	}

	// Centered GitHub README wrapper with linked image and percentage width.
	d, i = firstTopBlock(`<p align="center"><a href="https://example.com"><img src="https://example.com/logo.png" width="60%" alt="Logo" /></a></p>` + "\n")
	blk, ok = ExtractImageBlock(d, i)
	if !ok || len(blk.Items) != 1 || blk.Align != ImageAlignCenter {
		t.Fatalf("centered html img: ok=%v align=%v items=%+v", ok, blk.Align, blk.Items)
	}
	if blk.Items[0].Link != "https://example.com" || blk.Items[0].WidthPct != 60 {
		t.Fatalf("unexpected centered item: %+v", blk.Items[0])
	}
	if got := d.Source()[blk.Items[0].Start:blk.Items[0].End]; got != `<img src="https://example.com/logo.png" width="60%" alt="Logo" />` {
		t.Fatalf("html image source range = %q", got)
	}

	// HTML block with visible text or non-image tag must NOT be claimed.
	d, i = firstTopBlock("<p>Hello <img src=\"a.png\" /></p>\n")
	if _, ok := ExtractImageBlock(d, i); ok {
		t.Fatalf("html block with text should not match ExtractImageBlock")
	}
	d, i = firstTopBlock("<div><span>plain text</span></div>\n")
	if _, ok := ExtractImageBlock(d, i); ok {
		t.Fatalf("non-image html block should not match ExtractImageBlock")
	}
}

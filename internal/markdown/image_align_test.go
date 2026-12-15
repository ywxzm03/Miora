package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

func applyImageEditsForTest(src string, edits []ImageEdit) (string, bool) {
	for index := len(edits) - 1; index >= 0; index-- {
		edit := edits[index]
		if edit.Start < 0 || edit.End < edit.Start || edit.End > len(src) {
			return "", false
		}
		src = src[:edit.Start] + edit.Text + src[edit.End:]
	}
	return src, true
}

func TestRewriteImageAlignMarkdown(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		align           ImageAlign
		leading         bool
	}{
		{
			name:  "add center",
			src:   "![图](a.png)",
			align: ImageAlignCenter,
			want:  "![图](a.png){align=center}",
		},
		{
			name:  "replace center with right",
			src:   "![图](a.png) {align=center}",
			align: ImageAlignEnd,
			want:  "![图](a.png) {align=right}",
		},
		{
			name:  "remove center for left",
			src:   "![图](a.png) {align=center}",
			align: ImageAlignStart,
			want:  "![图](a.png)",
		},
		{
			name:  "linked image",
			src:   "[![图](a.png)](https://example.org)",
			align: ImageAlignCenter,
			want:  "[![图](a.png)](https://example.org){align=center}",
		},
		{
			name:  "badge row",
			src:   "[![A](a.png)](https://a) [![B](b.png)](https://b)",
			align: ImageAlignEnd,
			want:  "[![A](a.png)](https://a) [![B](b.png)](https://b){align=right}",
		},
		{
			name:    "leading image keeps following text",
			src:     "![图](a.png){align=center}\ntext",
			align:   ImageAlignEnd,
			want:    "![图](a.png){align=right}\ntext",
			leading: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parser.New(parser.GFM)
			d.Set(tc.src)
			var (
				blk ImageBlock
				ok  bool
			)
			if tc.leading {
				blk, _, ok = ExtractLeadingImageBlock(d, 1)
			} else {
				blk, ok = ExtractImageBlock(d, 1)
			}
			if !ok {
				t.Fatalf("image block not extracted from %q", tc.src)
			}
			edits, ok := RewriteImageAlign(d.Source(), blk, tc.align)
			if !ok || len(edits) != 1 {
				t.Fatalf("rewrite (%q, %v) = %+v, %v", tc.src, tc.align, edits, ok)
			}
			got, applied := applyImageEditsForTest(d.Source(), edits)
			if !applied || got != tc.want {
				t.Fatalf("rewritten source = %q, want %q (edits %+v)", got, tc.want, edits)
			}
		})
	}
}

func TestRewriteImageAlignMarkdownNoOp(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		align     ImageAlign
	}{
		{"already centered", "![图](a.png){align=center}", ImageAlignCenter},
		{"already left", "![图](a.png)", ImageAlignStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parser.New(parser.GFM)
			d.Set(tc.src)
			blk, ok := ExtractImageBlock(d, 1)
			if !ok {
				t.Fatalf("image block not extracted from %q", tc.src)
			}
			if edits, ok := RewriteImageAlign(d.Source(), blk, tc.align); ok || len(edits) != 0 {
				t.Fatalf("unexpected rewrite: %+v, %v", edits, ok)
			}
		})
	}
}

func TestExtractImageBlockRejectsInvalidAlignAttribute(t *testing.T) {
	d := parser.New(parser.GFM)
	d.Set("![图](a.png){align=foo}")
	if _, ok := ExtractImageBlock(d, 1); ok {
		t.Fatal("invalid align attribute should not be treated as an image block")
	}
}

func TestRewriteImageAlignHTML(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		align           ImageAlign
	}{
		{
			name:  "wrapper align left",
			src:   `<p align="center"><img src="a.png" alt="图"></p>` + "\n",
			align: ImageAlignStart,
			want:  `<p align="left"><img src="a.png" alt="图"></p>` + "\n",
		},
		{
			name:  "wrapper text-align right",
			src:   `<p style="margin: 0; text-align: center"><img src="a.png" alt="图"></p>` + "\n",
			align: ImageAlignEnd,
			want:  `<p style="margin: 0; text-align: right"><img src="a.png" alt="图"></p>` + "\n",
		},
		{
			name:  "wrapper align and style",
			src:   `<p align="center" style="text-align: center"><img src="a.png" alt="图"></p>` + "\n",
			align: ImageAlignEnd,
			want:  `<p align="right" style="text-align: right"><img src="a.png" alt="图"></p>` + "\n",
		},
		{
			name:  "bare img wraps right",
			src:   `<img src="a.png" alt="图">` + "\n",
			align: ImageAlignEnd,
			want:  `<p align="right"><img src="a.png" alt="图"></p>` + "\n",
		},
		{
			name:  "center tag becomes div",
			src:   `<center><img src="a.png" alt="图"></center>` + "\n",
			align: ImageAlignEnd,
			want:  `<div align="right"><img src="a.png" alt="图"></div>` + "\n",
		},
		{
			name:  "multiline wrapper",
			src:   "<p align=\"center\">\n  <img src=\"a.png\" alt=\"图\">\n</p>\n",
			align: ImageAlignEnd,
			want:  "<p align=\"right\">\n  <img src=\"a.png\" alt=\"图\">\n</p>\n",
		},
		{
			name:  "multiline center tag",
			src:   "<center>\n  <img src=\"a.png\" alt=\"图\">\n</center>\n",
			align: ImageAlignStart,
			want:  "<div align=\"left\">\n  <img src=\"a.png\" alt=\"图\">\n</div>\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parser.New(parser.GFM)
			d.Set(tc.src)
			blk, ok := ExtractImageBlock(d, 1)
			if !ok {
				t.Fatalf("image block not extracted from %q", tc.src)
			}
			edits, ok := RewriteImageAlign(d.Source(), blk, tc.align)
			if !ok || len(edits) != 1 {
				t.Fatalf("rewrite (%q, %v) = %+v, %v", tc.src, tc.align, edits, ok)
			}
			got, applied := applyImageEditsForTest(d.Source(), edits)
			if !applied || got != tc.want {
				t.Fatalf("rewritten source = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRewriteImageAlignHTMLNoOp(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		align     ImageAlign
	}{
		{"already centered", `<p align="center"><img src="a.png"></p>` + "\n", ImageAlignCenter},
		{"bare image already left", `<img src="a.png">` + "\n", ImageAlignStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parser.New(parser.GFM)
			d.Set(tc.src)
			blk, ok := ExtractImageBlock(d, 1)
			if !ok {
				t.Fatalf("image block not extracted from %q", tc.src)
			}
			if edits, ok := RewriteImageAlign(d.Source(), blk, tc.align); ok || len(edits) != 0 {
				t.Fatalf("unexpected rewrite: %+v, %v", edits, ok)
			}
		})
	}
}

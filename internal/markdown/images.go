package markdown

import (
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// ImageAlign specifies horizontal alignment for an image block.
type ImageAlign uint8

const (
	ImageAlignStart ImageAlign = iota
	ImageAlignCenter
	ImageAlignEnd
)

// ImageItem describes a single image extracted from Markdown or HTML block syntax.
type ImageItem struct {
	Src       string
	Alt       string
	Title     string
	Link      string
	LinkTitle string
	LinkStart int // Markdown link wrapper source range, zero when not wrapped
	LinkEnd   int
	Width     float32 // explicit DIP width (> 0 when set)
	Height    float32 // explicit DIP height (> 0 when set)
	WidthPct  float32 // percentage width in (0, 100] when set
	Zoom      float32 // CSS zoom multiplier (e.g. 0.5 for 50%) when set
	Start     int     // source byte range, including the image syntax
	End       int
}

// ImageBlock is a standalone Markdown or HTML block composed solely of images (optionally wrapped in links).
type ImageBlock struct {
	Items  []ImageItem
	Align  ImageAlign
	Inline bool // true when multiple images appear on the same line (e.g. badge rows)
}

// ExtractImageBlock 提取仅由图片组成的段落或 HTML 块。
func ExtractImageBlock(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	b := d.Block(blockIdx)
	switch b.Kind {
	case parser.HTMLBlock:
		return extractHTMLImages(d, blockIdx)
	case parser.Paragraph:
		return extractParagraphImages(d, blockIdx)
	default:
		return ImageBlock{}, false
	}
}

func extractParagraphImages(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	in := d.Inlines(blockIdx)
	if len(in) == 0 {
		return ImageBlock{}, false
	}

	// 快速判断段落是否只含内联 HTML 与空白
	hasHTML := false
	onlyHTML := true
	for k := 0; k < len(in); k = in[k].Next {
		switch in[k].Kind {
		case parser.HTML:
			hasHTML = true
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(in[k].Text) != "" {
				onlyHTML = false
			}
		default:
			onlyHTML = false
		}
		if !onlyHTML {
			break
		}
	}
	if hasHTML && onlyHTML {
		return extractHTMLImages(d, blockIdx)
	}

	var items []ImageItem
	sawBreak := false
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending {
				return ImageBlock{}, false
			}
			items = append(items, ImageItem{
				Src:   n.Dest,
				Alt:   parser.PlainText(in[k+1 : n.Next]),
				Title: n.Title,
				Start: n.Start,
				End:   n.End,
			})
		case parser.Link:
			if n.Pending {
				return ImageBlock{}, false
			}
			linkImgs, ok := extractLinkImages(in, k+1, n.Next, n.Dest, n.Title, n.Start, n.End)
			if !ok {
				return ImageBlock{}, false
			}
			items = append(items, linkImgs...)
		case parser.SoftBreak, parser.LineBreak:
			if len(items) > 0 {
				sawBreak = true
			}
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return ImageBlock{}, false
			}
		default:
			return ImageBlock{}, false
		}
	}
	if len(items) == 0 {
		return ImageBlock{}, false
	}
	return ImageBlock{
		Items:  items,
		Align:  ImageAlignStart,
		Inline: len(items) > 1 && !sawBreak,
	}, true
}

// ExtractLeadingImageBlock 提取段落开头独占若干行的图片，返回最后一张图片源码的结束位置
func ExtractLeadingImageBlock(d *parser.Document, blockIdx int) (ImageBlock, int, bool) {
	b := d.Block(blockIdx)
	if b.Kind != parser.Paragraph {
		return ImageBlock{}, 0, false
	}
	in := d.Inlines(blockIdx)
	if len(in) == 0 {
		return ImageBlock{}, 0, false
	}
	var items []ImageItem
	lineBreak, sawBreak := false, false
	end := 0
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending {
				return ImageBlock{}, 0, false
			}
			if lineBreak {
				sawBreak = true
			}
			items = append(items, ImageItem{
				Src:   n.Dest,
				Alt:   parser.PlainText(in[k+1 : n.Next]),
				Title: n.Title,
				Start: n.Start,
				End:   n.End,
			})
			lineBreak = false
			end = n.End
		case parser.Link:
			if n.Pending {
				return ImageBlock{}, 0, false
			}
			linkImgs, ok := extractLinkImages(in, k+1, n.Next, n.Dest, n.Title, n.Start, n.End)
			if !ok {
				return ImageBlock{}, 0, false
			}
			if lineBreak {
				sawBreak = true
			}
			items = append(items, linkImgs...)
			lineBreak = false
			end = n.End
		case parser.SoftBreak, parser.LineBreak:
			if len(items) == 0 {
				return ImageBlock{}, 0, false
			}
			lineBreak = true
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				if lineBreak && len(items) > 0 {
					return ImageBlock{Items: items, Align: ImageAlignStart, Inline: len(items) > 1 && !sawBreak}, end, true
				}
				return ImageBlock{}, 0, false
			}
		default:
			if lineBreak && len(items) > 0 {
				return ImageBlock{Items: items, Align: ImageAlignStart, Inline: len(items) > 1 && !sawBreak}, end, true
			}
			return ImageBlock{}, 0, false
		}
	}
	return ImageBlock{}, 0, false
}

func extractLinkImages(in []parser.Inline, from, to int, href, linkTitle string, linkStart, linkEnd int) ([]ImageItem, bool) {
	var items []ImageItem
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending {
				return nil, false
			}
			title := n.Title
			if title == "" {
				title = linkTitle
			}
			items = append(items, ImageItem{
				Src:       n.Dest,
				Alt:       parser.PlainText(in[k+1 : n.Next]),
				Title:     title,
				Link:      href,
				LinkTitle: linkTitle,
				LinkStart: linkStart,
				LinkEnd:   linkEnd,
				Start:     n.Start,
				End:       n.End,
			})
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return items, len(items) > 0
}

func extractHTMLImages(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	raw := d.Lines(blockIdx)
	block, ok := parseHTMLImageBlock(raw)
	if !ok {
		return block, false
	}
	b := d.Block(blockIdx)
	remaining := d.Source()[b.Start:b.End]
	offset := b.Start
	for i := range block.Items {
		item := &block.Items[i]
		tag := raw[item.Start:item.End]
		at := strings.Index(remaining, tag)
		item.Start, item.End = 0, 0
		if at >= 0 {
			item.Start, item.End = offset+at, offset+at+len(tag)
			offset = item.End
			remaining = remaining[at+len(tag):]
		}
	}
	return block, true
}

func parseHTMLImageBlock(raw string) (ImageBlock, bool) {
	z := html.NewTokenizer(strings.NewReader(raw))
	var (
		block     ImageBlock
		alignSet  bool
		linkStack []string
		sawBreak  bool
		offset    int
	)

	for {
		tt := z.Next()
		start := offset
		offset += len(z.Raw())
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF && len(block.Items) > 0 {
				block.Inline = len(block.Items) > 1 && !sawBreak
				return block, true
			}
			return ImageBlock{}, false
		case html.CommentToken:
			continue
		case html.TextToken:
			if strings.TrimSpace(string(z.Text())) != "" {
				return ImageBlock{}, false
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if !isAllowedImageWrapperTag(tag) {
				return ImageBlock{}, false
			}
			if tag == "a" && len(linkStack) > 0 {
				linkStack = linkStack[:len(linkStack)-1]
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if !isAllowedImageWrapperTag(tag) {
				return ImageBlock{}, false
			}
			attrs := readHTMLAttrs(z, hasAttr)
			switch tag {
			case "center":
				if !alignSet {
					block.Align = ImageAlignCenter
					alignSet = true
				}
			case "p", "div", "figure":
				if !alignSet {
					if a, ok := parseHTMLAlign(attrs["align"], attrs["style"]); ok {
						block.Align = a
						alignSet = true
					}
				}
			case "br":
				if len(block.Items) > 0 {
					sawBreak = true
				}
			case "a":
				if tt == html.StartTagToken {
					linkStack = append(linkStack, strings.TrimSpace(attrs["href"]))
				}
			case "img":
				src := strings.TrimSpace(attrs["src"])
				if src == "" {
					return ImageBlock{}, false
				}
				item := ImageItem{
					Src:   src,
					Alt:   attrs["alt"],
					Title: attrs["title"],
					Start: start,
					End:   offset,
				}
				if len(linkStack) > 0 {
					item.Link = linkStack[len(linkStack)-1]
				}
				applyImageSizing(&item, attrs["width"], attrs["height"], attrs["style"])
				block.Items = append(block.Items, item)
			}
		}
	}
}

func isAllowedImageWrapperTag(tag string) bool {
	switch tag {
	case "img", "a", "p", "div", "center", "figure", "picture", "source", "span", "br":
		return true
	default:
		return false
	}
}

func readHTMLAttrs(z *html.Tokenizer, hasAttr bool) map[string]string {
	if !hasAttr {
		return nil
	}
	attrs := make(map[string]string, 4)
	for hasAttr {
		var k, v []byte
		k, v, hasAttr = z.TagAttr()
		attrs[strings.ToLower(string(k))] = string(v)
	}
	return attrs
}

func parseHTMLAlign(alignAttr, styleAttr string) (ImageAlign, bool) {
	if a, ok := matchAlignValue(alignAttr); ok {
		return a, true
	}
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "text-align") {
			if a, ok := matchAlignValue(v); ok {
				return a, true
			}
		}
	}
	return ImageAlignStart, false
}

func matchAlignValue(v string) (ImageAlign, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "center":
		return ImageAlignCenter, true
	case "right", "end":
		return ImageAlignEnd, true
	case "left", "start":
		return ImageAlignStart, true
	default:
		return ImageAlignStart, false
	}
}

func applyImageSizing(item *ImageItem, widthAttr, heightAttr, styleAttr string) {
	if px, pct := parseDimension(widthAttr); px > 0 {
		item.Width = px
	} else if pct > 0 {
		item.WidthPct = pct
	}
	if px, _ := parseDimension(heightAttr); px > 0 {
		item.Height = px
	}
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		val := strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "width":
			if px, pct := parseDimension(val); px > 0 || pct > 0 || strings.EqualFold(val, "auto") {
				item.Width, item.WidthPct = px, pct
			}
		case "height":
			if px, _ := parseDimension(val); px > 0 || strings.EqualFold(val, "auto") {
				item.Height = px
			}
		case "zoom":
			if z := parseZoom(val); z > 0 {
				item.Zoom = z
			}
		}
	}
}

func parseDimension(raw string) (px float32, pct float32) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, 0
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 32)
		if err == nil && v > 0 && v <= 100 {
			return 0, float32(v)
		}
		return 0, 0
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, "px"))
	v, err := strconv.ParseFloat(s, 32)
	if err == nil && v > 0 {
		return float32(v), 0
	}
	return 0, 0
}

func parseZoom(raw string) float32 {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 32)
		if err == nil && v > 0 {
			return float32(v / 100.0)
		}
		return 0
	}
	v, err := strconv.ParseFloat(s, 32)
	if err == nil && v > 0 {
		return float32(v)
	}
	return 0
}

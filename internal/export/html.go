package export

import (
	"bytes"
	"encoding/base64"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui/markdown/parser"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/media"
)

type tocEntry struct {
	level int
	id    string
	text  string
}

type htmlRenderer struct {
	math    *media.MathRenderer
	mermaid *media.MermaidRenderer
}

// RenderHTML converts Markdown into a standalone HTML5 document using MyGo's
// native Markdown parser, pre-rendered TeX/Mermaid SVGs, and embedded local images.
func (r *htmlRenderer) RenderHTML(req Request) (string, error) {
	src := mdxmd.NormalizePreviewMarkdown(req.Markdown)
	doc := parser.New(mdxmd.PreviewExtensions)
	doc.Set(src)
	bodyHTML := doc.HTML()

	bodyNode := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(bodyHTML), bodyNode)
	if err != nil {
		return "", err
	}
	for _, n := range nodes {
		bodyNode.AppendChild(n)
	}

	var toc []tocEntry
	var counters [6]int
	headingSeq := 0
	r.transformNode(bodyNode, req, &toc, &counters, &headingSeq, false)

	var bodyBuf bytes.Buffer
	if req.IncludeTOC && len(toc) > 0 {
		writeTOC(&bodyBuf, toc)
	}
	for child := bodyNode.FirstChild; child != nil; child = child.NextSibling {
		if err := xhtml.Render(&bodyBuf, child); err != nil {
			return "", err
		}
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Miora Document"
	}

	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\">\n<head>\n")
	out.WriteString("<meta charset=\"utf-8\" />\n")
	out.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />\n")
	out.WriteString("<title>")
	out.WriteString(stdhtml.EscapeString(title))
	out.WriteString("</title>\n<style>")
	out.WriteString(exportHTMLCSS)
	out.WriteString("</style>\n</head>\n<body>\n")
	out.WriteString(bodyBuf.String())
	out.WriteString("\n</body>\n</html>\n")
	return out.String(), nil
}

func (r *htmlRenderer) transformNode(
	n *xhtml.Node,
	req Request,
	toc *[]tocEntry,
	counters *[6]int,
	headingSeq *int,
	inContainer bool,
) {
	for child := n.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type != xhtml.ElementNode {
			child = next
			continue
		}

		// Mermaid 代码块预渲染为内嵌 SVG
		if child.DataAtom == atom.Pre && r.replaceMermaidBlock(n, child) {
			child = next
			continue
		}

		// TeX 行内/块级公式预渲染为内嵌 SVG
		if (child.DataAtom == atom.Div || child.DataAtom == atom.Span) && hasClass(child, "math") {
			r.replaceMathNode(child)
			child = next
			continue
		}

		// 标题编号与目录采集
		if lvl := headingLevel(child.DataAtom); lvl > 0 && !inContainer {
			*headingSeq++
			id := fmt.Sprintf("mdx-h-%d", *headingSeq)
			setAttr(child, "id", id)
			if req.NumberSections {
				prefix := nextHeadingNumber(counters, lvl) + " "
				child.InsertBefore(&xhtml.Node{Type: xhtml.TextNode, Data: prefix}, child.FirstChild)
			}
			if req.IncludeTOC {
				*toc = append(*toc, tocEntry{level: lvl, id: id, text: strings.TrimSpace(plainNodeText(child))})
			}
		}

		// 本地相对图片转为 data URI，确保离线 HTML 与 WebView PDF 均可正常显示
		if child.DataAtom == atom.Img && req.SourceDir != "" {
			embedLocalImage(child, req.SourceDir)
		}

		nested := inContainer || child.DataAtom == atom.Blockquote || child.DataAtom == atom.Details
		r.transformNode(child, req, toc, counters, headingSeq, nested)
		child = next
	}
}

func (r *htmlRenderer) replaceMermaidBlock(parent, pre *xhtml.Node) bool {
	if r.mermaid == nil {
		return false
	}
	code := firstElementChild(pre)
	if code == nil || code.DataAtom != atom.Code {
		return false
	}
	lang := codeLanguage(code)
	if _, syn := mdxmd.NormalizeCodeLanguage(lang); syn != "mermaid" {
		return false
	}
	raw, err := r.mermaid.RenderRawSVG(plainNodeText(code))
	if err != nil {
		return false
	}
	wrapper := &xhtml.Node{
		Type:     xhtml.ElementNode,
		DataAtom: atom.Div,
		Data:     "div",
		Attr:     []xhtml.Attribute{{Key: "class", Val: "mermaid-diagram"}},
	}
	if !appendSVGFragment(wrapper, raw) {
		return false
	}
	parent.InsertBefore(wrapper, pre)
	parent.RemoveChild(pre)
	return true
}

func (r *htmlRenderer) replaceMathNode(node *xhtml.Node) {
	if r.math == nil {
		return
	}
	tex := strings.TrimSpace(plainNodeText(node))
	if tex == "" {
		return
	}
	displayMode := hasClass(node, "display")
	fontSize := float32(15.5)
	if displayMode {
		fontSize = 18
	}
	svgStr, descent, err := r.math.RenderSVG(tex, displayMode, fontSize)
	if err != nil {
		return
	}
	tmp := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	if !appendSVGFragment(tmp, []byte(svgStr)) {
		return
	}
	for node.FirstChild != nil {
		node.RemoveChild(node.FirstChild)
	}
	for c := tmp.FirstChild; c != nil; {
		next := c.NextSibling
		tmp.RemoveChild(c)
		node.AppendChild(c)
		c = next
	}
	if !displayMode && descent > 0 {
		setAttr(node, "style", fmt.Sprintf("vertical-align: -%.2fpx;", descent))
	}
}

func appendSVGFragment(parent *xhtml.Node, raw []byte) bool {
	nodes, err := xhtml.ParseFragment(bytes.NewReader(raw), parent)
	if err != nil || len(nodes) == 0 {
		return false
	}
	for _, n := range nodes {
		parent.AppendChild(n)
	}
	return true
}

func embedLocalImage(img *xhtml.Node, sourceDir string) {
	src := getAttr(img, "src")
	if src == "" {
		return
	}
	lower := strings.ToLower(src)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
		return
	}
	rawPath := src
	if strings.HasPrefix(lower, "file://") {
		if u, err := url.Parse(src); err == nil && u.Path != "" {
			rawPath = u.Path
		}
	} else if decoded, err := url.PathUnescape(src); err == nil {
		rawPath = decoded
	}
	fullPath := rawPath
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(sourceDir, fullPath)
	}
	data, err := os.ReadFile(fullPath)
	if err != nil || len(data) == 0 {
		return
	}
	mime := detectImageMIME(fullPath, data)
	setAttr(img, "src", "data:"+mime+";base64,"+base64.StdEncoding.EncodeToString(data))
}

func detectImageMIME(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	}
	return http.DetectContentType(data)
}

func writeTOC(buf *bytes.Buffer, entries []tocEntry) {
	minLevel := 6
	for _, e := range entries {
		if e.level < minLevel {
			minLevel = e.level
		}
	}
	buf.WriteString("<nav id=\"TOC\">\n<div class=\"toc-title\">" + stdhtml.EscapeString(l10n.T("目录")) + "</div>\n<ul>\n")
	for _, e := range entries {
		indent := (e.level - minLevel) * 16
		fmt.Fprintf(buf, "<li style=\"padding-left: %dpx\"><a href=\"#%s\">%s</a></li>\n",
			indent, stdhtml.EscapeString(e.id), stdhtml.EscapeString(e.text))
	}
	buf.WriteString("</ul>\n</nav>\n")
}

func nextHeadingNumber(counters *[6]int, level int) string {
	idx := level - 1
	counters[idx]++
	for i := idx + 1; i < len(counters); i++ {
		counters[i] = 0
	}
	parts := make([]string, 0, level)
	for i := 0; i <= idx; i++ {
		parts = append(parts, strconv.Itoa(counters[i]))
	}
	return strings.Join(parts, ".")
}

func headingLevel(a atom.Atom) int {
	switch a {
	case atom.H1:
		return 1
	case atom.H2:
		return 2
	case atom.H3:
		return 3
	case atom.H4:
		return 4
	case atom.H5:
		return 5
	case atom.H6:
		return 6
	default:
		return 0
	}
}

func firstElementChild(n *xhtml.Node) *xhtml.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			return c
		}
	}
	return nil
}

func codeLanguage(code *xhtml.Node) string {
	for _, cls := range strings.Fields(getAttr(code, "class")) {
		if lang, ok := strings.CutPrefix(cls, "language-"); ok {
			return lang
		}
	}
	return ""
}

func hasClass(n *xhtml.Node, target string) bool {
	for _, cls := range strings.Fields(getAttr(n, "class")) {
		if cls == target {
			return true
		}
	}
	return false
}

func getAttr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *xhtml.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, xhtml.Attribute{Key: key, Val: val})
}

func plainNodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(cur *xhtml.Node) {
		if cur.Type == xhtml.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

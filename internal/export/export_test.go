package export

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type stubPDFPrinter struct {
	htmlDoc string
	baseURL string
	opts    PDFOptions
	result  []byte
}

func (s *stubPDFPrinter) PrintHTMLToPDF(_ context.Context, htmlDoc, baseURL string, opts PDFOptions) ([]byte, error) {
	s.htmlDoc = htmlDoc
	s.baseURL = baseURL
	s.opts = opts
	return s.result, nil
}

func TestExporterHTMLRendersMarkdownMathMermaidAndLocalImage(t *testing.T) {
	dir := t.TempDir()
	// 1x1 透明 PNG
	pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")
	if err := os.WriteFile(filepath.Join(dir, "dot.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	md := `# 第一章

## 子节

行内公式 $E = mc^2$ 与 **加粗**。

$$
\frac{a}{b}
$$

![示例](dot.png)

` + "```mermaid\ngraph TD\n  A --> B\n```" + `
`

	exp := New(nil)
	htmlOut := filepath.Join(dir, "doc.html")
	err := exp.Export(context.Background(), Request{
		Title:          "测试文档",
		Markdown:       md,
		SourceDir:      dir,
		OutputPath:     htmlOut,
		Format:         FormatHTML,
		IncludeTOC:     true,
		NumberSections: true,
	})
	if err != nil {
		t.Fatalf("HTML export failed: %v", err)
	}

	data, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{
		"<title>测试文档</title>",
		`id="TOC"`,
		`>1 第一章</h1>`,
		`>1.1 子节</h2>`,
		`<strong>加粗</strong>`,
		`data:image/png;base64,`,
		`<div class="mermaid-diagram"><svg`,
		`<svg`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("exported HTML missing %q", want)
		}
	}
}

func TestExporterPDFDelegatesToWebViewPrinter(t *testing.T) {
	dir := t.TempDir()
	printer := &stubPDFPrinter{result: []byte("%PDF-1.7\n")}
	exp := New(printer)

	pdfOut := filepath.Join(dir, "out.pdf")
	err := exp.Export(context.Background(), Request{
		Title:      "PDF测试",
		Markdown:   "# Hello\n\nWorld\n",
		SourceDir:  dir,
		OutputPath: pdfOut,
		Format:     FormatPDF,
		PageSize:   "Letter",
		Landscape:  true,
	})
	if err != nil {
		t.Fatalf("PDF export failed: %v", err)
	}
	if !strings.Contains(printer.htmlDoc, `<h1 id="mdx-h-1">Hello</h1>`) {
		t.Fatalf("printer did not receive rendered HTML: %q", printer.htmlDoc)
	}
	if printer.opts.PageSize != "Letter" || !printer.opts.Landscape {
		t.Fatalf("unexpected PDF options: %+v", printer.opts)
	}
	got, err := os.ReadFile(pdfOut)
	if err != nil || string(got) != "%PDF-1.7\n" {
		t.Fatalf("PDF file content = %q (err=%v)", string(got), err)
	}
}

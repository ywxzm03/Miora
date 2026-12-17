package export

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/media"
)

// Format identifies one of the supported export targets.
type Format string

const (
	FormatPDF  Format = "pdf"
	FormatHTML Format = "html"
)

// Extension returns the file extension without leading dot.
func (f Format) Extension() string {
	switch f {
	case FormatPDF:
		return "pdf"
	case FormatHTML:
		return "html"
	default:
		return ""
	}
}

// Label returns a display name for the format.
func (f Format) Label() string {
	switch f {
	case FormatPDF:
		return "PDF"
	case FormatHTML:
		return "HTML"
	default:
		return string(f)
	}
}

// PDFOptions configures WebView PDF printing.
type PDFOptions struct {
	PageSize  string
	Landscape bool
}

// PDFPrinter renders a standalone HTML document to PDF bytes via an offscreen WebView.
type PDFPrinter interface {
	PrintHTMLToPDF(ctx context.Context, htmlDoc, baseURL string, opts PDFOptions) ([]byte, error)
}

// Request describes a single Markdown export job.
type Request struct {
	Title          string
	Markdown       string
	SourceDir      string
	OutputPath     string
	Format         Format
	PageSize       string
	Landscape      bool
	IncludeTOC     bool
	NumberSections bool
}

// Service abstracts document export for the application controller.
type Service interface {
	Export(ctx context.Context, req Request) error
}

// Exporter converts Markdown to HTML using MyGo's native parser and prints PDF
// through an injected WebView PDFPrinter.
type Exporter struct {
	html       *htmlRenderer
	pdfPrinter PDFPrinter
}

// New constructs an Exporter with shared math/mermaid renderers and a PDF printer.
func New(pdfPrinter PDFPrinter) *Exporter {
	return &Exporter{
		html: &htmlRenderer{
			math:    media.NewMathRenderer(),
			mermaid: media.NewMermaidRenderer(),
		},
		pdfPrinter: pdfPrinter,
	}
}

// Export renders req.Markdown and writes the resulting HTML or PDF file atomically.
func (e *Exporter) Export(ctx context.Context, req Request) error {
	if strings.TrimSpace(req.OutputPath) == "" {
		return errors.New(l10n.T("导出路径为空"))
	}
	if err := os.MkdirAll(filepath.Dir(req.OutputPath), 0o755); err != nil {
		return fmt.Errorf(l10n.T("创建导出目录失败：%w"), err)
	}

	htmlDoc, err := e.html.RenderHTML(req)
	if err != nil {
		return fmt.Errorf(l10n.T("生成 HTML 失败：%w"), err)
	}

	switch req.Format {
	case FormatHTML:
		_, err := fileio.SaveAtomic(req.OutputPath, strings.NewReader(htmlDoc))
		return err
	case FormatPDF:
		if e.pdfPrinter == nil {
			return errors.New(l10n.T("当前环境未初始化 PDF 打印服务"))
		}
		var baseURL string
		if req.SourceDir != "" {
			baseURL = (&url.URL{Scheme: "file", Path: filepath.ToSlash(req.SourceDir) + "/"}).String()
		}
		pdfBytes, err := e.pdfPrinter.PrintHTMLToPDF(ctx, htmlDoc, baseURL, PDFOptions{
			PageSize:  req.PageSize,
			Landscape: req.Landscape,
		})
		if err != nil {
			return fmt.Errorf(l10n.T("导出 PDF 失败：%w"), err)
		}
		_, err = fileio.SaveAtomic(req.OutputPath, bytes.NewReader(pdfBytes))
		return err
	default:
		return fmt.Errorf(l10n.T("不支持的导出格式：%s"), req.Format)
	}
}

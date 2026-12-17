package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/l10n"
)

// WebViewPDFPrinter prints rendered HTML documents to PDF using a transient hidden MyGo WebView window.
// WebView is created only for the duration of a PDF export and destroyed immediately afterward.
type WebViewPDFPrinter struct{}

// NewPDFPrinter returns a cross-platform WebView-backed PDF printer.
func NewPDFPrinter() WebViewPDFPrinter {
	return WebViewPDFPrinter{}
}

func (WebViewPDFPrinter) PrintHTMLToPDF(ctx context.Context, htmlDoc, baseURL string, opts export.PDFOptions) ([]byte, error) {
	width, height := 794, 1123
	if opts.Landscape {
		width, height = height, width
	}

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Miora PDF Export",
		Width:           width,
		Height:          height,
		Hidden:          true,
		BackgroundColor: "#FFFFFF",
	})
	defer win.Destroy()

	page := win.Page()
	if page == nil {
		return nil, errors.New(l10n.T("无法创建 WebView 打印上下文"))
	}

	done := make(chan error, 1)
	var once sync.Once
	finish := func(err error) {
		once.Do(func() { done <- err })
	}

	offFinish := page.OnDidFinishLoad(func() { finish(nil) })
	defer offFinish()
	offFail := page.OnDidFailLoad(func(le *mygo.LoadError) {
		if le != nil && le.Description != "" {
			finish(fmt.Errorf(l10n.T("加载导出页面失败：%s"), le.Description))
			return
		}
		finish(errors.New(l10n.T("加载导出页面失败")))
	})
	defer offFail()

	page.LoadHTML(htmlDoc, baseURL)

	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	select {
	case err := <-done:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timeout.C:
		return nil, errors.New(l10n.T("导出页面加载超时"))
	}

	// 等待字体就绪后再打印，避免首帧回退字体
	fontCtx, cancelFont := context.WithTimeout(ctx, 2*time.Second)
	_, _ = page.EvalContext(fontCtx, `document.fonts && document.fonts.ready ? document.fonts.ready.then(() => true) : true`)
	cancelFont()

	pageSize := mygo.PageA4
	if strings.EqualFold(strings.TrimSpace(opts.PageSize), "letter") {
		pageSize = mygo.PageLetter
	}
	return page.PrintToPDF(mygo.PDFOptions{
		PageSize:   pageSize,
		Landscape:  opts.Landscape,
		Margins:    &mygo.Margins{Top: 0.55, Right: 0.55, Bottom: 0.55, Left: 0.55},
		Background: true,
	})
}

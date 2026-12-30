//go:build memprof

package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/settings"
	"github.com/ywxzm03/Miora/internal/workspace"
)

type memSnapshot struct {
	Scenario      string  `json:"scenario"`
	Phase         string  `json:"phase"`
	HeapAllocMB   float64 `json:"heap_alloc_mb"`
	HeapInuseMB   float64 `json:"heap_inuse_mb"`
	HeapSysMB     float64 `json:"heap_sys_mb"`
	HeapObjects   uint64  `json:"heap_objects"`
	TotalAllocMB  float64 `json:"total_alloc_mb"`
	NumGC         uint32  `json:"num_gc"`
	NumGoroutine  int     `json:"num_goroutine"`
	HeapAllocB    uint64  `json:"heap_alloc_b"`
	HeapInuseB    uint64  `json:"heap_inuse_b"`
	TotalAllocB   uint64  `json:"total_alloc_b"`
	DurationMs    int64   `json:"duration_ms"`
}

func captureMemSnapshot(t *testing.T, scenario, phase string, startTotalAlloc uint64, startGC uint32, startTime time.Time) memSnapshot {
	t.Helper()
	runtime.GC()
	runtime.GC()
	debug.FreeOSMemory()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	snap := memSnapshot{
		Scenario:     scenario,
		Phase:        phase,
		HeapAllocMB:  float64(ms.HeapAlloc) / (1024 * 1024),
		HeapInuseMB:  float64(ms.HeapInuse) / (1024 * 1024),
		HeapSysMB:    float64(ms.HeapSys) / (1024 * 1024),
		HeapObjects:  ms.HeapObjects,
		TotalAllocMB: float64(ms.TotalAlloc-startTotalAlloc) / (1024 * 1024),
		NumGC:        ms.NumGC - startGC,
		NumGoroutine: runtime.NumGoroutine(),
		HeapAllocB:   ms.HeapAlloc,
		HeapInuseB:   ms.HeapInuse,
		TotalAllocB:  ms.TotalAlloc - startTotalAlloc,
		DurationMs:   time.Since(startTime).Milliseconds(),
	}
	if outDir := os.Getenv("MIORA_MEMPROF_DIR"); outDir != "" {
		_ = os.MkdirAll(outDir, 0o755)
		pprofPath := filepath.Join(outDir, fmt.Sprintf("%s_%s.pprof", scenario, phase))
		if f, err := os.Create(pprofPath); err == nil {
			_ = pprof.WriteHeapProfile(f)
			_ = f.Close()
		}
		jsonPath := filepath.Join(outDir, fmt.Sprintf("%s_%s.json", scenario, phase))
		if data, err := json.MarshalIndent(snap, "", "  "); err == nil {
			_ = os.WriteFile(jsonPath, data, 0o644)
		}
	}
	t.Logf("MEMPROF %s/%s: HeapAlloc=%.2fMB HeapInuse=%.2fMB HeapSys=%.2fMB Objs=%d TotalAlloc=%.2fMB GCs=%d Goroutines=%d Dur=%dms",
		scenario, phase, snap.HeapAllocMB, snap.HeapInuseMB, snap.HeapSysMB, snap.HeapObjects, snap.TotalAllocMB, snap.NumGC, snap.NumGoroutine, snap.DurationMs)
	return snap
}

func startCounters() (uint64, uint32, time.Time) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.TotalAlloc, ms.NumGC, time.Now()
}

func openAndSettleDoc(t *testing.T, a *app.App, tt *ui.Tester, path string) *app.Tab {
	t.Helper()
	wantBase := filepath.Base(path)
	a.OpenFile(path)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tab := a.ActiveTab(); tab != nil && filepath.Base(tab.Path) == wantBase && len(tab.Outline.Peek().Items) > 0 {
			for range 4 {
				tt.Frame()
			}
			return tab
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out opening %s", path)
	return nil
}

func makeTestPNG(w, h int, seed byte) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := img.PixOffset(x, y)
			img.Pix[off] = byte((x + int(seed)*17) & 0xff)
			img.Pix[off+1] = byte((y + int(seed)*31) & 0xff)
			img.Pix[off+2] = byte((x ^ y ^ int(seed)*13) & 0xff)
			img.Pix[off+3] = 255
		}
	}
	var buf bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	return buf.Bytes()
}

func makeSmallDoc() string {
	var b strings.Builder
	b.WriteString("# 日常笔记样例\n\n")
	for i := range 80 {
		fmt.Fprintf(&b, "## 小节 %d\n\n", i+1)
		b.WriteString("这是一段常规中文与 English 混排正文，包含 **加粗**、*斜体*、`inline_code` 与 [链接](https://example.com/doc)。\n\n")
		b.WriteString("- 列表项 A\n- 列表项 B\n\n")
	}
	return b.String()
}

func makeMediumDoc() string {
	var b strings.Builder
	b.WriteString("# 长技术文档样例\n\n")
	for i := range 2000 {
		if i%50 == 0 {
			fmt.Fprintf(&b, "## 章节 %d\n\n", i/50+1)
		}
		b.WriteString("长文档段落包含 **bold**、*italic*、`fmt.Sprintf`、[reference](https://example.com/article) 与中文说明内容。\n\n")
	}
	return b.String()
}

func makeLargeDoc() string {
	return make100kLineDoc()
}

func makeLongLineDoc() string {
	const paragraph = "多语言正文 **bold** and [reference](https://example.com/article).\n\n"
	return "# 超长单行样例\n\n" + strings.Repeat("**bold** abcdefg ", 1024) + "\n\n" + strings.Repeat(paragraph, 400)
}

func makeMathCJKDoc() string {
	var b strings.Builder
	b.WriteString("# 公式密集文档\n\n")
	exprs := []string{
		`\text{速度} = \frac{\text{距离}}{\text{时间}} + \sum_{i=1}^{n} \alpha_i x_i^2`,
		`\int_{-\infty}^{\infty} e^{-x^2} \, dx = \sqrt{\pi}`,
		`\frac{\partial u}{\partial t} + u \frac{\partial u}{\partial x} = \nu \frac{\partial^2 u}{\partial x^2}`,
		`\det(A - \lambda I) = \begin{vmatrix} a_{11}-\lambda & a_{12} \\ a_{21} & a_{22}-\lambda \end{vmatrix} = 0`,
		`E = \sqrt{(pc)^2 + (m_0 c^2)^2}`,
	}
	for i := range 30 {
		fmt.Fprintf(&b, "## 公式组 %d\n\n", i+1)
		fmt.Fprintf(&b, "行内公式 $f_%d(x) = \\sum_{k=1}^{%d} \\frac{x^k}{k!}$ 与中文说明 $\\text{变量}_%d = %d$。\n\n", i, i+3, i, i*2)
		fmt.Fprintf(&b, "$$\n%s + c_{%d}\n$$\n\n", exprs[i%len(exprs)], i)
	}
	return b.String()
}

func makeRichComplexDoc() string {
	var b strings.Builder
	b.WriteString("# 复杂排版文档\n\n")
	langs := []string{"go", "python", "typescript", "rust", "sql", "json"}
	for i := range 12 {
		fmt.Fprintf(&b, "## 综合模块 %d\n\n", i+1)
		fmt.Fprintf(&b, "```%s\nfunc sample%d(n int) int {\n\tsum := 0\n\tfor k := 0; k < n; k++ {\n\t\tsum += k * %d\n\t}\n\treturn sum\n}\n```\n\n", langs[i%len(langs)], i, i+1)
		b.WriteString("| 指标 | 基准值 | 目标值 | 备注说明 | 责任模块 |\n| :--- | ---: | ---: | :--- | :--- |\n")
		for r := range 12 {
			fmt.Fprintf(&b, "| 项目-%d-%d | %d.2 MB | %d.0 MB | **关键路径** `item_%d` | core/layer-%d |\n", i, r, 100+r*3, 50+r, r, r%4)
		}
		b.WriteString("\n")
		if i < 10 {
			fmt.Fprintf(&b, "```mermaid\ngraph TD\n  A%d[输入阶段%d] --> B%d{校验节点}\n  B%d -->|通过| C%d[渲染输出]\n  B%d -->|失败| D%d[错误提示]\n```\n\n", i, i, i, i, i, i, i)
		}
		b.WriteString("> 一级引用内容\n>> 二级嵌套引用与 **重点标注**\n\n- 顶层项\n  - 二级项\n    - 三级项\n\n")
	}
	return b.String()
}

func makeImageDoc(t *testing.T, dir string, count int) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# 多图文档样例\n\n")
	for i := range count {
		name := fmt.Sprintf("img_%02d.png", i)
		data := makeTestPNG(2560, 1440, byte(i+1))
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "## 图片 %d\n\n![示例图 %d](%s)\n\n", i+1, i+1, name)
	}
	// 2 张 Data URI 图片
	smallPNG := makeTestPNG(512, 384, 99)
	b64 := base64.StdEncoding.EncodeToString(smallPNG)
	for i := range 2 {
		fmt.Fprintf(&b, "## DataURI %d\n\n![data %d](data:image/png;base64,%s)\n\n", i+1, i+1, b64)
	}
	return b.String()
}

func TestMemoryProfileSuite(t *testing.T) {
	t.Run("empty_idle", func(t *testing.T) {
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		for range 5 {
			tt.Frame()
		}
		captureMemSnapshot(t, "empty_idle", "steady", ta, gc, st)
	})

	for _, tc := range []struct {
		name string
		gen  func() string
	}{
		{"doc_small_500L", makeSmallDoc},
		{"doc_medium_10kL", makeMediumDoc},
		{"doc_large_100kL", makeLargeDoc},
		{"doc_longline_16KB", makeLongLineDoc},
		{"media_math_cjk", makeMathCJKDoc},
		{"rich_complex", makeRichComplexDoc},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.name+".md")
			if err := os.WriteFile(path, []byte(tc.gen()), 0o644); err != nil {
				t.Fatal(err)
			}
			ta, gc, st := startCounters()
			a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
			defer a.Shutdown()
			tt := ui.NewTester(NewView(a), 1160, 760)
			defer tt.Close()
			tab := openAndSettleDoc(t, a, tt, path)
			// 滚动几次触发可视区渲染、公式/Mermaid 懒加载与缓存填充
			for range 12 {
				tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 500)
				tt.Frame()
			}
			time.Sleep(80 * time.Millisecond)
			for range 6 {
				tt.Frame()
			}
			_ = tab
			captureMemSnapshot(t, tc.name, "steady", ta, gc, st)
		})
	}

	t.Run("media_images_16", func(t *testing.T) {
		dir := t.TempDir()
		doc := makeImageDoc(t, dir, 16)
		path := filepath.Join(dir, "images.md")
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		openAndSettleDoc(t, a, tt, path)
		// 逐步滚动以加载全部 16+2 张图片
		for range 30 {
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 420)
			tt.Frame()
			time.Sleep(25 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		for range 6 {
			tt.Frame()
		}
		captureMemSnapshot(t, "media_images_16", "steady", ta, gc, st)
	})

	t.Run("multi_tab_10_rich", func(t *testing.T) {
		dir := t.TempDir()
		imgDoc := makeImageDoc(t, dir, 4)
		sources := []string{
			makeMediumDoc(),
			makeRichComplexDoc(),
			makeMathCJKDoc(),
			imgDoc,
			makeSmallDoc(),
		}
		var paths []string
		for i := range 10 {
			p := filepath.Join(dir, fmt.Sprintf("rich_tab_%02d.md", i+1))
			content := fmt.Sprintf("# 富文本标签页 %d\n\n%s", i+1, sources[i%len(sources)])
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		for _, p := range paths {
			openAndSettleDoc(t, a, tt, p)
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 450)
			tt.Frame()
		}
		time.Sleep(150 * time.Millisecond)
		for range 5 {
			tt.Frame()
		}
		captureMemSnapshot(t, "multi_tab_10_rich", "opened_10", ta, gc, st)

		for _, tab := range append([]*app.Tab(nil), a.Tabs.Peek()...) {
			a.RequestCloseTab(tab.ID)
			tt.Frame()
		}
		for range 6 {
			tt.Frame()
		}
		captureMemSnapshot(t, "multi_tab_10_rich", "closed_all", ta, gc, st)
	})

	t.Run("multi_tab_15_lifecycle", func(t *testing.T) {
		dir := t.TempDir()
		imgDoc := makeImageDoc(t, dir, 4)
		sources := []string{
			makeMediumDoc(),
			makeRichComplexDoc(),
			makeMathCJKDoc(),
			imgDoc,
			makeSmallDoc(),
		}
		var paths []string
		for i := range 15 {
			p := filepath.Join(dir, fmt.Sprintf("tab_%02d.md", i+1))
			content := fmt.Sprintf("# 标签页 %d\n\n%s", i+1, sources[i%len(sources)])
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		for _, p := range paths {
			openAndSettleDoc(t, a, tt, p)
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 450)
			tt.Frame()
		}
		time.Sleep(150 * time.Millisecond)
		for range 5 {
			tt.Frame()
		}
		captureMemSnapshot(t, "multi_tab_15_lifecycle", "opened_15", ta, gc, st)

		// 依次关闭全部标签，测回落
		for _, tab := range append([]*app.Tab(nil), a.Tabs.Peek()...) {
			a.RequestCloseTab(tab.ID)
			tt.Frame()
		}
		for range 6 {
			tt.Frame()
		}
		captureMemSnapshot(t, "multi_tab_15_lifecycle", "closed_all", ta, gc, st)
	})

	t.Run("edit_history_300", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "edit.md")
		if err := os.WriteFile(path, []byte(makeMediumDoc()), 0o644); err != nil {
			t.Fatal(err)
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 10 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		tab := openAndSettleDoc(t, a, tt, path)
		tab.Editor.GoTo(editor.Pos{Line: 100})
		tt.Frame()

		// 300 次编辑（独立事务，模拟真实间歇输入与大段粘贴）
		payload := strings.Repeat("编辑测试段落内容 **bold** ", 20)
		tt.SetClipboard(payload)
		for i := range 300 {
			if i%15 == 0 {
				tt.Key(ui.Cmd, ui.KeyV)
			} else {
				tt.Type("测")
				tab.Editor.Buffer.Edit(editor.Edit{Start: tab.Editor.Cursor(), End: tab.Editor.Cursor(), Text: " "})
				tt.Frame()
			}
		}
		// 100 次 undo + 50 次 redo
		for range 100 {
			tt.Key(ui.Cmd, ui.KeyZ)
		}
		for range 50 {
			tt.Key(ui.Cmd, ui.KeyY)
		}
		// 打开查找
		tab.Editor.OpenFind(false)
		tt.Frame()
		captureMemSnapshot(t, "edit_history_300", "steady", ta, gc, st)
	})

	t.Run("theme_font_switch", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "theme.md")
		if err := os.WriteFile(path, []byte(makeRichComplexDoc()+"\n\n"+makeMathCJKDoc()), 0o644); err != nil {
			t.Fatal(err)
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		openAndSettleDoc(t, a, tt, path)
		themes := []string{settings.ThemeDark, settings.ThemeLight}
		sizes := []int{14, 16, 18, 20}
		for i := range 8 {
			a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) {
				cfg.Theme = themes[i%2]
				cfg.FontSize = sizes[i%len(sizes)]
			})
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 300)
			for range 3 {
				tt.Frame()
			}
		}
		captureMemSnapshot(t, "theme_font_switch", "steady", ta, gc, st)
	})

	t.Run("large_workspace_3000", func(t *testing.T) {
		dir := t.TempDir()
		for d := range 30 {
			sub := filepath.Join(dir, fmt.Sprintf("folder_%02d", d))
			if err := os.MkdirAll(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			for f := range 100 {
				p := filepath.Join(sub, fmt.Sprintf("note_%02d_%03d.md", d, f))
				if err := os.WriteFile(p, []byte("# Title\n\nBody\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		ta, gc, st := startCounters()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		defer a.Shutdown()
		tt := ui.NewTester(NewView(a), 1160, 760)
		defer tt.Close()
		mountStart := time.Now()
		a.OpenFolderPath(dir)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if len(a.TempRows.Peek()) > 20 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mountDur := time.Since(mountStart)
		// 展开前 15 个子目录并做一次搜索
		for d := range 15 {
			a.ToggleDir(workspace.SectionTemp, filepath.Join(dir, fmt.Sprintf("folder_%02d", d)))
		}
		tt.Frame()
		searchStart := time.Now()
		a.SetSearchQuery("note_05")
		for range 4 {
			tt.Frame()
		}
		searchDur := time.Since(searchStart)
		t.Logf("WORKSPACE_3000: mount=%dms search=%dus", mountDur.Milliseconds(), searchDur.Microseconds())
		a.SetSearchQuery("")
		for range 4 {
			tt.Frame()
		}
		captureMemSnapshot(t, "large_workspace_3000", "steady", ta, gc, st)
	})
}

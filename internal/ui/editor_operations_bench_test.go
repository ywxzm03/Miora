package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

type textOperationCase struct {
	name    string
	prepare func(*ui.Tester, *app.Tab)
	run     func(*ui.Tester)
	restore func(*ui.Tester)
}

func BenchmarkTextOperations(b *testing.B) {
	for _, doc := range []struct {
		name string
		text string
		line int
	}{
		{
			name: "2000_paragraphs",
			text: "# 性能诊断\n\n" + strings.Repeat("正文段落。\n\n", 2000),
			line: 1000,
		},
		{
			name: "120000_lines",
			text: "# 性能诊断\n\n" + strings.Repeat("正文 paragraph with **emphasis** and [reference](https://example.com/article).\n", 120000),
			line: 60000,
		},
	} {
		b.Run(doc.name, func(b *testing.B) {
			for _, tc := range textOperationCases() {
				b.Run(tc.name, func(b *testing.B) {
					_, tt, tab := openTextOperationDocument(b, doc.text, doc.line)
					if tc.prepare != nil {
						tc.prepare(tt, tab)
						tt.Frame()
					}
					b.ResetTimer()

					var samples [512]time.Duration
					var frames, arranged, painted int
					var n int
					b.ReportAllocs()
					for b.Loop() {
						b.StopTimer()
						before := tt.Stats()
						b.StartTimer()
						start := time.Now()
						tc.run(tt)
						samples[n%len(samples)] = time.Since(start)
						b.StopTimer()
						after := tt.Stats()
						frames += after.Frames - before.Frames
						arranged += after.Arranged - before.Arranged
						painted += after.Painted - before.Painted
						n++
						if tc.restore != nil {
							tc.restore(tt)
						}
						b.StartTimer()
					}
					used := samples[:min(n, len(samples))]
					slices.Sort(used)
					b.ReportMetric(historyPercentile(used, .50), "p50-ns")
					b.ReportMetric(historyPercentile(used, .95), "p95-ns")
					b.ReportMetric(float64(frames)/float64(n), "frames/op")
					b.ReportMetric(float64(arranged)/float64(n), "arranged/op")
					b.ReportMetric(float64(painted)/float64(n), "painted/op")
				})
			}
		})
	}
}

func textOperationCases() []textOperationCase {
	return []textOperationCase{
		{
			name:    "cursor_right",
			run:     func(tt *ui.Tester) { tt.Key(0, ui.KeyRight) },
			restore: func(tt *ui.Tester) { tt.Key(0, ui.KeyLeft) },
		},
		{
			name: "type",
			run:  func(tt *ui.Tester) { tt.Type("字") },
			restore: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyZ)
			},
		},
		{
			name: "backspace",
			prepare: func(tt *ui.Tester, _ *app.Tab) {
				tt.Type("字")
			},
			run: func(tt *ui.Tester) {
				tt.Key(0, ui.KeyBackspace)
			},
			restore: func(tt *ui.Tester) {
				tt.Type("字")
			},
		},
		{
			name: "copy",
			prepare: func(_ *ui.Tester, tab *app.Tab) {
				start := tab.Editor.Cursor()
				tab.Editor.Select(start, start+len("正文段落。"))
			},
			run: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyC)
			},
		},
		{
			name: "paste",
			prepare: func(tt *ui.Tester, _ *app.Tab) {
				tt.SetClipboard("粘贴文本")
			},
			run: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyV)
			},
			restore: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyZ)
			},
		},
		{
			name: "undo",
			prepare: func(tt *ui.Tester, _ *app.Tab) {
				tt.Type("字")
			},
			run: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyZ)
			},
			restore: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyY)
			},
		},
		{
			name: "redo",
			prepare: func(tt *ui.Tester, _ *app.Tab) {
				tt.Type("字")
				tt.Key(ui.Cmd, ui.KeyZ)
			},
			run: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyY)
			},
			restore: func(tt *ui.Tester) {
				tt.Key(ui.Cmd, ui.KeyZ)
			},
		},
	}
}

func openTextOperationDocument(b *testing.B, text string, line int) (*app.App, *ui.Tester, *app.Tab) {
	b.Helper()
	path := filepath.Join(b.TempDir(), "operations.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		b.Fatal(err)
	}
	a := app.New(app.Config{OutlineDebounce: time.Hour})
	b.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	b.Cleanup(tt.Close)
	a.OpenFile(path)
	for deadline := time.Now().Add(10 * time.Second); a.ActiveTab() == nil; {
		if time.Now().After(deadline) {
			b.Fatal("document did not open")
		}
		tt.Frame()
	}
	tab := a.ActiveTab()
	tab.Editor.GoTo(editor.Pos{Line: line})
	for range 3 {
		tt.Frame()
	}
	return a, tt, tab
}

func historyPercentile(sorted []time.Duration, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return float64(sorted[int(p*float64(len(sorted)-1))])
}

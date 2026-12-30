package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
)

// make100kLineDoc 生成 100,000 行 (~4.1 MB) 含标题、中英混排、行内样式与链接的 Markdown 压测文档
func make100kLineDoc() string {
	const (
		totalBlocks     = 50000 // 每块 2 行（正文/标题 + 空行），共 100,000 行
		headingInterval = 250   // 每 500 行一个二级标题，共 ~200 个大纲节点
		paragraph       = "多语言正文 **bold** *italic* `code` and [reference](https://example.com/article).\n\n"
	)
	var b strings.Builder
	b.Grow(totalBlocks * (len(paragraph) + 4))
	b.WriteString("# 100k 性能压测文档\n\n")
	for i := 1; i < totalBlocks; i++ {
		if i%headingInterval == 0 {
			fmt.Fprintf(&b, "## 章节 %d\n\n", i/headingInterval)
			continue
		}
		b.WriteString(paragraph)
	}
	return b.String()
}

func BenchmarkDocumentOpen100k(b *testing.B) {
	source := make100kLineDoc()
	path := filepath.Join(b.TempDir(), "open_100k.md")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		b.Fatal(err)
	}

	var openSamples, settledSamples []time.Duration
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		b.StopTimer()
		a := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
		tt := ui.NewTester(NewView(a), 1160, 760)
		tt.Frame()
		b.StartTimer()

		start := time.Now()
		a.OpenFile(path)
		var firstFrame time.Duration
		for deadline := time.Now().Add(20 * time.Second); ; {
			tt.Frame()
			tab := a.ActiveTab()
			if tab != nil && firstFrame == 0 {
				firstFrame = time.Since(start)
			}
			if tab != nil && len(tab.Outline.Peek().Items) > 0 {
				break
			}
			if time.Now().After(deadline) {
				b.Fatal("100k document did not settle")
			}
			time.Sleep(time.Millisecond)
		}
		settled := time.Since(start)

		b.StopTimer()
		openSamples = append(openSamples, firstFrame)
		settledSamples = append(settledSamples, settled)
		tt.Close()
		a.Shutdown()
		b.StartTimer()
	}
	slices.Sort(openSamples)
	slices.Sort(settledSamples)
	b.ReportMetric(historyPercentile(openSamples, .50)/1e6, "first-frame-p50-ms")
	b.ReportMetric(historyPercentile(settledSamples, .50)/1e6, "settled-p50-ms")
	b.ReportMetric(historyPercentile(settledSamples, .95)/1e6, "settled-p95-ms")
}

func BenchmarkEditorStress(b *testing.B) {
	const continuousSteps = 60
	source := make100kLineDoc()
	const midLine = 50000

	for _, operation := range []string{"scroll", "typing", "backspace", "delete", "undo", "redo"} {
		b.Run("100000_lines/"+operation, func(b *testing.B) {
			a, tt, tab := openTextOperationDocument(b, source, midLine)
			for deadline := time.Now().Add(15 * time.Second); len(tab.Outline.Peek().Items) == 0; {
				if time.Now().After(deadline) {
					b.Fatal("outline did not load")
				}
				tt.Frame()
				time.Sleep(time.Millisecond)
			}
			a.ToggleSidebarOpen()
			tt.Advance(workspaceMotion.Duration)
			ed := tab.Editor

			if operation == "scroll" {
				from := ed.ScrollY()
				tt.Scroll(ui.Point{X: 620, Y: 390}, 0, 160)
				tt.Advance(200 * time.Millisecond)
				if ed.ScrollY() <= from {
					b.Fatal("wheel did not scroll the editor")
				}
			}

			var samples []time.Duration
			var overBudget int
			var elapsed time.Duration
			measure := func(fn func()) {
				start := time.Now()
				fn()
				d := time.Since(start)
				elapsed += d
				samples = append(samples, d)
				if d > 16600*time.Microsecond {
					overBudget++
				}
			}

			// 准备 60 组不会被合并的独立撤销事务（每步均改变缓冲长度，用于连续撤销/重做）
			prepareUndoHistory := func() (origLen, editedLen int) {
				ed.Buffer.Reset(source)
				a.SyncTabText(tab)
				ed.GoTo(editor.Pos{Line: midLine})
				tt.Frame()
				origLen = ed.Buffer.Len()
				snap := ed.Buffer.Snapshot()
				pos := snap.LineStart(midLine)
				for i := range continuousSteps {
					ins := fmt.Sprintf("词%02d ", i)
					ed.Buffer.Edit(editor.Edit{Start: pos, End: pos, Text: ins})
					pos += len(ins)
				}
				a.SyncTabText(tab)
				ed.GoTo(editor.Pos{Line: midLine})
				tt.Frame()
				editedLen = ed.Buffer.Len()
				return origLen, editedLen
			}

			before := tt.Stats()
			var memoryBefore, memoryAfter runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&memoryBefore)
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				switch operation {
				case "scroll":
					for range 15 {
						measure(func() { tt.Scroll(ui.Point{X: 620, Y: 390}, 0, 160) })
						measure(tt.Frame)
					}
					for range 15 {
						measure(func() { tt.Scroll(ui.Point{X: 620, Y: 390}, 0, -160) })
						measure(tt.Frame)
					}

				case "typing":
					b.StopTimer()
					ed.Buffer.Reset(source)
					a.SyncTabText(tab)
					// 定位到第 50002 行中部，连续 60 次按键输入中英混排、行内 Markdown 语法与回车换行
					snap := ed.Buffer.Snapshot()
					startPos := snap.LineStart(midLine+2) + len("多语言正文 ")
					ed.Select(startPos, startPos)
					tt.Frame()
					origLen := ed.Buffer.Len()
					const sampleInput = "连续输入测试 **bold** `code` and text\n第二行性能验证 Markdown typing 123456"
					inputRunes := []rune(sampleInput)[:continuousSteps]
					b.StartTimer()

					for _, r := range inputRunes {
						if r == '\n' {
							measure(func() { tt.Key(0, ui.KeyEnter) })
						} else {
							s := string(r)
							measure(func() { tt.Type(s) })
						}
					}

					b.StopTimer()
					if ed.Buffer.Len() < origLen+len(string(inputRunes)) {
						b.Fatalf("continuous typing did not insert expected text: before=%d after=%d", origLen, ed.Buffer.Len())
					}
					b.StartTimer()

				case "backspace":
					b.StopTimer()
					ed.Buffer.Reset(source)
					a.SyncTabText(tab)
					// 定位到第 50004 行中部（UTF-8 安全偏移），连续 60 次退格会跨单词、行内标记、空行和换行符
					snap := ed.Buffer.Snapshot()
					startPos := snap.LineStart(midLine+4) + len("多语言正文 **bold** *italic* ")
					ed.Select(startPos, startPos)
					tt.Frame()
					origLen := ed.Buffer.Len()
					b.StartTimer()

					for range continuousSteps {
						measure(func() { tt.Key(0, ui.KeyBackspace) })
					}

					b.StopTimer()
					if ed.Buffer.Len() >= origLen-continuousSteps+1 {
						b.Fatalf("continuous backspace did not delete enough text: before=%d after=%d", origLen, ed.Buffer.Len())
					}
					b.StartTimer()

				case "delete":
					b.StopTimer()
					ed.Buffer.Reset(source)
					a.SyncTabText(tab)
					// 定位到第 50002 行中后部，连续 60 次前向删除会跨样式、链接、空行并合并下一段
					snap := ed.Buffer.Snapshot()
					startPos := snap.LineStart(midLine+2) + len("多语言正文 **bold** *italic* ")
					ed.Select(startPos, startPos)
					tt.Frame()
					origLen := ed.Buffer.Len()
					b.StartTimer()

					for range continuousSteps {
						measure(func() { tt.Key(0, ui.KeyDelete) })
					}

					b.StopTimer()
					if ed.Buffer.Len() >= origLen-continuousSteps+1 {
						b.Fatalf("continuous delete did not delete enough text: before=%d after=%d", origLen, ed.Buffer.Len())
					}
					b.StartTimer()

				case "undo":
					b.StopTimer()
					origLen, _ := prepareUndoHistory()
					b.StartTimer()

					for step := range continuousSteps {
						measure(func() { tt.Key(ui.Cmd, ui.KeyZ) })
						if step == continuousSteps-2 && ed.Buffer.Len() == origLen {
							b.Fatal("undo groups were unexpectedly coalesced")
						}
					}

					b.StopTimer()
					if ed.Buffer.Len() != origLen {
						b.Fatalf("continuous undo did not restore original length: got=%d want=%d", ed.Buffer.Len(), origLen)
					}
					b.StartTimer()

				case "redo":
					b.StopTimer()
					origLen, editedLen := prepareUndoHistory()
					for range continuousSteps {
						tt.Key(ui.Cmd, ui.KeyZ)
					}
					if ed.Buffer.Len() != origLen {
						b.Fatalf("undo setup failed: got=%d want=%d", ed.Buffer.Len(), origLen)
					}
					b.StartTimer()

					for step := range continuousSteps {
						measure(func() { tt.Key(ui.Cmd, ui.KeyY) })
						if step == continuousSteps-2 && ed.Buffer.Len() == editedLen {
							b.Fatal("redo groups were unexpectedly coalesced")
						}
					}

					b.StopTimer()
					if ed.Buffer.Len() != editedLen {
						b.Fatalf("continuous redo did not restore edited length: got=%d want=%d", ed.Buffer.Len(), editedLen)
					}
					b.StartTimer()
				}
			}

			runtime.ReadMemStats(&memoryAfter)
			after := tt.Stats()
			if operation == "scroll" && after.Painted == before.Painted {
				b.Fatal("scroll did not paint")
			}
			slices.Sort(samples)
			b.ReportMetric(historyPercentile(samples, .50), "step-p50-ns")
			b.ReportMetric(historyPercentile(samples, .95), "step-p95-ns")
			b.ReportMetric(float64(samples[len(samples)-1]), "step-max-ns")
			b.ReportMetric(100*float64(overBudget)/float64(len(samples)), "steps-over-16.6ms-pct")
			b.ReportMetric(float64(memoryAfter.NumGC-memoryBefore.NumGC), "GCs")
			runtime.GC()
			runtime.ReadMemStats(&memoryAfter)
			b.ReportMetric(float64(memoryAfter.HeapAlloc), "retained-heap-B")
		})
	}
}

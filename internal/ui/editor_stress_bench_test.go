package ui

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func BenchmarkEditorStress(b *testing.B) {
	const paragraph = "多语言正文 **bold** and [reference](https://example.com/article).\n\n"
	for _, doc := range []struct {
		name, source string
		line         int
	}{
		{"120000_lines", "# Stress\n\n" + strings.Repeat(paragraph, 60000), 60000},
		{"16384_byte_line", "# Stress\n\n" + strings.Repeat("**bold** abcdefg ", 1024) + "\n\n" + strings.Repeat(paragraph, 400), 2},
	} {
		for _, operation := range []string{"scroll", "edit_history"} {
			b.Run(doc.name+"/"+operation, func(b *testing.B) {
				a, tt, tab := openTextOperationDocument(b, doc.source, doc.line)
				for deadline := time.Now().Add(10 * time.Second); len(tab.Outline.Peek().Items) == 0; {
					if time.Now().After(deadline) {
						b.Fatal("outline did not load")
					}
					tt.Frame()
					time.Sleep(time.Millisecond)
				}
				a.ToggleSidebarOpen()
				tt.Advance(workspaceMotion.Duration)
				ed := tab.Editor
				var samples []time.Duration
				var overBudget int
				elapsed := time.Duration(0)
				if operation == "scroll" {
					from := ed.ScrollY()
					tt.Scroll(ui.Point{X: 620, Y: 390}, 0, 160)
					tt.Advance(200 * time.Millisecond)
					if ed.ScrollY() <= from {
						b.Fatal("wheel did not scroll the editor")
					}
				}
				before := tt.Stats()
				b.ReportAllocs()
				measure := func(input func()) {
					start := time.Now()
					input()
					d := time.Since(start)
					elapsed += d
					samples = append(samples, d)
					if d > time.Second/60 {
						overBudget++
					}
				}
				wheel := func() { tt.Scroll(ui.Point{X: 620, Y: 390}, 0, 160) }
				back := func() { tt.Scroll(ui.Point{X: 620, Y: 390}, 0, -160) }
				insert := func() { tt.Type("字") }
				undo := func() { tt.Key(ui.Cmd, ui.KeyZ) }
				redo := func() { tt.Key(ui.Cmd, ui.KeyY) }
				reset := func() { tt.Key(ui.Cmd, ui.KeyZ) }
				var memoryBefore, memoryAfter runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&memoryBefore)
				b.ResetTimer()
				for b.Loop() {
					switch operation {
					case "scroll":
						measure(wheel)
						for range 5 {
							measure(tt.Frame)
						}
						measure(back)
						for range 5 {
							measure(tt.Frame)
						}
					case "edit_history":
						measure(insert)
						measure(undo)
						measure(redo)
						measure(reset)
					}
				}
				runtime.ReadMemStats(&memoryAfter)
				after := tt.Stats()
				if operation == "edit_history" && ed.Buffer.String() != doc.source {
					b.Fatal("undo/redo did not restore original source")
				}
				if operation == "scroll" && after.Painted == before.Painted {
					b.Fatal("scroll did not paint")
				}
				slices.Sort(samples)
				b.ReportMetric(historyPercentile(samples, .50), "step-p50-ns")
				b.ReportMetric(historyPercentile(samples, .95), "step-p95-ns")
				b.ReportMetric(float64(samples[len(samples)-1]), "step-max-ns")
				b.ReportMetric(100*float64(overBudget)/float64(len(samples)), "steps-over-16ms-pct")
				b.ReportMetric(float64(after.Frames-before.Frames)/elapsed.Seconds(), "tester-frames/s")
				b.ReportMetric(float64(memoryAfter.NumGC-memoryBefore.NumGC), "GCs")
				runtime.GC()
				runtime.ReadMemStats(&memoryAfter)
				b.ReportMetric(float64(memoryAfter.HeapAlloc), "retained-heap-B")
				b.ReportMetric(float64(memoryAfter.HeapAlloc)-float64(memoryBefore.HeapAlloc), "heap-delta-B")
			})
		}
	}
}

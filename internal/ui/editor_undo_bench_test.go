package ui

import (
	"fmt"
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

func BenchmarkEditorUndoRedo(b *testing.B) {
	const line = "正文 paragraph with **emphasis** and [reference](https://example.com/article).\n"
	for _, lineCount := range []int{100, 12000, 120000} {
		source := "# 性能基准\n\n" + strings.Repeat(line, lineCount)
		for _, target := range []struct {
			name             string
			line             int
			keys             int
			changeBeforeView bool
		}{
			{name: "single_at_end", line: lineCount, keys: 1},
			{name: "group_at_start", line: 2, keys: 24},
			{name: "edit_above_view", line: lineCount, keys: 1, changeBeforeView: true},
		} {
			b.Run(fmt.Sprintf("%d_lines/%s", lineCount, target.name), func(b *testing.B) {
				path := filepath.Join(b.TempDir(), "history.md")
				if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
					b.Fatal(err)
				}
				// 单独测输入帧。初次大纲解析完成，后续防抖解析留到计时区间之外
				a := app.New(app.Config{OutlineDebounce: time.Hour})
				defer a.Shutdown()
				tt := ui.NewTester(NewView(a), 1080, 700)
				defer tt.Close()
				a.OpenFile(path)
				settle := func() bool {
					tab := a.ActiveTab()
					return tab != nil && len(tab.Outline.Peek().Items) == 1
				}
				for deadline := time.Now().Add(5 * time.Second); !settle(); {
					if time.Now().After(deadline) {
						b.Fatal("document did not open")
					}
					tt.Frame()
					time.Sleep(time.Millisecond)
				}
				tab := a.ActiveTab()
				tab.Editor.GoTo(editor.Pos{Line: target.line})
				tt.Frame()
				original := tab.Editor.Buffer.Len()
				if target.changeBeforeView {
					// 文本变更位于文首，光标仍停留在文末
					start := tab.Editor.Buffer.Snapshot().LineStart(2)
					tab.Editor.Buffer.Edit(editor.Edit{Start: start, End: start, Text: "字"})
					tt.Frame()
				} else {
					for range target.keys {
						tt.Type("字")
					}
				}
				changed := original + target.keys*len("字")
				tt.Key(ui.Cmd, ui.KeyZ)
				if tab.Editor.Buffer.Len() != original || tab.Dirty.Peek() {
					b.Fatal("expected one undo to restore the saved document")
				}
				tt.Key(ui.Cmd, ui.KeyY)
				if tab.Editor.Buffer.Len() != changed || !tab.Dirty.Peek() {
					b.Fatal("expected one redo to restore the edit")
				}
				b.ReportAllocs()
				var undoSamples, redoSamples [512]time.Duration
				var n int
				for b.Loop() {
					start := time.Now()
					tt.Key(ui.Cmd, ui.KeyZ)
					afterUndo := time.Now()
					tt.Key(ui.Cmd, ui.KeyY)
					undoSamples[n%len(undoSamples)] = afterUndo.Sub(start)
					redoSamples[n%len(redoSamples)] = time.Since(afterUndo)
					n++
				}
				b.ReportMetric(historyP95(undoSamples[:min(n, len(undoSamples))]), "undo-p95-ns")
				b.ReportMetric(historyP95(redoSamples[:min(n, len(redoSamples))]), "redo-p95-ns")
				if tab.Editor.Buffer.Len() != changed || !tab.Dirty.Peek() {
					b.Fatal("shortcut pair did not restore the edit")
				}
			})
		}
	}
}

func BenchmarkEditorTyping(b *testing.B) {
	const line = "正文 paragraph with **emphasis** and [reference](https://example.com/article).\n"
	for _, lineCount := range []int{100, 12000, 120000} {
		for _, atEnd := range []bool{false, true} {
			position := "at_start"
			if atEnd {
				position = "at_end"
			}
			b.Run(fmt.Sprintf("%d_lines/%s", lineCount, position), func(b *testing.B) {
				path := filepath.Join(b.TempDir(), "typing.md")
				if err := os.WriteFile(path, []byte("# 性能基准\n\n"+strings.Repeat(line, lineCount)), 0o644); err != nil {
					b.Fatal(err)
				}
				a := app.New(app.Config{OutlineDebounce: time.Hour})
				defer a.Shutdown()
				tt := ui.NewTester(NewView(a), 1080, 700)
				defer tt.Close()
				a.OpenFile(path)
				for deadline := time.Now().Add(5 * time.Second); a.ActiveTab() == nil || len(a.ActiveTab().Outline.Peek().Items) != 1; {
					if time.Now().After(deadline) {
						b.Fatal("document did not open")
					}
					tt.Frame()
					time.Sleep(time.Millisecond)
				}
				ed := a.ActiveTab().Editor
				line := 2
				if atEnd {
					line = lineCount
				}
				ed.GoTo(editor.Pos{Line: line})
				tt.Frame()
				original := ed.Buffer.Len()
				var samples [512]time.Duration
				var n int
				for b.Loop() {
					for range 24 {
						start := time.Now()
						tt.Type("字")
						samples[n%len(samples)] = time.Since(start)
						n++
					}
					b.StopTimer()
					if ed.Buffer.Len() != original+24*len("字") {
						b.Fatal("typing did not insert all characters")
					}
					for ed.Buffer.Len() > original {
						previous := ed.Buffer.Len()
						tt.Key(ui.Cmd, ui.KeyZ)
						if ed.Buffer.Len() >= previous {
							b.Fatal("undo did not remove typed text")
						}
					}
					if ed.Buffer.Len() != original {
						b.Fatal("undo did not restore the original text")
					}
					b.StartTimer()
				}
				b.ReportMetric(historyP95(samples[:min(n, len(samples))]), "key-p95-ns")
			})
		}
	}
}

func historyP95(samples []time.Duration) float64 {
	slices.Sort(samples)
	return float64(samples[(95*len(samples)+99)/100-1])
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestEditorStopsAtLastLine(t *testing.T) {
	a, tt := openReaderScrollFixture(t)
	tt.Scroll(ui.Point{X: 540, Y: 400}, 0, 100000)
	ed := a.ActiveTab().Editor
	want := ed.LineTop(ed.Buffer.LineCount()) - ed.ViewportHeight()
	if want <= 0 || ed.ScrollY() < want-1 || ed.ScrollY() > want+1 {
		t.Fatalf("editor bottom scroll offset = %g, want %g", ed.ScrollY(), want)
	}
}

func openReaderScrollFixture(t *testing.T) (*app.App, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "long.md")
	text := strings.Repeat("正文段落。\n\n", 80) + "最后一行"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	a.OpenFile(path)
	waitApp(t, tt, func() bool { return a.ActiveTab() != nil })
	a.ToggleSidebarOpen()
	tt.Frame()
	return a, tt
}

func TestClosingLeftTabSlidesRemainingCapsule(t *testing.T) {
	dir := t.TempDir()
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	for i, name := range []string{"left.md", "right.md"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("# "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		a.OpenFile(path)
		waitApp(t, tt, func() bool { return len(a.Tabs.Peek()) == i+1 })
	}
	before, _ := tt.Find("标签 right.md")
	if err := tt.Click("关闭 left.md"); err != nil {
		t.Fatal(err)
	}
	moving, ok := tt.Find("标签 right.md")
	if !ok {
		t.Fatal("remaining capsule disappeared")
	}
	tt.Advance(300 * time.Millisecond)
	settled, _ := tt.Find("标签 right.md")
	if !(moving.X > settled.X+1 && moving.X <= before.X+1 && settled.X < before.X-1) {
		t.Fatalf("capsule did not slide: before=%g moving=%g settled=%g", before.X, moving.X, settled.X)
	}
}

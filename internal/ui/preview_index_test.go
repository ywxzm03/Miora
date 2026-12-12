package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func TestPreviewDoesNotAllocateFullLineIndexForEveryList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lists.md")
	text := "# Lists\n\n" + strings.Repeat("- A list item\n\n---\n\n", 200) + strings.Repeat("\n", 30000)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app.New(app.Config{})
	t.Cleanup(a.Shutdown)
	tt := ui.NewTester(NewView(a), 1080, 700)
	t.Cleanup(tt.Close)
	a.OpenFile(path)
	waitApp(t, tt, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 1
	})
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	a.ToggleViewMode()
	tt.Frame()
	runtime.ReadMemStats(&after)
	if _, found := tt.AccessByRole(ui.RoleHeading, "Lists"); !found {
		t.Fatal("preview did not mount")
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 48<<20 {
		t.Fatalf("preview allocated %d bytes for %d bytes of list source", n, len(text))
	}
}

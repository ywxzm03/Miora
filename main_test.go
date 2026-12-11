package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	mdxui "mdx/internal/ui"
)

func TestOpenArgPathsHandlesFolderAndFile(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "README.md")
	if err := os.WriteFile(doc, []byte("# MDX\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	controller := app.New(app.Config{OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { controller.Shutdown() })

	tt := ui.NewTester(mdxui.NewView(controller), 1000, 680)
	openArgPaths(controller, []string{"--ignored-flag", dir, doc})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if controller.Workspace.RootPath != "" && controller.ActiveTab() != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if controller.Workspace.RootPath == "" || controller.ActiveTab() == nil {
		t.Fatalf("expected folder and file opened, root=%q active=%v", controller.Workspace.RootPath, controller.ActiveTab())
	}
}

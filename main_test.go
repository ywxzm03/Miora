package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdx/internal/app"
)

func TestModeMenuItemHasNoFormattingShortcut(t *testing.T) {
	controller := app.New(app.Config{})
	t.Cleanup(controller.Shutdown)
	for _, menu := range buildMenu(controller, nil).Items() {
		for _, item := range menu.Submenu {
			if item.Label == "切换阅读模式" {
				if item.Accelerator != "" {
					t.Fatalf("mode menu accelerator = %q, want none", item.Accelerator)
				}
				return
			}
		}
	}
	t.Fatal("mode menu item is missing")
}

func TestOpenArgPathsHandlesFolderAndFile(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "README.md")
	if err := os.WriteFile(doc, []byte("# MDX\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	posted := make(chan func(), 32)
	controller := app.New(app.Config{
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(func() { controller.Shutdown() })

	openArgPaths(controller, []string{"--ignored-flag", dir, doc})

	deadline := time.After(2 * time.Second)
	for controller.WorkspaceRoot.Peek() == "" || controller.ActiveTab() == nil {
		select {
		case fn := <-posted:
			fn()
		case <-deadline:
			t.Fatalf("expected folder and file opened, root=%q active=%v", controller.WorkspaceRoot.Peek(), controller.ActiveTab())
		}
	}
}

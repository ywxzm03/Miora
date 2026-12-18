package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ywxzm03/Miora/internal/app"
)

func TestOpenArgPathsHandlesFolderAndFile(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "README.md")
	if err := os.WriteFile(doc, []byte("# Miora\n"), 0o644); err != nil {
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
	for !controller.HasRoots.Peek() || controller.ActiveTab() == nil {
		select {
		case fn := <-posted:
			fn()
		case <-deadline:
			t.Fatalf("expected folder and file opened, hasRoots=%v active=%v", controller.HasRoots.Peek(), controller.ActiveTab())
		}
	}
}

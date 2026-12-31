package main

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

	controller.OpenPaths(resolveArgPaths([]string{"--ignored-flag", dir, doc}, ""), false)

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

func TestResolveArgPathsHandlesFileURIWorkingDirAndSingleFile(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "从零设计 Coding Agent.md")
	slash := filepath.ToSlash(doc)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	fileURI := (&url.URL{Scheme: "file", Path: slash}).String()

	got := resolveArgPaths([]string{"-psn_0_12345", fileURI, "sub/note.md", "--", "-literal.md"}, dir)
	want := []string{
		doc,
		filepath.Join(dir, "sub/note.md"),
		filepath.Join(dir, "-literal.md"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("resolveArgPaths = %#v, want %#v", got, want)
	}
}

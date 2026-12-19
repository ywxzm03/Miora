package fileio

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestUntitledNamesSkipExistingFilesAndDirectories(t *testing.T) {
	dir := t.TempDir()

	p0, err := SuggestUntitledFilePath(dir)
	if err != nil || p0 != filepath.Join(dir, "Untitled.md") {
		t.Fatalf("first file = %q, err=%v", p0, err)
	}
	if err := os.WriteFile(p0, []byte("原内容"), 0o644); err != nil {
		t.Fatal(err)
	}
	p1, err := SuggestUntitledFilePath(dir)
	if err != nil || p1 != filepath.Join(dir, "Untitled 1.md") {
		t.Fatalf("second file = %q, err=%v", p1, err)
	}
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("suggested file already exists: %v", err)
	}
	if _, err := CreateWorkspaceFile(dir, filepath.Base(p0)); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("creating an existing name = %v, want fs.ErrExist", err)
	}
	if path, err := CreateWorkspaceFile(dir, "Untitled 1"); err != nil || path != p1 {
		t.Fatalf("create file = %q, err=%v", path, err)
	}
	p2, err := SuggestUntitledFilePath(dir)
	if err != nil || p2 != filepath.Join(dir, "Untitled 2.md") {
		t.Fatalf("third file = %q, err=%v", p2, err)
	}
	if data, err := os.ReadFile(p0); err != nil || string(data) != "原内容" {
		t.Fatalf("existing content changed: %q, %v", data, err)
	}

	d0, err := CreateUntitledDirectory(dir)
	if err != nil || d0 != filepath.Join(dir, "Untitled") {
		t.Fatalf("first folder = %q, err=%v", d0, err)
	}
	d1, err := CreateUntitledDirectory(dir)
	if err != nil || d1 != filepath.Join(dir, "Untitled 1") {
		t.Fatalf("second folder = %q, err=%v", d1, err)
	}
	if info, err := os.Stat(d1); err != nil || !info.IsDir() {
		t.Fatalf("new directory missing: %v", err)
	}
}

func TestRenameAndDeleteWorkspaceItem(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "alpha.md")
	second := filepath.Join(dir, "beta.md")
	if err := os.WriteFile(first, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	// Refuse overwriting an existing sibling or escaping the directory.
	if _, err := RenameWorkspaceItem(first, "beta.md", false); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected fs.ErrExist when renaming onto sibling, got %v", err)
	}
	if _, err := RenameWorkspaceItem(first, "../escape.md", false); !errors.Is(err, ErrInvalidEntryName) {
		t.Fatalf("expected ErrInvalidEntryName, got %v", err)
	}
	// Auto-append .md for file rename without extension.
	renamed, err := RenameWorkspaceItem(first, "gamma", false)
	if err != nil || renamed != filepath.Join(dir, "gamma.md") {
		t.Fatalf("renamed = %q, err=%v", renamed, err)
	}
	if err := DeleteWorkspaceItem(renamed, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file still exists: %v", err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("sibling file unexpectedly affected: %v", err)
	}

	sub := filepath.Join(dir, "docs")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "child.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	renamedDir, err := RenameWorkspaceItem(sub, "notes", true)
	if err != nil || renamedDir != filepath.Join(dir, "notes") {
		t.Fatalf("renamedDir = %q, err=%v", renamedDir, err)
	}
	if err := DeleteWorkspaceItem(renamedDir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamedDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted dir still exists: %v", err)
	}
}

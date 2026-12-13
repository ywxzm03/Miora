package fileio

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSaveAtomicPreservesCRLFAndMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "note.md")
	initial := []byte("# Title\r\nline1\r\n")
	if err := os.WriteFile(target, initial, 0o640); err != nil {
		t.Fatal(err)
	}

	updated := []byte("# Title\r\nline1\r\nline2\nline3\r\n")
	stamp, err := SaveAtomic(target, bytes.NewReader(updated))
	if err != nil {
		t.Fatalf("SaveAtomic failed: %v", err)
	}
	if stamp.Size != int64(len(updated)) {
		t.Fatalf("stamp size = %d, want %d", stamp.Size, len(updated))
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, updated) {
		t.Fatalf("saved bytes = %q, want %q", got, updated)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatalf("mode = %o, want 0640", info.Mode().Perm())
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("leftover files in dir: %d", len(entries))
	}
}

func TestReadFileCanonicalizesRejectsBinaryAndDetectsReadOnly(t *testing.T) {
	dir := t.TempDir()
	realPath := filepath.Join(dir, "chapter.md")
	if err := os.WriteFile(realPath, []byte("# Hello\n"), 0o444); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(dir, "alias.md")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(realPath, linkPath); err != nil {
			t.Fatal(err)
		}
	} else {
		linkPath = realPath
	}

	res, err := ReadFile(linkPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	wantCanon, err := CanonicalPath(realPath)
	if err != nil {
		t.Fatal(err)
	}
	if res.CanonicalPath != wantCanon {
		t.Fatalf("CanonicalPath = %q, want %q", res.CanonicalPath, wantCanon)
	}
	if !res.ReadOnly {
		t.Fatalf("expected ReadOnly=true for 0444 file")
	}

	binPath := filepath.Join(dir, "bad.md")
	if err := os.WriteFile(binPath, []byte("abc\x00def"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = ReadFile(binPath)
	if !errors.Is(err, ErrBinaryFile) {
		t.Fatalf("expected ErrBinaryFile, got %v", err)
	}
}

func TestScanBoundedIgnoresAndCaps(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("a.md")
	mustWrite("sub/b.markdown")
	mustWrite("sub/ignore.txt")
	mustWrite(".git/HEAD.md")
	mustWrite(".hidden/secret.md")
	mustWrite("node_modules/pkg/readme.md")

	if runtime.GOOS != "windows" {
		// Directory symlink loop must be skipped cleanly without infinite recursion.
		if err := os.Symlink(dir, filepath.Join(dir, "sub", "loop")); err != nil {
			t.Fatal(err)
		}
	}

	opts := DefaultScanOptions()
	res, err := ScanBounded(dir, opts)
	if err != nil {
		t.Fatalf("ScanBounded failed: %v", err)
	}
	if res.Truncated {
		t.Fatalf("unexpected Truncated=true")
	}
	var names []string
	for _, e := range res.Entries {
		names = append(names, e.Name)
	}
	if len(names) != 2 || names[0] != "a.md" || names[1] != "b.markdown" {
		t.Fatalf("got entries %v, want [a.md b.markdown]", names)
	}
	if len(res.Directories) != 1 || res.Directories[0].Name != "sub" {
		t.Fatalf("got directories %+v, want [sub]", res.Directories)
	}

	opts.MaxEntries = 1
	capped, err := ScanBounded(dir, opts)
	if err != nil {
		t.Fatalf("ScanBounded capped failed: %v", err)
	}
	if !capped.Truncated || len(capped.Entries) != 1 {
		t.Fatalf("capped = (truncated=%v, len=%d), want (true, 1)", capped.Truncated, len(capped.Entries))
	}
}

func TestRecentFileStoreRoundTrip(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "nested", "recent.json")
	store := NewRecentFileStore(storePath)

	got, err := store.Load()
	if err != nil || len(got) != 0 {
		t.Fatalf("missing store Load() = (%v, %v), want (empty, nil)", got, err)
	}

	want := []string{"/tmp/csapp", "/tmp/notes"}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, err = store.Load()
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Load() = (%v, %v), want %v", got, err, want)
	}
}

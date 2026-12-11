package fileio

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrBinaryFile indicates a file containing NUL bytes that should not be opened as Markdown.
var ErrBinaryFile = errors.New("file contains binary data")

// FileStamp 表示文件在磁盘上的版本指纹，用于外部变更与保存前冲突复核。
type FileStamp struct {
	Size    int64
	ModTime time.Time
	Mode    fs.FileMode
}

// Same reports whether two stamps have matching size and modification time.
func (s FileStamp) Same(other FileStamp) bool {
	return s.Size == other.Size && s.ModTime.Equal(other.ModTime)
}

// ReadResult 表示一次完整读取磁盘文件的结果。
type ReadResult struct {
	CanonicalPath string
	Content       []byte
	Stamp         FileStamp
	ReadOnly      bool
}

// DirEntry 表示单层目录读取或扫描得到的文件系统条目。
type DirEntry struct {
	Path  string
	Name  string
	IsDir bool
}

// ScanOptions 控制后台工作区有界扫描的过滤与预算。
type ScanOptions struct {
	MaxEntries   int
	MarkdownExts []string
	IgnoreNames  []string
	SkipHidden   bool
}

// ScanResult 表示一次后台有界扫描的产出。
type ScanResult struct {
	RootPath  string
	Entries   []DirEntry
	Truncated bool
}

// DefaultScanOptions returns the default bounded scan configuration for MDX workspaces.
func DefaultScanOptions() ScanOptions {
	return ScanOptions{
		MaxEntries:   20000,
		MarkdownExts: []string{".md", ".markdown"},
		IgnoreNames:  []string{".git", "node_modules"},
		SkipHidden:   true,
	}
}

// CanonicalPath resolves a path into a clean absolute path, following symlinks when the path exists.
func CanonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return filepath.Clean(abs), nil
		}
		return "", err
	}
	return filepath.Clean(resolved), nil
}

// StatFile returns the disk stamp for path.
func StatFile(path string) (FileStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileStamp{}, err
	}
	return FileStamp{
		Size:    info.Size(),
		ModTime: info.ModTime(),
		Mode:    info.Mode().Perm(),
	}, nil
}

// ReadFile reads a UTF-8 Markdown file from disk without holding the file descriptor open.
func ReadFile(path string) (ReadResult, error) {
	canon, err := CanonicalPath(path)
	if err != nil {
		return ReadResult{}, err
	}
	info, err := os.Stat(canon)
	if err != nil {
		return ReadResult{}, err
	}
	data, err := os.ReadFile(canon)
	if err != nil {
		return ReadResult{}, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return ReadResult{}, ErrBinaryFile
	}
	perm := info.Mode().Perm()
	return ReadResult{
		CanonicalPath: canon,
		Content:       data,
		Stamp: FileStamp{
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Mode:    perm,
		},
		ReadOnly: perm&0o222 == 0,
	}, nil
}

// SaveAtomic writes r to a sibling temporary file, syncs it, and replaces target via os.Root.Rename.
func SaveAtomic(path string, r io.Reader) (FileStamp, error) {
	target, err := CanonicalPath(path)
	if err != nil {
		return FileStamp{}, err
	}

	perm := fs.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		perm = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return FileStamp{}, err
	}

	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".mdx-save-*")
	if err != nil {
		return FileStamp{}, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		return FileStamp{}, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return FileStamp{}, err
	}
	if err := tmp.Close(); err != nil {
		return FileStamp{}, err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return FileStamp{}, err
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return FileStamp{}, err
	}
	defer root.Close()

	if err := root.Rename(filepath.Base(tmpPath), filepath.Base(target)); err != nil {
		return FileStamp{}, err
	}
	cleanup = false

	return StatFile(target)
}

// ReadDir reads immediate child directories and Markdown files of dir, sorted directories-first.
func ReadDir(dir string, opts ScanOptions) ([]DirEntry, error) {
	canonDir, err := CanonicalPath(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(canonDir)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, 0, len(entries))
	for _, de := range entries {
		name := de.Name()
		if shouldSkipName(name, opts) {
			continue
		}
		if de.Type()&fs.ModeSymlink != 0 {
			// Skip directory symlinks to prevent traversal cycles; allow file symlinks matching Markdown extensions.
			info, err := os.Stat(filepath.Join(canonDir, name))
			if err != nil || info.IsDir() {
				continue
			}
			if !hasMarkdownExt(name, opts.MarkdownExts) {
				continue
			}
			out = append(out, DirEntry{
				Path:  filepath.Join(canonDir, name),
				Name:  name,
				IsDir: false,
			})
			continue
		}
		isDir := de.IsDir()
		if !isDir && !hasMarkdownExt(name, opts.MarkdownExts) {
			continue
		}
		out = append(out, DirEntry{
			Path:  filepath.Join(canonDir, name),
			Name:  name,
			IsDir: isDir,
		})
	}
	sortDirEntries(out)
	return out, nil
}

// ScanBounded walks rootDir up to opts.MaxEntries Markdown files without following directory symlinks.
func ScanBounded(rootDir string, opts ScanOptions) (ScanResult, error) {
	canonRoot, err := CanonicalPath(rootDir)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{RootPath: canonRoot}
	var visited int
	var walk func(dir string) error
	walk = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if dir == canonRoot {
				return err
			}
			return nil
		}
		var dirs []string
		for _, de := range entries {
			name := de.Name()
			if shouldSkipName(name, opts) {
				continue
			}
			full := filepath.Join(dir, name)
			if de.Type()&fs.ModeSymlink != 0 {
				info, err := os.Stat(full)
				if err != nil || info.IsDir() {
					continue
				}
				if !hasMarkdownExt(name, opts.MarkdownExts) {
					continue
				}
				if opts.MaxEntries > 0 && visited >= opts.MaxEntries {
					res.Truncated = true
					return nil
				}
				visited++
				res.Entries = append(res.Entries, DirEntry{
					Path:  full,
					Name:  name,
					IsDir: false,
				})
				continue
			}
			if de.IsDir() {
				dirs = append(dirs, full)
				continue
			}
			if !hasMarkdownExt(name, opts.MarkdownExts) {
				continue
			}
			if opts.MaxEntries > 0 && visited >= opts.MaxEntries {
				res.Truncated = true
				return nil
			}
			visited++
			res.Entries = append(res.Entries, DirEntry{
				Path:  full,
				Name:  name,
				IsDir: false,
			})
		}
		slices.Sort(dirs)
		for _, sub := range dirs {
			if res.Truncated {
				return nil
			}
			if err := walk(sub); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(canonRoot); err != nil {
		return ScanResult{}, err
	}
	slices.SortFunc(res.Entries, func(a, b DirEntry) int {
		if c := strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path)); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return res, nil
}

func shouldSkipName(name string, opts ScanOptions) bool {
	if opts.SkipHidden && strings.HasPrefix(name, ".") {
		return true
	}
	return slices.Contains(opts.IgnoreNames, name)
}

func hasMarkdownExt(name string, exts []string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(exts, ext)
}

func sortDirEntries(entries []DirEntry) {
	slices.SortFunc(entries, func(a, b DirEntry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
}

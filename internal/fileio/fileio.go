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
}

// Same reports whether two stamps have matching size and modification time.
func (s FileStamp) Same(other FileStamp) bool {
	return s.Size == other.Size && s.ModTime.Equal(other.ModTime)
}

type ReadResult struct {
	CanonicalPath string
	Content       []byte
	Stamp         FileStamp
	ReadOnly      bool
}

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

type ScanResult struct {
	RootPath    string
	Entries     []DirEntry
	Directories []DirEntry // 扫描到的可见子目录
	Truncated   bool
}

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

func StatFile(path string) (FileStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileStamp{}, err
	}
	return FileStamp{
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}, nil
}

// ReadFile reads a UTF-8 Markdown file from disk without holding the file descriptor open.
func ReadFile(path string) (ReadResult, error) {
	canon, err := CanonicalPath(path)
	if err != nil {
		return ReadResult{}, err
	}
	f, err := os.Open(canon)
	if err != nil {
		return ReadResult{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return ReadResult{}, err
	}
	var data []byte
	if size := info.Size(); size >= 0 && size <= 512<<20 {
		// 按文件实际大小预分配，避免 io.ReadAll 多次倍增扩容
		buf := make([]byte, size+1)
		n, rerr := io.ReadFull(f, buf)
		if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
			return ReadResult{}, rerr
		}
		if int64(n) == size+1 {
			tail, terr := io.ReadAll(f)
			if terr != nil {
				return ReadResult{}, terr
			}
			data = append(buf, tail...)
		} else {
			data = buf[:n]
		}
	} else {
		data, err = io.ReadAll(f)
		if err != nil {
			return ReadResult{}, err
		}
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return ReadResult{}, ErrBinaryFile
	}
	return ReadResult{
		CanonicalPath: canon,
		Content:       data,
		Stamp: FileStamp{
			Size:    info.Size(),
			ModTime: info.ModTime(),
		},
		ReadOnly: info.Mode().Perm()&0o222 == 0,
	}, nil
}

// SaveAtomic writes r to a sibling temporary file, syncs it, and replaces target via os.Root.Rename.
func SaveAtomic(path string, r io.Reader) (FileStamp, error) {
	return SaveAtomicWriter(path, func(w io.Writer) (int64, error) {
		return io.Copy(w, r)
	})
}

// SaveAtomicWriter 流式写入同目录临时文件并原子替换目标路径，避免大文档保存时整篇拷贝到内存
func SaveAtomicWriter(path string, write func(io.Writer) (int64, error)) (FileStamp, error) {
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

	if _, err := write(tmp); err != nil {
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
		if entry, ok := classifyDirEntry(canonDir, de, opts); ok {
			out = append(out, entry)
		}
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
	rootEntries, err := os.ReadDir(canonRoot)
	if err != nil {
		return ScanResult{}, err
	}

	res := ScanResult{RootPath: canonRoot}
	var visited int
	var walk func(dir string, entries []fs.DirEntry)
	walk = func(dir string, entries []fs.DirEntry) {
		var dirs []string
		for _, de := range entries {
			entry, ok := classifyDirEntry(dir, de, opts)
			if !ok {
				continue
			}
			if entry.IsDir {
				dirs = append(dirs, entry.Path)
				res.Directories = append(res.Directories, entry)
				continue
			}
			if opts.MaxEntries > 0 && visited >= opts.MaxEntries {
				res.Truncated = true
				return
			}
			visited++
			res.Entries = append(res.Entries, entry)
		}
		slices.Sort(dirs)
		for _, sub := range dirs {
			if res.Truncated {
				return
			}
			subEntries, err := os.ReadDir(sub)
			if err != nil {
				continue
			}
			walk(sub, subEntries)
		}
	}
	walk(canonRoot, rootEntries)

	slices.SortFunc(res.Entries, func(a, b DirEntry) int {
		if c := strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path)); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return res, nil
}

// classifyDirEntry filters hidden/ignored entries, skips directory symlinks to avoid cycles,
// and keeps regular directories plus Markdown files (including file symlinks).
func classifyDirEntry(dir string, de fs.DirEntry, opts ScanOptions) (DirEntry, bool) {
	name := de.Name()
	if shouldSkipName(name, opts) {
		return DirEntry{}, false
	}
	full := filepath.Join(dir, name)
	if de.Type()&fs.ModeSymlink != 0 {
		info, err := os.Stat(full)
		if err != nil || info.IsDir() || !hasMarkdownExt(name, opts.MarkdownExts) {
			return DirEntry{}, false
		}
		return DirEntry{Path: full, Name: name, IsDir: false}, true
	}
	isDir := de.IsDir()
	if !isDir && !hasMarkdownExt(name, opts.MarkdownExts) {
		return DirEntry{}, false
	}
	return DirEntry{Path: full, Name: name, IsDir: isDir}, true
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

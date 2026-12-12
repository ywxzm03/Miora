package fileio

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidEntryName indicates that the name is not a single child entry.
var ErrInvalidEntryName = errors.New("invalid workspace entry name")

func normalizeEntryName(name string, directory bool) (string, error) {
	name = strings.TrimSpace(name)
	if name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) {
		return "", ErrInvalidEntryName
	}
	if !directory && !hasMarkdownExt(name, DefaultScanOptions().MarkdownExts) {
		name += ".md"
	}
	return name, nil
}

// CreateUntitledItem 在指定目录中新建默认命名的文件或文件夹，重名时递增编号
func CreateUntitledItem(dir string, directory bool) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	for i := 0; ; i++ {
		name := untitledEntryName(i, directory)
		if directory {
			err = root.Mkdir(name, 0o755)
		} else {
			var f *os.File
			f, err = root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err == nil {
				err = f.Close()
			}
		}
		if err == nil {
			return filepath.Join(dir, name), nil
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return "", err
	}
}

func untitledEntryName(index int, directory bool) string {
	base := "Untitled"
	if index > 0 {
		base = fmt.Sprintf("Untitled %d", index)
	}
	if directory {
		return base
	}
	return base + ".md"
}

// RenameWorkspaceItem 在原父目录内重命名文件或文件夹，禁止覆盖已有同名项目
func RenameWorkspaceItem(oldPath, newName string, directory bool) (string, error) {
	newName, err := normalizeEntryName(newName, directory)
	if err != nil {
		return "", err
	}
	oldInfo, err := os.Lstat(oldPath)
	if err != nil {
		return "", err
	}
	if filepath.Base(oldPath) == newName {
		return oldPath, nil
	}

	newPath := filepath.Join(filepath.Dir(oldPath), newName)
	if existing, statErr := os.Lstat(newPath); statErr == nil {
		if !os.SameFile(oldInfo, existing) {
			return "", fs.ErrExist
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}

	if err := os.Rename(oldPath, newPath); err != nil {
		return "", err
	}
	return newPath, nil
}

// DeleteWorkspaceItem 删除指定文件或文件夹（文件夹递归删除）
func DeleteWorkspaceItem(path string, directory bool) error {
	if directory {
		return os.RemoveAll(path)
	}
	return os.Remove(path)
}

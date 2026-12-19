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

// CreateUntitledDirectory 新建默认命名的文件夹，重名时递增编号
func CreateUntitledDirectory(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	for i := 0; ; i++ {
		name := untitledEntryName(i, true)
		err = root.Mkdir(name, 0o755)
		if err == nil {
			return filepath.Join(dir, name), nil
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return "", err
	}
}

// SuggestUntitledFilePath 查找尚未占用的默认文件名，不创建文件
func SuggestUntitledFilePath(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	for i := 0; ; i++ {
		name := untitledEntryName(i, false)
		_, err := root.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(dir, name), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// CreateWorkspaceFile 使用确认后的名称创建 Markdown 文件，禁止覆盖已有文件
func CreateWorkspaceFile(dir, name string) (string, error) {
	name, err := normalizeEntryName(name, false)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := createEmptyFile(root, name); err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func createEmptyFile(root *os.Root, name string) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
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

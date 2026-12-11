package fileio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidEntryName indicates that the name is not a single child entry.
var ErrInvalidEntryName = errors.New("invalid workspace entry name")

// CreateWorkspaceItem 在指定目录中新建一个直接子项，已有文件或目录保持原样
func CreateWorkspaceItem(dir, name string, directory bool) (string, error) {
	name = strings.TrimSpace(name)
	if name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) {
		return "", ErrInvalidEntryName
	}
	if !directory && !hasMarkdownExt(name, DefaultScanOptions().MarkdownExts) {
		name += ".md"
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	if directory {
		err = root.Mkdir(name, 0o755)
	} else {
		var f *os.File
		f, err = root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

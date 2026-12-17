package ui

import (
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/l10n"
)

// pasteImage turns a clipboard PNG into an image block instead of letting
// the editor paste nothing.
func (l *liveReader) pasteImage(ev editor.InputEvent) bool {
	if l.st.ReadOnly {
		return false
	}
	paste := ev.Kind == editor.InputCommand && ev.Text == "paste" ||
		ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyV && ev.Mods == ui.Cmd
	if !paste {
		return false
	}
	sel := l.st.Selection()
	if l.cellAt(sel.Head).end != 0 || l.inCode(sel.Head) {
		return false
	}
	c := ui.Current()
	data := c.Clipboard().Data(transfer.PNG)
	if _, ok := data.Preferred(transfer.PNG); ok {
		encoded, err := data.Read(transfer.PNG)
		if err == nil && len(encoded) > 0 {
			return l.insertPastedImage(encoded, ".png")
		}
	}
	// 从 Finder 复制的图片文件只在文件列表里，没有 PNG 数据
	files, err := c.Clipboard().Data(transfer.FileList).Files()
	if err != nil {
		return false
	}
	var images []string
	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file))
		if !pastedImageExt(ext) {
			continue
		}
		encoded, err := os.ReadFile(file)
		if err != nil || len(encoded) == 0 {
			continue
		}
		src, err := l.writePastedImage(encoded, ext)
		if err != nil {
			continue
		}
		images = append(images, pastedImageHTML(src))
	}
	if len(images) == 0 {
		return false
	}
	text := strings.Join(images, "\n\n")
	l.insertPastedImageBlock(text)
	c.Toast(l10n.T("已粘贴图片"))
	return true
}

func (l *liveReader) insertPastedImage(encoded []byte, ext string) bool {
	c := ui.Current()
	src, err := l.writePastedImage(encoded, ext)
	if err != nil {
		c.Toast(l10n.T("无法保存粘贴的图片"))
		return true
	}
	l.insertPastedImageBlock(pastedImageHTML(src))
	c.Toast(l10n.T("已粘贴图片"))
	return true
}

func (l *liveReader) insertPastedImageBlock(text string) {
	sel := l.st.Selection()
	if sel.Anchor == sel.Head {
		l.insertLiveBlock(text, len(text), true)
		return
	}
	snap := l.st.Buffer.Snapshot()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	before, after := snap.Slice(max(0, start-2), start), snap.Slice(end, min(snap.Len(), end+2))
	var prefix, suffix string
	if before != "" {
		prefix = strings.Repeat("\n", 2-len(before)+len(strings.TrimRight(before, "\n")))
	}
	if after != "" {
		suffix = strings.Repeat("\n", 2-len(after)+len(strings.TrimLeft(after, "\n")))
	}
	l.insertLiveBlock(prefix+text+suffix, len(prefix)+len(text), true)
}

func pastedImageHTML(src string) string {
	return `<img src="` + html.EscapeString(src) + `" alt="图片">`
}

func pastedImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic":
		return true
	}
	return false
}

func (l *liveReader) writePastedImage(encoded []byte, ext string) (string, error) {
	if ext == "" {
		ext = ".png"
	}
	name := "pasted-" + time.Now().Format("20060102-150405") + ext
	if l.ctx.baseDir != "" {
		dir := filepath.Join(l.ctx.baseDir, "assets")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		path, err := uniquePastedPath(dir, name)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(path, encoded, 0o644); err != nil {
			return "", err
		}
		return filepath.ToSlash(filepath.Join("assets", filepath.Base(path))), nil
	}
	dir := filepath.Join(os.TempDir(), "mdx-pasted")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path, err := uniquePastedPath(dir, name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		return "", err
	}
	return filepath.ToSlash(path), nil
}

func uniquePastedPath(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	base := name[:len(name)-len(ext)]
	for index := 0; ; index++ {
		current := name
		if index > 0 {
			current = base + "-" + strconv.Itoa(index) + ext
		}
		path := filepath.Join(dir, current)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		return path, nil
	}
}

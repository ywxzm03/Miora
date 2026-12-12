package app

import (
	"bytes"
	"errors"

	"github.com/egoist/mygo/ui/editor"
)

var errDifferentText = errors.New("document differs from saved text")

// matches 比较实盘字节，保留混合行尾，无需重新拼接整篇文档
func (d savedDocument) matches(snap editor.Snapshot) bool {
	if snap.Len() != d.textLen {
		return false
	}
	remaining := savedTextComparison(d.bytes)
	_, err := snap.WriteTo(&remaining)
	return err == nil && len(remaining) == 0
}

type savedTextComparison []byte

func (c *savedTextComparison) Write(p []byte) (int, error) {
	if !bytes.HasPrefix(*c, p) {
		return 0, errDifferentText
	}
	*c = (*c)[len(p):]
	return len(p), nil
}

func (c *savedTextComparison) WriteString(s string) (int, error) {
	if len(*c) < len(s) || string((*c)[:len(s)]) != s {
		return 0, errDifferentText
	}
	*c = (*c)[len(s):]
	return len(s), nil
}

func snapshotBytes(snap editor.Snapshot) []byte {
	var buf bytes.Buffer
	buf.Grow(snap.Len())
	_, _ = snap.WriteTo(&buf)
	return buf.Bytes()
}

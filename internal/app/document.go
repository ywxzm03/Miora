package app

import (
	"bytes"
	"crypto/sha256"
	"hash"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/fileio"
)

func newSavedDocument(content []byte, textLen int, stamp fileio.FileStamp) savedDocument {
	return savedDocument{
		hash:    sha256.Sum256(content),
		diskLen: len(content),
		textLen: textLen,
		stamp:   stamp,
	}
}

type hashStringWriter struct {
	h   hash.Hash
	buf [1024]byte
}

func (w *hashStringWriter) Write(p []byte) (int, error) {
	return w.h.Write(p)
}

func (w *hashStringWriter) WriteString(s string) (int, error) {
	total := len(s)
	for len(s) > 0 {
		n := copy(w.buf[:], s)
		_, _ = w.h.Write(w.buf[:n])
		s = s[n:]
	}
	return total, nil
}

// matches 流式校验快照原始行尾字节的摘要，无需常驻整份磁盘字节副本且零堆分配
func (d savedDocument) matches(snap editor.Snapshot) bool {
	if snap.Len() != d.textLen {
		return false
	}
	w := hashStringWriter{h: sha256.New()}
	n, err := snap.WriteTo(&w)
	if err != nil || n != int64(d.diskLen) {
		return false
	}
	var sum [sha256.Size]byte
	w.h.Sum(sum[:0])
	return sum == d.hash
}

func (d savedDocument) matchesBytes(content []byte) bool {
	return len(content) == d.diskLen && sha256.Sum256(content) == d.hash
}

func snapshotBytes(snap editor.Snapshot) []byte {
	var buf bytes.Buffer
	buf.Grow(snap.Len())
	_, _ = snap.WriteTo(&buf)
	return buf.Bytes()
}

package markdown

import (
	"slices"
	"sort"
	"strings"
)

// SourceIndex 缓存源码行起点，用于频繁的字节偏移到源码行映射
type SourceIndex struct {
	src        string
	lineStarts []int
}

func NewSourceIndex(src string) *SourceIndex {
	return &SourceIndex{src: src}
}

// Reset 切换源码，复用行索引的存储空间
func (idx *SourceIndex) Reset(src string) {
	idx.src = src
	idx.lineStarts = idx.lineStarts[:0]
}

func (idx *SourceIndex) indexLines() {
	if len(idx.lineStarts) != 0 {
		return
	}
	idx.lineStarts = slices.Grow(idx.lineStarts[:0], strings.Count(idx.src, "\n")+1)
	idx.lineStarts = append(idx.lineStarts, 0)
	for off, rest := 0, idx.src; ; {
		n := strings.IndexByte(rest, '\n')
		if n < 0 {
			break
		}
		off += n + 1
		idx.lineStarts = append(idx.lineStarts, off)
		rest = rest[n+1:]
	}
}

// LineAt 返回字节偏移所在的 1-based 行号
func (idx *SourceIndex) LineAt(off int) int {
	idx.indexLines()
	return sort.Search(len(idx.lineStarts), func(i int) bool {
		return idx.lineStarts[i] > off
	})
}

// LineOf 返回字节偏移所在的 0-based 行号
func (idx *SourceIndex) LineOf(off int) int { return idx.LineAt(off) - 1 }

// Lines 依次遍历源码行，保留文末换行之后的空行
func (idx *SourceIndex) Lines(yield func(int, string) bool) {
	idx.indexLines()
	for line, start := range idx.lineStarts {
		end := len(idx.src)
		if line+1 < len(idx.lineStarts) {
			end = idx.lineStarts[line+1] - 1
		}
		if !yield(line, idx.src[start:end]) {
			return
		}
	}
}

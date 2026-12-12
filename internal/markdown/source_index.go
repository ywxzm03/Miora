package markdown

import "sort"

// SourceIndex 缓存源码行起点，用于频繁的字节偏移到源码行映射
type SourceIndex struct {
	src        string
	lineStarts []int
}

func NewSourceIndex(src string) *SourceIndex {
	return &SourceIndex{src: src}
}

// LineAt 返回字节偏移所在的 1-based 行号
func (idx *SourceIndex) LineAt(off int) int {
	if idx == nil {
		return 1
	}
	if off < 0 {
		off = 0
	} else if off > len(idx.src) {
		off = len(idx.src)
	}
	if idx.lineStarts == nil {
		idx.lineStarts = make([]int, 1, 128)
		for i := 0; i < len(idx.src); i++ {
			if idx.src[i] == '\n' {
				idx.lineStarts = append(idx.lineStarts, i+1)
			}
		}
	}
	return sort.Search(len(idx.lineStarts), func(i int) bool {
		return idx.lineStarts[i] > off
	})
}

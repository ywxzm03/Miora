package editor

import (
	"slices"
	"sort"
	"strings"
)

// indexOffsets serves bulk decoration updates without recounting Unicode
// columns in a rope leaf for each byte offset.
func (v *view) indexOffsets(decorationCount int) {
	const minIndexedRanges = 512
	if decorationCount < minIndexedRanges || v.text.LineCount() < minIndexedRanges || len(v.lineStarts) != 0 {
		return
	}
	v.lineStarts = slices.Grow(v.lineStarts[:0], v.text.LineCount())
	v.lineStarts = append(v.lineStarts, 0)
	offset := 0
	v.text.Chunks(0, v.text.Len(), func(chunk string) bool {
		for {
			n := strings.IndexByte(chunk, '\n')
			if n < 0 {
				break
			}
			offset += n + 1
			v.lineStarts = append(v.lineStarts, offset)
			chunk = chunk[n+1:]
		}
		offset += len(chunk)
		return true
	})
}

func (v *view) offsetLine(offset int) int {
	starts := v.lineStarts
	if len(starts) == 0 {
		return v.text.LineOf(offset)
	}
	next := sort.Search(len(starts), func(i int) bool { return starts[i] > offset })
	return max(0, next-1)
}

func (v *view) lineOffset(line int) int {
	if starts := v.lineStarts; line >= 0 && line < len(starts) {
		return starts[line]
	}
	return v.text.LineStart(line)
}

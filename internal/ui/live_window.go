package ui

import (
	"sort"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/mdxeditor"

	markdownview "github.com/ywxzm03/Miora/internal/markdownview"
)

const (
	liveWindowThreshold = 1500 // 超过该行数的文档启用视窗投影，保持常数级编辑延迟与内存占用
	liveWindowOverscan  = 48   // 视口与光标上下预留行数
	liveWindowMargin    = 20   // 视口距视窗边界小于该值时触发重定位
	liveWindowMaxExpand = 32   // 对齐顶层块边界的最大额外扩展行数
)

// liveDocIndex 为大文档提供单遍扫描得到的全篇轻量结构索引（围栏范围、正文首末行与链接引用定义）
type liveDocIndex struct {
	lineCount       int
	fences          []liveLines
	contentLines    liveLines
	refDefs         string
	baseStylesReady bool
}

// shiftLines 在文档增删行时平移索引行号，避免大文档编辑后重新全篇扫描
func (idx *liveDocIndex) shiftLines(atLine, delta int) {
	if delta == 0 {
		return
	}
	idx.lineCount += delta
	if idx.contentLines.last >= atLine {
		idx.contentLines.last = max(idx.contentLines.first, idx.contentLines.last+delta)
	}
	for i := range idx.fences {
		if idx.fences[i].last < atLine {
			continue
		}
		if idx.fences[i].first > atLine {
			idx.fences[i].first += delta
		}
		idx.fences[i].last = max(idx.fences[i].first, idx.fences[i].last+delta)
	}
}

// buildLiveDocIndex 流式扫描整篇快照，在不复制整篇字符串与中间样式表的前提下构建索引并注册基础行样式
func buildLiveDocIndex(snap editor.Snapshot, th *markdownview.Theme, st *editor.State) liveDocIndex {
	n := snap.LineCount()
	idx := liveDocIndex{
		lineCount:    n,
		contentLines: liveLines{first: n, last: -1},
	}
	var refBuilder strings.Builder

	type pendingBlank struct {
		line int
		off  int
	}
	var (
		inFront       bool
		fenceChar     byte
		fenceLen      int
		fenceFrom     int
		inMath        bool
		mathFrom      int
		lineNum       int
		lineOff       int
		pending       []byte
		pendingBlanks []pendingBlank
	)

	blankStyle := editor.LineStyle{
		LineHeight: liveBlankLineHeight,
		Navigation: editor.LineNavigation{Skip: true},
	}

	st.SetLineStylesWithOffsetsIter(n/2+64, func(yield func(editor.LineStyle, int)) {
		flushBlanks := func() {
			for _, b := range pendingBlanks {
				ls := blankStyle
				ls.Line = b.line
				yield(ls, b.off)
			}
			pendingBlanks = pendingBlanks[:0]
		}

		processLine := func(raw string, off int) {
			line := strings.TrimSuffix(raw, "\r")
			cur := lineNum
			lineNum++

			if cur == 0 && strings.TrimSpace(line) == "---" {
				inFront = true
				idx.contentLines.first = min(idx.contentLines.first, cur)
				idx.contentLines.last = cur
				return
			}
			if inFront {
				idx.contentLines.last = cur
				if t := strings.TrimSpace(line); t == "---" || t == "..." {
					inFront = false
					idx.fences = append(idx.fences, liveLines{first: 0, last: cur})
				}
				return
			}

			if strings.TrimSpace(line) == "" {
				// 首行正文之前的空行跳过；正文之间的空行暂存，遇到下一条正文时再提交，文末空行自动丢弃
				if fenceLen == 0 && !inMath && idx.contentLines.last >= 0 {
					pendingBlanks = append(pendingBlanks, pendingBlank{line: cur, off: off})
				}
				return
			}
			if len(pendingBlanks) > 0 {
				flushBlanks()
			}
			idx.contentLines.first = min(idx.contentLines.first, cur)
			idx.contentLines.last = cur

			content := line
			if line[0] == '>' || line[0] == ' ' || line[0] == '\t' {
				if _, c, quoted := nestedQuoteLineContent(line); quoted {
					content = c
				}
			}
			trimmed := strings.TrimSpace(content)

			if fenceLen > 0 {
				if codeFence(content, fenceChar, fenceLen, true) {
					idx.fences = append(idx.fences, liveLines{first: fenceFrom, last: cur})
					fenceChar, fenceLen = 0, 0
				}
				return
			}
			if inMath {
				if trimmed == "$$" {
					idx.fences = append(idx.fences, liveLines{first: mathFrom, last: cur})
					inMath = false
				}
				return
			}

			if ch, fl, fenced := openingCodeFence(content); fenced {
				fenceChar, fenceLen, fenceFrom = ch, fl, cur
				return
			}
			if strings.HasPrefix(trimmed, "$$") {
				rest := strings.TrimSpace(trimmed[2:])
				if rest == "" || !strings.HasSuffix(rest, "$$") {
					inMath = true
					mathFrom = cur
				}
				return
			}

			if len(trimmed) > 0 && trimmed[0] == '#' {
				if prefix := liveHeadingPrefix(content); prefix > 0 {
					level := 0
					t := strings.TrimLeft(content, " ")
					for level < len(t) && level < 6 && t[level] == '#' {
						level++
					}
					if level > 0 {
						ls := liveHeading(th, cur, level)
						ls.Navigation.TextStart = prefix
						yield(ls, off)
						return
					}
				}
			}

			if len(trimmed) > 3 && trimmed[0] == '[' && strings.Contains(trimmed, "]:") {
				if refBuilder.Len() > 0 {
					refBuilder.WriteByte('\n')
				}
				refBuilder.WriteString(line)
			}
		}

		// 按块流式切行并直接提交基础样式与行起点，复用字节缓冲避免跨块分配
		snap.Chunks(0, snap.Len(), func(chunk string) bool {
			for len(chunk) > 0 {
				nl := strings.IndexByte(chunk, '\n')
				if nl < 0 {
					pending = append(pending, chunk...)
					break
				}
				if len(pending) > 0 {
					pending = append(pending, chunk[:nl]...)
					raw := unsafe.String(unsafe.SliceData(pending), len(pending))
					processLine(raw, lineOff)
					lineOff += len(raw) + 1
					pending = pending[:0]
				} else {
					raw := chunk[:nl]
					processLine(raw, lineOff)
					lineOff += len(raw) + 1
				}
				chunk = chunk[nl+1:]
			}
			return true
		})
		if len(pending) > 0 || lineNum < n {
			raw := ""
			if len(pending) > 0 {
				raw = unsafe.String(unsafe.SliceData(pending), len(pending))
			}
			processLine(raw, lineOff)
		}
	})

	if fenceLen > 0 {
		idx.fences = append(idx.fences, liveLines{first: fenceFrom, last: max(fenceFrom, n-1)})
	}
	if inMath {
		idx.fences = append(idx.fences, liveLines{first: mathFrom, last: max(mathFrom, n-1)})
	}
	idx.refDefs = refBuilder.String()
	return idx
}

func (idx *liveDocIndex) fenceContaining(line int) (liveLines, bool) {
	if len(idx.fences) == 0 {
		return liveLines{}, false
	}
	i := sort.Search(len(idx.fences), func(i int) bool { return idx.fences[i].last >= line })
	if i < len(idx.fences) && idx.fences[i].first <= line {
		return idx.fences[i], true
	}
	return liveLines{}, false
}

// computeLiveWindow 计算围绕视口与光标的安全块对齐投影窗口 [first, last]
func computeLiveWindow(snap editor.Snapshot, idx *liveDocIndex, focusLine, visFirst, visLast int) (int, int) {
	n := snap.LineCount()
	if n <= 0 {
		return 0, 0
	}
	focusLine = max(0, min(focusLine, n-1))
	lo, hi := focusLine, focusLine
	if visFirst >= 0 && visLast >= visFirst && visFirst < n {
		vf := max(0, min(visFirst, n-1))
		vl := max(0, min(visLast, n-1))
		// 仅当视口与光标相距不太远时联合覆盖，否则以视口为主并确保不至于拉出整篇文档
		if absInt(vf-focusLine) <= liveWindowOverscan*3 {
			lo = min(lo, vf)
			hi = max(hi, vl)
		} else {
			lo, hi = vf, vl
		}
	}

	first := max(0, lo-liveWindowOverscan)
	last := min(n-1, hi+liveWindowOverscan)

	if f, ok := idx.fenceContaining(first); ok {
		first = max(0, f.first-1)
	}
	if f, ok := idx.fenceContaining(last); ok {
		last = min(n-1, f.last+1)
	}

	// 向上对齐到非围栏空行，避免切开段落、列表、引用或表格
	for step := 0; first > 0 && step < liveWindowMaxExpand; step++ {
		if _, inFence := idx.fenceContaining(first); !inFence && strings.TrimSpace(snap.Line(first)) == "" {
			break
		}
		first--
		if f, ok := idx.fenceContaining(first); ok {
			first = max(0, f.first-1)
		}
	}
	// 向下对齐到非围栏空行
	for step := 0; last < n-1 && step < liveWindowMaxExpand; step++ {
		if _, inFence := idx.fenceContaining(last); !inFence && strings.TrimSpace(snap.Line(last)) == "" {
			break
		}
		last++
		if f, ok := idx.fenceContaining(last); ok {
			last = min(n-1, f.last+1)
		}
	}
	return first, last
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

package media

import (
	"bytes"
	"compress/gzip"
	"container/list"
	"context"
	_ "embed"
	"errors"
	"io"
	"math"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	untiesvg "github.com/caelyreth/untie/encode/svg"
)

//go:embed assets/STIXTwoMath.otf.gz
var stixTwoMathOTFGz []byte

const (
	mathBoxCacheLimit  = 256
	mathCJKIdleRelease = 60 * time.Millisecond
)

func stixTwoMathBytes() ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(stixTwoMathOTFGz))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

type mathBoxKey struct {
	tex         string
	displayMode bool
	fontSize    uint32
}

type mathBoxEntry struct {
	key mathBoxKey
	box *display.Box
	el  *list.Element
}

// MathRenderer 用内嵌 STIX 字体渲染 TeX 公式，仅在遇到非 STIX 字符时按需加载轻量 CJK 回退字体并在空闲后自动释放
type MathRenderer struct {
	mu             sync.Mutex
	cjkLoadMu      sync.Mutex
	mathRenderer   *untie.Renderer // 仅含内嵌 STIX 的轻量渲染器
	mathErr        error
	cjkRenderer    *untie.Renderer // 一级轻量 TrueType CJK 回退渲染器
	cjkFailed      bool
	extCJKRenderer *untie.Renderer // 二级全字符集 CJK 回退渲染器（仅一级缺字时按需加载）
	extCJKFailed   bool
	cjkTimer       *time.Timer
	cjkGen         uint64
	boxOrder       list.List
	boxCache       map[mathBoxKey]*mathBoxEntry
}

func NewMathRenderer() *MathRenderer {
	return &MathRenderer{
		boxCache: make(map[mathBoxKey]*mathBoxEntry),
	}
}

func (m *MathRenderer) ensureMathLocked() (*untie.Renderer, error) {
	if m.mathRenderer != nil || m.mathErr != nil {
		return m.mathRenderer, m.mathErr
	}
	stix, err := stixTwoMathBytes()
	if err != nil {
		m.mathErr = err
		return nil, err
	}
	fonts, err := untie.LoadFontSet(untie.FontSetConfig{
		Math: untie.FontFace{
			ID:    "mdx-stix-two-math",
			Bytes: stix,
		},
	})
	if err != nil {
		m.mathErr = err
		return nil, err
	}
	m.mathRenderer, m.mathErr = untie.NewRenderer(fonts, untie.RendererOptions{
		DefaultStyle: untie.Style{Size: 16},
		CacheEntries: 128,
	})
	return m.mathRenderer, m.mathErr
}

func (m *MathRenderer) cjkSlotLocked(extended bool) (**untie.Renderer, *bool) {
	if extended {
		return &m.extCJKRenderer, &m.extCJKFailed
	}
	return &m.cjkRenderer, &m.cjkFailed
}

func (m *MathRenderer) acquireCJKRenderer(extended bool) *untie.Renderer {
	m.mu.Lock()
	slot, failed := m.cjkSlotLocked(extended)
	if *slot != nil {
		r := *slot
		m.bumpCJKIdleLocked()
		m.mu.Unlock()
		return r
	}
	if *failed {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	// 串行化单次 CJK 字体加载，避免多公式并发触发重复读取与解析
	m.cjkLoadMu.Lock()
	defer m.cjkLoadMu.Unlock()

	m.mu.Lock()
	slot, failed = m.cjkSlotLocked(extended)
	if *slot != nil {
		r := *slot
		m.bumpCJKIdleLocked()
		m.mu.Unlock()
		return r
	}
	if *failed {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	cands := systemCJKFontCandidates()
	if extended {
		cands = systemCJKExtendedCandidates()
	}
	r := loadCJKMathRenderer(cands)

	m.mu.Lock()
	defer m.mu.Unlock()
	slot, failed = m.cjkSlotLocked(extended)
	if r == nil {
		*failed = true
		return nil
	}
	*slot = r
	m.bumpCJKIdleLocked()
	return r
}

func (m *MathRenderer) bumpCJKIdleLocked() {
	m.cjkGen++
	gen := m.cjkGen
	if m.cjkTimer != nil {
		m.cjkTimer.Stop()
	}
	m.cjkTimer = time.AfterFunc(mathCJKIdleRelease, func() {
		m.mu.Lock()
		released := false
		if m.cjkGen == gen && (m.cjkRenderer != nil || m.extCJKRenderer != nil) {
			m.cjkRenderer = nil
			m.extCJKRenderer = nil
			m.cjkTimer = nil
			released = true
		}
		m.mu.Unlock()
		if released {
			debug.FreeOSMemory()
		}
	})
}

func loadCJKMathRenderer(candidates []systemFontCandidate) *untie.Renderer {
	if len(candidates) == 0 {
		return nil
	}
	stix, err := stixTwoMathBytes()
	if err != nil {
		return nil
	}
	mathFace := untie.FontFace{
		ID:    "mdx-stix-two-math",
		Bytes: stix,
	}
	for _, cand := range candidates {
		data, err := readStandaloneFontFace(cand.path, cand.index)
		if err != nil || len(data) == 0 {
			continue
		}
		fonts, err := untie.LoadFontSet(untie.FontSetConfig{
			Math: mathFace,
			Fallbacks: []untie.FontFace{{
				ID:    cand.id,
				Bytes: data,
			}},
		})
		if err != nil {
			continue
		}
		r, err := untie.NewRenderer(fonts, untie.RendererOptions{
			DefaultStyle: untie.Style{Size: 16},
			CacheEntries: 128,
		})
		if err == nil {
			return r
		}
	}
	return nil
}

func needsCJKFallback(tex string) bool {
	for _, r := range tex {
		if r > unicode.MaxASCII && !unicode.Is(unicode.Greek, r) {
			return true
		}
	}
	return false
}

func (m *MathRenderer) getCachedBox(key mathBoxKey) (*display.Box, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.boxCache[key]; e != nil {
		m.boxOrder.MoveToFront(e.el)
		return e.box, true
	}
	return nil, false
}

func (m *MathRenderer) putCachedBox(key mathBoxKey, box *display.Box) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.boxCache[key]; e != nil {
		e.box = box
		m.boxOrder.MoveToFront(e.el)
		return
	}
	e := &mathBoxEntry{key: key, box: box}
	e.el = m.boxOrder.PushFront(e)
	m.boxCache[key] = e
	for len(m.boxCache) > mathBoxCacheLimit {
		oldest := m.boxOrder.Back()
		if oldest == nil {
			break
		}
		ev := oldest.Value.(*mathBoxEntry)
		m.boxOrder.Remove(oldest)
		delete(m.boxCache, ev.key)
	}
}

// Release 释放全部公式缓存与字体渲染器，用于无打开文档时回收常驻内存
func (m *MathRenderer) Release() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cjkGen++
	if m.cjkTimer != nil {
		m.cjkTimer.Stop()
		m.cjkTimer = nil
	}
	m.cjkRenderer = nil
	m.extCJKRenderer = nil
	m.mathRenderer = nil
	m.mathErr = nil
	clear(m.boxCache)
	m.boxOrder.Init()
}

func (m *MathRenderer) renderWithCJK(normalized string, req untie.RenderRequest) (*display.Box, error) {
	if cjk := m.acquireCJKRenderer(false); cjk != nil {
		res, err := cjk.Render(context.Background(), normalized, req)
		if res != nil && res.Box != nil {
			if len(res.Box.FontUsage.Missing) > 0 {
				if ext := m.acquireCJKRenderer(true); ext != nil {
					if eres, _ := ext.Render(context.Background(), normalized, req); eres != nil && eres.Box != nil {
						return eres.Box, nil
					}
				}
			}
			return res.Box, nil
		}
		if err != nil {
			return nil, err
		}
	}
	if ext := m.acquireCJKRenderer(true); ext != nil {
		res, err := ext.Render(context.Background(), normalized, req)
		if res != nil && res.Box != nil {
			return res.Box, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// Render parses and lays out a TeX expression in inline or display mode at fontSize DIP.
func (m *MathRenderer) Render(tex string, displayMode bool, fontSize float32) (*display.Box, error) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		return nil, errors.New("empty math expression")
	}
	normalized := normalizeMathTeX(trimmed)
	key := mathBoxKey{
		tex:         normalized,
		displayMode: displayMode,
		fontSize:    math.Float32bits(fontSize),
	}
	if box, ok := m.getCachedBox(key); ok {
		return box, nil
	}

	mode := untie.Inline
	if displayMode {
		mode = untie.Display
	}
	req := untie.RenderRequest{
		Mode:  mode,
		Style: untie.Style{Size: fontSize},
	}

	// 1. 含 CJK 等非 STIX 字符时优先走一级轻量 TrueType CJK 回退，缺字再按需升级到全字符集字体
	if needsCJKFallback(normalized) {
		box, err := m.renderWithCJK(normalized, req)
		if box != nil {
			m.putCachedBox(key, box)
			return box, nil
		}
		if err != nil {
			return nil, err
		}
	}

	// 2. 纯数学公式优先复用已预热的渲染器（避免同一文档内 STIX 字体重复解析），否则按需加载轻量 STIX
	m.mu.Lock()
	var base *untie.Renderer
	var err error
	if m.mathRenderer != nil {
		base = m.mathRenderer
	} else if m.cjkRenderer != nil {
		base = m.cjkRenderer
		m.bumpCJKIdleLocked()
	} else {
		base, err = m.ensureMathLocked()
	}
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	res, err := base.Render(context.Background(), normalized, req)
	if res != nil && res.Box != nil {
		if len(res.Box.FontUsage.Missing) > 0 {
			if box, _ := m.renderWithCJK(normalized, req); box != nil {
				m.putCachedBox(key, box)
				return box, nil
			}
		}
		m.putCachedBox(key, res.Box)
		return res.Box, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, errors.New("math layout produced empty box")
}

// RenderSVG encodes a TeX expression as standalone SVG and returns its baseline descent.
func (m *MathRenderer) RenderSVG(tex string, displayMode bool, fontSize float32) (svg string, descent float32, err error) {
	box, err := m.Render(tex, displayMode, fontSize)
	if err != nil {
		return "", 0, err
	}
	opts := untiesvg.DefaultOptions()
	opts.Padding = 1
	data, err := untiesvg.Marshal(box, &opts)
	if err != nil {
		return "", 0, err
	}
	return string(data), box.Descent + opts.Padding, nil
}

type systemFontCandidate struct {
	id    string
	path  string
	index int
}

// normalizeMathTeX converts multi-pair aligned environments (>= 3 columns) into
// darray grids to avoid untie's multi-column alignment overlap bug.
func normalizeMathTeX(tex string) string {
	if !strings.Contains(tex, `\begin{align`) {
		return tex
	}
	var out strings.Builder
	i := 0
	for i < len(tex) {
		rel := strings.Index(tex[i:], `\begin{align`)
		if rel < 0 {
			out.WriteString(tex[i:])
			break
		}
		start := i + rel
		out.WriteString(tex[i:start])
		nameStart := start + len(`\begin{`)
		nameEnd := strings.IndexByte(tex[nameStart:], '}')
		if nameEnd < 0 {
			out.WriteString(tex[start:])
			break
		}
		envName := tex[nameStart : nameStart+nameEnd]
		bodyStart := nameStart + nameEnd + 1
		if envName != "aligned" && envName != "align" && envName != "align*" {
			out.WriteString(tex[start:bodyStart])
			i = bodyStart
			continue
		}
		endStart, endAfter := findMatchingTeXEnd(tex, bodyStart, envName)
		if endStart < 0 {
			out.WriteString(tex[start:])
			break
		}
		body := tex[bodyStart:endStart]
		if rewritten, ok := rewriteMultiColumnAligned(body); ok {
			out.WriteString(rewritten)
		} else {
			out.WriteString(tex[start:endAfter])
		}
		i = endAfter
	}
	return out.String()
}

func findMatchingTeXEnd(tex string, from int, envName string) (endStart, endAfter int) {
	depth := 1
	for i := from; i < len(tex); {
		if tex[i] == '\\' {
			if strings.HasPrefix(tex[i:], `\begin{`) {
				if close := strings.IndexByte(tex[i+7:], '}'); close >= 0 {
					depth++
					i += 7 + close + 1
					continue
				}
			}
			if strings.HasPrefix(tex[i:], `\end{`) {
				if close := strings.IndexByte(tex[i+5:], '}'); close >= 0 {
					name := tex[i+5 : i+5+close]
					depth--
					if depth == 0 && name == envName {
						return i, i + 5 + close + 1
					}
					i += 5 + close + 1
					continue
				}
			}
			i += 2
			continue
		}
		i++
	}
	return -1, -1
}

func rewriteMultiColumnAligned(body string) (string, bool) {
	rawRows := splitTeXTopLevel(body, `\\`)
	rows := make([][]string, 0, len(rawRows))
	maxCols := 0
	for _, r := range rawRows {
		if strings.TrimSpace(r) == "" {
			continue
		}
		cells := splitTeXTopLevel(r, `&`)
		if len(cells) > maxCols {
			maxCols = len(cells)
		}
		rows = append(rows, cells)
	}
	if maxCols <= 2 || len(rows) == 0 {
		return "", false
	}

	var spec strings.Builder
	for c := 0; c < maxCols; c++ {
		if c%2 == 0 {
			spec.WriteByte('r')
		} else {
			spec.WriteByte('l')
		}
	}

	var out strings.Builder
	out.WriteString(`\begin{darray}{`)
	out.WriteString(spec.String())
	out.WriteString("}\n")
	for rIdx, cells := range rows {
		if rIdx > 0 {
			out.WriteString(" \\\\\n")
		}
		for cIdx, rawCell := range cells {
			if cIdx > 0 {
				out.WriteString(" & ")
			}
			cell := strings.TrimSpace(rawCell)
			if cell == "" {
				continue
			}
			if cIdx >= 2 && (cIdx%2 == 0 || strings.TrimSpace(cells[cIdx-1]) == "") {
				out.WriteString(`\quad `)
			}
			if cIdx%2 == 1 && startsWithTeXRelation(cell) {
				out.WriteString(`{}`)
			}
			out.WriteString(cell)
		}
	}
	out.WriteString("\n\\end{darray}")
	return out.String(), true
}

func splitTeXTopLevel(s, sep string) []string {
	var parts []string
	start := 0
	braceDepth := 0
	envDepth := 0
	for i := 0; i < len(s); {
		if braceDepth == 0 && envDepth == 0 && strings.HasPrefix(s[i:], sep) {
			parts = append(parts, s[start:i])
			i += len(sep)
			if sep == `\\` && i < len(s) && s[i] == '[' {
				if close := strings.IndexByte(s[i:], ']'); close >= 0 {
					i += close + 1
				}
			}
			start = i
			continue
		}
		switch s[i] {
		case '\\':
			if strings.HasPrefix(s[i:], `\begin{`) {
				if close := strings.IndexByte(s[i+7:], '}'); close >= 0 {
					envDepth++
					i += 7 + close + 1
					continue
				}
			}
			if strings.HasPrefix(s[i:], `\end{`) {
				if close := strings.IndexByte(s[i+5:], '}'); close >= 0 {
					if envDepth > 0 {
						envDepth--
					}
					i += 5 + close + 1
					continue
				}
			}
			i += 2
		case '{':
			braceDepth++
			i++
		case '}':
			if braceDepth > 0 {
				braceDepth--
			}
			i++
		default:
			i++
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func startsWithTeXRelation(cell string) bool {
	if cell == "" {
		return false
	}
	switch cell[0] {
	case '=', '<', '>', '+', '-':
		return true
	}
	for _, prefix := range []string{`\le`, `\ge`, `\neq`, `\ne `, `\approx`, `\equiv`, `\sim`, `\subset`, `\supset`, `\in `, `\to `, `\implies`, `\iff`} {
		if strings.HasPrefix(cell, prefix) {
			return true
		}
	}
	return false
}

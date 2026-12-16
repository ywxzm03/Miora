package media

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	untiesvg "github.com/caelyreth/untie/encode/svg"
)

//go:embed assets/STIXTwoMath.otf
var stixTwoMathOTF []byte

// MathRenderer 用内嵌 STIX 字体渲染 TeX 公式。
type MathRenderer struct {
	once     sync.Once
	renderer *untie.Renderer
	initErr  error
}

func NewMathRenderer() *MathRenderer {
	return &MathRenderer{}
}

func (m *MathRenderer) init() {
	m.once.Do(func() {
		mathFace := untie.FontFace{
			ID:    "mdx-stix-two-math",
			Bytes: stixTwoMathOTF,
		}
		var fonts *untie.FontSet
		for _, cand := range systemCJKFontCandidates() {
			data, err := os.ReadFile(cand.path)
			if err != nil || len(data) == 0 {
				continue
			}
			f, err := untie.LoadFontSet(untie.FontSetConfig{
				Math: mathFace,
				Fallbacks: []untie.FontFace{{
					ID:    cand.id,
					Bytes: data,
					Index: cand.index,
				}},
			})
			if err == nil {
				fonts = f
				break
			}
		}
		if fonts == nil {
			var err error
			fonts, err = untie.LoadFontSet(untie.FontSetConfig{Math: mathFace})
			if err != nil {
				m.initErr = err
				return
			}
		}

		m.renderer, m.initErr = untie.NewRenderer(fonts, untie.RendererOptions{
			DefaultStyle: untie.Style{Size: 16},
			CacheEntries: 256,
		})
	})
}

// Render parses and lays out a TeX expression in inline or display mode at fontSize DIP.
func (m *MathRenderer) Render(tex string, displayMode bool, fontSize float32) (*display.Box, error) {
	trimmed := strings.TrimSpace(tex)
	if trimmed == "" {
		return nil, errors.New("empty math expression")
	}
	m.init()
	if m.initErr != nil {
		return nil, m.initErr
	}

	mode := untie.Inline
	if displayMode {
		mode = untie.Display
	}
	normalized := normalizeMathTeX(trimmed)
	res, err := m.renderer.Render(context.Background(), normalized, untie.RenderRequest{
		Mode:  mode,
		Style: untie.Style{Size: fontSize},
	})
	if res != nil && res.Box != nil {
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

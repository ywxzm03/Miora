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
	res, err := m.renderer.Render(context.Background(), trimmed, untie.RenderRequest{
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

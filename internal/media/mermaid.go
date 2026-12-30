package media

import (
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/zkrebbekx/go-mermaid"
)

const mermaidCacheLimit = 48

const (
	mermaidDarkThemeName = "mdx-dark"
	mermaidDarkBg        = "#1D1D1D"
)

var mermaidDarkPalette = mermaid.Palette{
	Background: mermaidDarkBg,
	NodeFill:   "#262626",
	NodeStroke: "#525252",
	Text:       "#E5E5E5",
	Edge:       "#A1A1A1",
}

// MermaidRenderer 用纯 Go 渲染 Mermaid SVG，并带内存缓存。
type MermaidRenderer struct {
	mu    sync.Mutex
	cache map[string]*ui.SVG
	order []string
}

func NewMermaidRenderer() *MermaidRenderer {
	return &MermaidRenderer{
		cache: make(map[string]*ui.SVG),
	}
}

// Clear 释放全部已缓存的 Mermaid SVG 对象
func (m *MermaidRenderer) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.cache)
	m.order = nil
}

// RenderRawSVG renders Mermaid syntax directly to standalone light-theme SVG bytes (for export).
func (m *MermaidRenderer) RenderRawSVG(src string) ([]byte, error) {
	return m.RenderRawSVGForTheme(src, false)
}

// RenderRawSVGForTheme renders Mermaid syntax to SVG bytes adapted for light or dark appearance.
func (m *MermaidRenderer) RenderRawSVGForTheme(src string, dark bool) ([]byte, error) {
	key := strings.TrimSpace(src)
	if key == "" {
		return nil, errors.New("empty mermaid diagram")
	}
	if dark {
		return mermaid.Render(
			key,
			mermaid.WithCustomTheme(mermaidDarkThemeName, mermaidDarkPalette),
			mermaid.WithBackground(mermaidDarkBg),
			mermaid.WithPadding(16),
		)
	}
	return mermaid.Render(
		key,
		mermaid.WithTheme(mermaid.Default),
		mermaid.WithBackground("#FFFFFF"),
		mermaid.WithPadding(16),
	)
}

func (m *MermaidRenderer) RenderSVG(src string) (*ui.SVG, error) {
	return m.RenderSVGForTheme(src, false)
}

func (m *MermaidRenderer) RenderSVGForTheme(src string, dark bool) (*ui.SVG, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return nil, errors.New("empty mermaid diagram")
	}
	cacheKey := "light:" + trimmed
	if dark {
		cacheKey = "dark:" + trimmed
	}

	m.mu.Lock()
	if cached, ok := m.cache[cacheKey]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	raw, err := m.RenderRawSVGForTheme(trimmed, dark)
	if err != nil {
		return nil, err
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if _, exists := m.cache[cacheKey]; !exists {
		if len(m.order) >= mermaidCacheLimit {
			evict := m.order[0]
			m.order = m.order[1:]
			delete(m.cache, evict)
		}
		m.cache[cacheKey] = svg
		m.order = append(m.order, cacheKey)
	}
	m.mu.Unlock()
	return svg, nil
}

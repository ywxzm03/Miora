package media

import (
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/zkrebbekx/go-mermaid"
)

const mermaidCacheLimit = 128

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

// RenderRawSVG renders Mermaid syntax directly to standalone SVG bytes.
func (m *MermaidRenderer) RenderRawSVG(src string) ([]byte, error) {
	key := strings.TrimSpace(src)
	if key == "" {
		return nil, errors.New("empty mermaid diagram")
	}
	return mermaid.Render(
		key,
		mermaid.WithTheme(mermaid.Default),
		mermaid.WithBackground("#FFFFFF"),
		mermaid.WithPadding(16),
	)
}

func (m *MermaidRenderer) RenderSVG(src string) (*ui.SVG, error) {
	key := strings.TrimSpace(src)
	if key == "" {
		return nil, errors.New("empty mermaid diagram")
	}

	m.mu.Lock()
	if cached, ok := m.cache[key]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	raw, err := m.RenderRawSVG(src)
	if err != nil {
		return nil, err
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if _, exists := m.cache[key]; !exists {
		if len(m.order) >= mermaidCacheLimit {
			evict := m.order[0]
			m.order = m.order[1:]
			delete(m.cache, evict)
		}
		m.cache[key] = svg
		m.order = append(m.order, key)
	}
	m.mu.Unlock()
	return svg, nil
}

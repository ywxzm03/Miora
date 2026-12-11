package media

import (
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/zkrebbekx/go-mermaid"
)

const mermaidCacheLimit = 128

// MermaidRenderer renders Mermaid diagram source into native mygo *ui.SVG
// objects using pure-Go go-mermaid with a bounded in-memory cache.
type MermaidRenderer struct {
	mu    sync.Mutex
	cache map[string]*ui.SVG
	order []string
}

// NewMermaidRenderer creates a cached pure-Go Mermaid SVG renderer.
func NewMermaidRenderer() *MermaidRenderer {
	return &MermaidRenderer{
		cache: make(map[string]*ui.SVG),
	}
}

// RenderSVG compiles Mermaid source to SVG and parses it into a *ui.SVG.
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

	raw, err := mermaid.Render(
		key,
		mermaid.WithTheme(mermaid.Default),
		mermaid.WithBackground("#FFFFFF"),
		mermaid.WithPadding(16),
	)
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

package media

import (
	"net/url"
	"path/filepath"
	"strings"
)

// SourceKind classifies an image destination string from Markdown or HTML.
type SourceKind uint8

const (
	KindLocal SourceKind = iota
	KindRemote
	KindData
	KindUnsupported
)

// Classify inspects rawURL and returns its source kind and normalized address.
func Classify(rawURL string) (SourceKind, string) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return KindUnsupported, ""
	}
	lower := strings.ToLower(u)
	switch {
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return KindRemote, u
	case strings.HasPrefix(u, "//") && len(u) > 2 && u[2] != '/':
		return KindRemote, "https:" + u
	case strings.HasPrefix(lower, "data:"):
		return KindData, u
	case strings.HasPrefix(lower, "file:"):
		return KindLocal, u
	case isWindowsDrivePath(u):
		return KindLocal, u
	case strings.Contains(u, "://"):
		return KindUnsupported, u
	default:
		// Reject other explicit URI schemes such as mailto: or javascript:.
		if colon := strings.IndexByte(u, ':'); colon > 1 {
			prefix := u[:colon]
			if !strings.ContainsAny(prefix, `/\ `) && isSchemeName(prefix) {
				return KindUnsupported, u
			}
		}
		return KindLocal, u
	}
}

// ResolveLocalPaths resolves a local image reference relative to baseDir across macOS and Windows.
// It returns candidate filesystem paths in preference order (percent-unescaped first, then raw).
func ResolveLocalPaths(baseDir, rawURL string) []string {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return nil
	}
	// Strip URL fragment and query parameters (e.g., diagram.png?raw=true#gh-light-mode-only).
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" {
		return nil
	}

	var candidates []string
	add := func(p string) {
		if p == "" {
			return
		}
		p = normalizeLocalPath(baseDir, p)
		for _, existing := range candidates {
			if existing == p {
				return
			}
		}
		candidates = append(candidates, p)
	}

	if strings.HasPrefix(strings.ToLower(raw), "file:") {
		if parsed, err := url.Parse(raw); err == nil && parsed.Path != "" {
			p := parsed.Path
			// Handle file:///C:/path on Windows by stripping the leading slash before drive letter.
			if len(p) >= 3 && p[0] == '/' && isWindowsDrivePath(p[1:]) {
				p = p[1:]
			}
			add(p)
		}
		stripped := strings.TrimPrefix(raw, "file://")
		stripped = strings.TrimPrefix(stripped, "file:")
		if len(stripped) >= 3 && stripped[0] == '/' && isWindowsDrivePath(stripped[1:]) {
			stripped = stripped[1:]
		}
		if unescaped, err := url.PathUnescape(stripped); err == nil {
			add(unescaped)
		}
		add(stripped)
		return candidates
	}

	if unescaped, err := url.PathUnescape(raw); err == nil {
		add(unescaped)
	}
	add(raw)
	return candidates
}

func normalizeLocalPath(baseDir, p string) string {
	slash := strings.ReplaceAll(p, "\\", "/")
	if isWindowsDrivePath(slash) || filepath.IsAbs(p) || strings.HasPrefix(slash, "/") {
		return filepath.Clean(filepath.FromSlash(slash))
	}
	if baseDir == "" {
		return filepath.Clean(filepath.FromSlash(slash))
	}
	return filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(slash)))
}

func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	return isLetter && s[1] == ':' && (s[2] == '/' || s[2] == '\\')
}

func isSchemeName(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		digit := c >= '0' && c <= '9'
		if i == 0 && !letter {
			return false
		}
		if !letter && !digit && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return len(s) > 0
}

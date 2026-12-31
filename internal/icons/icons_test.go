package icons

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmbeddedSVGsValidAndReferenced(t *testing.T) {
	entries, err := fs.ReadDir(svgFS, "svg")
	if err != nil {
		t.Fatalf("read embedded svg dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no embedded svg files found")
	}

	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".svg") {
			t.Errorf("unexpected entry in svg/: %s", entry.Name())
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".svg")
		seen[name] = true

		data, err := svgFS.ReadFile("svg/" + entry.Name())
		if err != nil {
			t.Errorf("read %s: %v", entry.Name(), err)
			continue
		}
		if _, err := ui.ParseSVG(data); err != nil {
			t.Errorf("parse %s: %v", entry.Name(), err)
		}
		if registered[name] == nil {
			t.Errorf("orphan svg file not referenced in icons.go: %s", entry.Name())
		}
	}

	for name, svg := range registered {
		if !seen[name] {
			t.Errorf("registered icon missing from svg/: %s", name)
		}
		if svg == nil {
			t.Errorf("registered icon is nil: %s", name)
		}
	}
}

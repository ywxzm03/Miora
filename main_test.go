package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBootstrapView(t *testing.T) {
	tt := ui.NewTester(bootstrapView, 800, 600)
	if !tt.HasText("MDX") {
		t.Fatalf("expected MDX text, got %q", tt.Texts())
	}
}

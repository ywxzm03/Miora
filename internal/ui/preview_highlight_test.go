package ui

import (
	"testing"

	"github.com/egoist/mygo/ui/syntax"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

func TestPreviewHighlightAllSelectableLanguages(t *testing.T) {
	samples := map[string]string{
		"go": "package main", "java": "public class Sample {}", "rust": "let n = Some(3);",
		"sql": "SELECT id FROM sample;", "python": "def get(): return 1", "javascript": "const x = true;",
		"typescript": "interface Item { id: number }", "c": "int main(void) {}", "c++": "class Item {};",
		"c#": "public bool Valid = true;", "assembly": "movq %rax, %rbx", "bash": "gcc -O1 add.c",
		"json": `{"item": true}`, "yaml": "title: sample", "toml": `title = "sample"`,
		"html": "<strong>sample</strong>", "css": "p { color: red; }", "xml": "<item id=\"x\" />",
		"markdown": "# Heading", "kotlin": "val n = 1", "swift": "let n: Int = 1",
		"dart": "final n = 1;", "scala": "val n = 1", "ruby": "def run; true; end",
		"php": "return true;", "lua": "local n = 1", "r": "n <- TRUE",
		"dockerfile": "FROM scratch", "makefile": "all: run", "protobuf": "message Item { string id = 1; }",
		"graphql": "query A { id }", "diff": "+added", "zig": "const n: i32 = 1;",
		"nix": "let x = true; in x", "hcl": "enabled = true", "svelte": "<script>",
	}
	seenAssembly := false
	for _, option := range mdxmd.FilterCodeLanguages("") {
		if option.ID == "" {
			continue
		}
		seenAssembly = seenAssembly || option.ID == "assembly"
		t.Run(option.ID, func(t *testing.T) {
			source, ok := samples[option.ID]
			if !ok {
				t.Fatal("missing representative sample")
			}
			_, normalized := mdxmd.NormalizeCodeLanguage(option.ID)
			lang := resolveSyntaxLanguage(option.ID, normalized)
			if lang == nil || lang.Tokenizer == nil {
				t.Fatal("missing highlighter")
			}
			tokens, _ := lang.Tokenizer.Tokenize(source, 0, nil)
			for _, token := range tokens {
				if token.Kind != syntax.TokenText && token.Kind != syntax.TokenPunctuation {
					return
				}
			}
			t.Fatalf("no highlighted syntax in %q: %+v", source, tokens)
		})
	}
	if !seenAssembly {
		t.Error("assembly is missing from the code block language picker")
	}
}

func TestPreviewHighlightShellCommandAndFlags(t *testing.T) {
	const source = "gcc -O1 -S -masm=intel add.c"
	for _, id := range []string{"bash", "sh", "language-bash"} {
		_, normalized := mdxmd.NormalizeCodeLanguage(id)
		lang := resolveSyntaxLanguage(id, normalized)
		if lang == nil || lang.Tokenizer == nil {
			t.Errorf("%q has no shell highlighter", id)
			continue
		}
		tokens, _ := lang.Tokenizer.Tokenize(source, 0, nil)
		start := 0
		colored := make(map[string]bool)
		for _, token := range tokens {
			if token.Kind != syntax.TokenText {
				colored[source[start:token.End]] = true
			}
			start = token.End
		}
		for _, want := range []string{"gcc", "-O1", "-S", "-masm"} {
			if !colored[want] {
				t.Errorf("%s: %q wasn't highlighted in %+v", id, want, tokens)
			}
		}
		if colored[".c"] || colored["c"] {
			t.Errorf("%s: file extension was interpreted as syntax: %+v", id, tokens)
		}
	}
}

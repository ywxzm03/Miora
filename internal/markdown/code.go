package markdown

import (
	"strings"

	"github.com/egoist/mygo/ui/syntax"
)

// CodeLanguageOption describes a selectable language entry for code blocks.
type CodeLanguageOption struct {
	ID      string // fence token written to Markdown (empty = plain text)
	Label   string // display label shown in the picker and header
	Aliases string // space-separated lowercase search terms
}

var codeLanguageOptions = []CodeLanguageOption{
	{ID: "", Label: "纯文本", Aliases: "plain plaintext text txt none"},
	{ID: "go", Label: "go", Aliases: "golang"},
	{ID: "java", Label: "java", Aliases: "jvm gradle groovy"},
	{ID: "rust", Label: "rust", Aliases: "rs"},
	{ID: "sql", Label: "sql", Aliases: "mysql postgres postgresql sqlite"},
	{ID: "python", Label: "python", Aliases: "py py3 python3"},
	{ID: "javascript", Label: "javascript", Aliases: "js node jsx mjs"},
	{ID: "typescript", Label: "typescript", Aliases: "ts tsx"},
	{ID: "c", Label: "c", Aliases: "clang"},
	{ID: "c++", Label: "c++", Aliases: "cpp cc cxx"},
	{ID: "c#", Label: "c#", Aliases: "cs csharp dotnet"},
	{ID: "assembly", Label: "assembly", Aliases: "asm x86 x86_64 x86asm nasm gas masm arm64 aarch64 riscv mips"},
	{ID: "bash", Label: "bash", Aliases: "sh shell zsh fish terminal"},
	{ID: "json", Label: "json", Aliases: "jsonc json5"},
	{ID: "yaml", Label: "yaml", Aliases: "yml"},
	{ID: "toml", Label: "toml", Aliases: "ini conf cfg"},
	{ID: "html", Label: "html", Aliases: "htm vue"},
	{ID: "css", Label: "css", Aliases: "scss less"},
	{ID: "xml", Label: "xml", Aliases: "svg plist"},
	{ID: "markdown", Label: "markdown", Aliases: "md mdx"},
	{ID: "kotlin", Label: "kotlin", Aliases: "kt kts"},
	{ID: "swift", Label: "swift", Aliases: ""},
	{ID: "dart", Label: "dart", Aliases: "flutter"},
	{ID: "scala", Label: "scala", Aliases: "sbt"},
	{ID: "ruby", Label: "ruby", Aliases: "rb"},
	{ID: "php", Label: "php", Aliases: ""},
	{ID: "lua", Label: "lua", Aliases: ""},
	{ID: "r", Label: "r", Aliases: "rscript"},
	{ID: "dockerfile", Label: "dockerfile", Aliases: "docker"},
	{ID: "makefile", Label: "makefile", Aliases: "make mk"},
	{ID: "protobuf", Label: "protobuf", Aliases: "proto"},
	{ID: "graphql", Label: "graphql", Aliases: "gql"},
	{ID: "diff", Label: "diff", Aliases: "patch"},
	{ID: "zig", Label: "zig", Aliases: ""},
	{ID: "nix", Label: "nix", Aliases: ""},
	{ID: "hcl", Label: "hcl", Aliases: "terraform tf"},
	{ID: "svelte", Label: "svelte", Aliases: ""},
}

// CodeLanguages returns the ordered list of selectable code block languages.
func CodeLanguages() []CodeLanguageOption {
	return codeLanguageOptions
}

// MatchesFilter reports whether opt matches a case-insensitive search query.
func (opt CodeLanguageOption) MatchesFilter(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(opt.ID), q) ||
		strings.Contains(strings.ToLower(opt.Label), q) ||
		strings.Contains(opt.Aliases, q)
}

// NormalizeCodeLanguage cleans a fenced code block's raw language token and returns:
//   - display: clean label for the code block header (empty for unlabeled blocks)
//   - syntaxName: canonical name suitable for syntax.LanguageNamed (empty for plain text)
func NormalizeCodeLanguage(raw string) (display, syntaxName string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	// Strip common fence metadata suffixes like go{1,3}, ts:src/app.ts, js[main.js].
	if idx := strings.IndexAny(s, "{[:,"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "language-")
	s = strings.TrimPrefix(s, "lang-")
	s = strings.TrimPrefix(s, ".")
	if s == "" {
		return "", ""
	}
	switch s {
	case "text", "txt", "plain", "plaintext", "none", "nohighlight":
		return s, ""
	case "powershell", "ps1", "pwsh", "shell-session", "bash-session", "sh-session", "terminal", "env", "dotenv":
		return s, "shell"
	case "groovy", "gradle":
		return s, "java"
	case "jsonl", "ndjson", "geojson":
		return s, "json"
	case "javascriptreact":
		return "jsx", "jsx"
	case "typescriptreact":
		return "tsx", "tsx"
	case "py3":
		return "python", "python"
	case "tsql", "mssql":
		return s, "sql"
	case "dotnet":
		return "c#", "c#"
	case "assembly", "asm", "x86", "x86_64", "x86asm", "nasm", "gas", "masm", "arm64", "aarch64", "riscv", "mips":
		return "assembly", "assembly"
	}
	return s, s
}

// PreviewCodeTokenizer returns the specialized tokenizer for a normalized
// language whose command or instruction syntax needs extra highlighting.
func PreviewCodeTokenizer(language string) syntax.Tokenizer {
	switch language {
	case "assembly":
		return assemblyTokenizer{}
	case "bash", "sh", "zsh", "shell", "console", "shell-session", "bash-session", "sh-session", "terminal":
		return shellTokenizer{}
	default:
		return nil
	}
}

// ReplaceCodeFenceLanguage computes the minimal byte-range edit in src to replace the opening fence
// language on 1-based sourceLine with newLang (empty removes the language).
// It preserves indentation, blockquote/list prefixes, fence characters (` or ~), trailing fence info,
// and line endings. Returns ok=false if sourceLine does not start a fenced code block (e.g. indented code).
func ReplaceCodeFenceLanguage(src string, sourceLine int, newLang string) (start, end int, replacement string, ok bool) {
	if sourceLine < 1 {
		return 0, 0, "", false
	}
	lineStart, lineEnd, found := lineByteRange(src, sourceLine)
	if !found {
		return 0, 0, "", false
	}
	line := src[lineStart:lineEnd]
	pos := skipBlockPrefixes(line)
	if pos >= len(line) || (line[pos] != '`' && line[pos] != '~') {
		return 0, 0, "", false
	}
	fenceChar := line[pos]
	fenceEnd := pos
	for fenceEnd < len(line) && line[fenceEnd] == fenceChar {
		fenceEnd++
	}
	if fenceEnd-pos < 3 {
		return 0, 0, "", false
	}

	newLang = strings.TrimSpace(newLang)
	restStart := fenceEnd
	tokenStart := restStart
	for tokenStart < len(line) && (line[tokenStart] == ' ' || line[tokenStart] == '\t') {
		tokenStart++
	}
	tokenEnd := tokenStart
	for tokenEnd < len(line) && line[tokenEnd] != ' ' && line[tokenEnd] != '\t' {
		tokenEnd++
	}

	// No existing language token on the fence line.
	if tokenStart == tokenEnd {
		return lineStart + restStart, lineStart + len(line), newLang, true
	}

	// Clearing language when there is no trailing info removes any whitespace after the fence too.
	if newLang == "" && strings.TrimSpace(line[tokenEnd:]) == "" {
		return lineStart + restStart, lineStart + len(line), "", true
	}
	return lineStart + tokenStart, lineStart + tokenEnd, newLang, true
}

// lineByteRange returns the [start, end) byte range (excluding line ending) of 1-based lineNum in src.
func lineByteRange(src string, lineNum int) (start, end int, ok bool) {
	cur := 1
	i := 0
	for cur < lineNum && i < len(src) {
		switch src[i] {
		case '\n':
			i++
			cur++
		case '\r':
			i++
			if i < len(src) && src[i] == '\n' {
				i++
			}
			cur++
		default:
			i++
		}
	}
	if cur != lineNum || i > len(src) {
		return 0, 0, false
	}
	start = i
	for i < len(src) && src[i] != '\n' && src[i] != '\r' {
		i++
	}
	return start, i, true
}

// skipBlockPrefixes advances past leading indentation, blockquote markers ('>'), and list markers.
func skipBlockPrefixes(line string) int {
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		if line[i] == '>' {
			i++
			if i < len(line) && line[i] == ' ' {
				i++
			}
			continue
		}
		// Unordered list marker: '-', '*', '+' followed by space/tab.
		if (line[i] == '-' || line[i] == '*' || line[i] == '+') && i+1 < len(line) && (line[i+1] == ' ' || line[i+1] == '\t') {
			i += 2
			continue
		}
		// Ordered list marker: digits followed by '.' or ')' and space/tab.
		if line[i] >= '0' && line[i] <= '9' {
			j := i
			for j < len(line) && line[j] >= '0' && line[j] <= '9' {
				j++
			}
			if j+1 < len(line) && (line[j] == '.' || line[j] == ')') && (line[j+1] == ' ' || line[j+1] == '\t') {
				i = j + 2
				continue
			}
		}
		break
	}
	return i
}

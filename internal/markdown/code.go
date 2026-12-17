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

func CodeLanguages() []CodeLanguageOption {
	return codeLanguageOptions
}

func (opt CodeLanguageOption) MatchesFilter(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(opt.ID), q) ||
		strings.Contains(strings.ToLower(opt.Label), q) ||
		strings.Contains(opt.Aliases, q)
}

// FilterCodeLanguages returns language options matching query, ranking exact
// matches before prefix matches before substring matches while keeping
// curated order within each tier.
func FilterCodeLanguages(query string) []CodeLanguageOption {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return codeLanguageOptions
	}
	var exact, prefix, contains []CodeLanguageOption
	for _, opt := range codeLanguageOptions {
		switch codeLanguageMatchRank(opt, q) {
		case 0:
			exact = append(exact, opt)
		case 1:
			prefix = append(prefix, opt)
		case 2:
			contains = append(contains, opt)
		}
	}
	out := make([]CodeLanguageOption, 0, len(exact)+len(prefix)+len(contains))
	out = append(out, exact...)
	out = append(out, prefix...)
	out = append(out, contains...)
	return out
}

func codeLanguageMatchRank(opt CodeLanguageOption, q string) int {
	id := strings.ToLower(opt.ID)
	label := strings.ToLower(opt.Label)
	if id == q || label == q {
		return 0
	}
	aliasPrefix := false
	for alias := range strings.FieldsSeq(opt.Aliases) {
		if alias == q {
			return 0
		}
		if strings.HasPrefix(alias, q) {
			aliasPrefix = true
		}
	}
	if strings.HasPrefix(id, q) || strings.HasPrefix(label, q) || aliasPrefix {
		return 1
	}
	if strings.Contains(id, q) || strings.Contains(label, q) || strings.Contains(opt.Aliases, q) {
		return 2
	}
	return -1
}

// NormalizeCodeLanguage 清理围栏语言标记，返回展示名与语法名。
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

// ReplaceCodeFenceLanguage 计算替换指定行围栏语言的最小编辑区间。
// 保留缩进、引用/列表前缀、围栏字符、尾部信息与换行；非围栏代码块返回 false。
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

	// 无尾部信息时清空语言，并移除围栏后的空白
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

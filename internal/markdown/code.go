package markdown

import "strings"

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
	}
	return s, s
}

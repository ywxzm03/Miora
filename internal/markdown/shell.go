package markdown

import (
	"strings"

	"github.com/egoist/mygo/ui/syntax"
)

type shellTokenizer struct{}

const (
	shellStateCode uint64 = iota
	shellStateDoubleQuote
	shellStateSingleQuote
)

var shellKeywords = map[string]bool{
	"if": true, "then": true, "else": true, "elif": true, "fi": true,
	"case": true, "esac": true, "for": true, "select": true, "while": true,
	"until": true, "do": true, "done": true, "in": true, "function": true,
	"time": true, "coproc": true, "return": true, "exit": true, "break": true,
	"continue": true, "local": true, "export": true, "declare": true, "typeset": true,
	"readonly": true, "unset": true, "shift": true, "source": true, "alias": true,
	"unalias": true, "eval": true, "exec": true, "set": true, "trap": true,
}

// shellPrefixCommands keep the next word in command position (e.g. "sudo gcc -O1 add.c").
var shellPrefixCommands = map[string]bool{
	"sudo": true, "env": true, "nohup": true, "command": true, "builtin": true, "xargs": true,
}

func (shellTokenizer) Tokenize(line string, state uint64, tokens []syntax.Token) ([]syntax.Token, uint64) {
	n := len(line)
	i := 0
	emit := func(end int, kind syntax.TokenKind) {
		if end <= i {
			return
		}
		if m := len(tokens); m > 0 && tokens[m-1].Kind == kind {
			tokens[m-1].End = end
		} else {
			tokens = append(tokens, syntax.Token{End: end, Kind: kind})
		}
		i = end
	}

	if state == shellStateSingleQuote {
		i, state = tokenizeShellSingleQuote(line, i, emit)
	} else if state == shellStateDoubleQuote {
		i, state = tokenizeShellDoubleQuote(line, i, emit)
	}

	expectCmd := state == shellStateCode
	atLineStart := i == 0

	for i < n {
		c := line[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' {
			j := i + 1
			for j < n && (line[j] == ' ' || line[j] == '\t' || line[j] == '\r' || line[j] == '\f') {
				j++
			}
			emit(j, syntax.TokenText)
			continue
		}

		// Shell prompt "$ " at line start (common in terminal transcripts).
		if atLineStart && c == '$' && i+1 < n && (line[i+1] == ' ' || line[i+1] == '\t') {
			emit(i+1, syntax.TokenPunctuation)
			atLineStart = false
			expectCmd = true
			continue
		}
		atLineStart = false

		// Bash comment: '#' at start of a word.
		if c == '#' {
			emit(n, syntax.TokenComment)
			break
		}

		// Strings.
		if c == '\'' {
			emit(i+1, syntax.TokenString)
			i, state = tokenizeShellSingleQuote(line, i, emit)
			expectCmd = false
			continue
		}
		if c == '"' {
			emit(i+1, syntax.TokenString)
			i, state = tokenizeShellDoubleQuote(line, i, emit)
			expectCmd = false
			continue
		}
		if c == '`' {
			j := i + 1
			for j < n && line[j] != '`' {
				if line[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			emit(j, syntax.TokenString)
			expectCmd = false
			continue
		}

		// Variable expansion ($VAR, ${VAR}, $1, $?, $(...)).
		if c == '$' {
			if i+1 < n && line[i+1] == '(' {
				emit(i+2, syntax.TokenPunctuation)
				expectCmd = true
				continue
			}
			j := shellVarEnd(line, i)
			if j > i+1 {
				emit(j, syntax.TokenType)
				expectCmd = false
				continue
			}
		}

		// Operators and command separators.
		switch c {
		case ';':
			emit(i+1, syntax.TokenOperator)
			expectCmd = true
			continue
		case '|', '&':
			j := i + 1
			if j < n && line[j] == c {
				j++
			}
			emit(j, syntax.TokenOperator)
			expectCmd = true
			continue
		case '>', '<':
			j := i + 1
			for j < n && (line[j] == '>' || line[j] == '<' || line[j] == '&') {
				j++
			}
			emit(j, syntax.TokenOperator)
			expectCmd = false
			continue
		case '(', ')', '{', '}', '[', ']':
			emit(i+1, syntax.TokenPunctuation)
			if c == '(' || c == '{' {
				expectCmd = true
			}
			continue
		case '=':
			emit(i+1, syntax.TokenOperator)
			continue
		}

		// Read a single shell word up to whitespace or metacharacters.
		j := i
		for j < n && !isShellBreak(line[j]) {
			if line[j] == '\\' && j+1 < n {
				j += 2
				continue
			}
			j++
		}
		if j == i {
			emit(i+1, syntax.TokenText)
			continue
		}

		word := line[i:j]

		// CLI option / flag (e.g. -O1, -S, --version, -masm in -masm=intel).
		if !expectCmd && len(word) >= 2 && word[0] == '-' {
			if eq := strings.IndexByte(word, '='); eq > 1 {
				emit(i+eq, syntax.TokenProperty)
				emit(i+1, syntax.TokenOperator)
				// Value right after '=' stays in the loop so numbers/strings/paths tokenize naturally.
				continue
			}
			emit(j, syntax.TokenProperty)
			continue
		}

		// Assignment in command position: FOO=bar (or after export/local/declare/readonly).
		if eq := strings.IndexByte(word, '='); eq > 0 && isShellIdent(word[:eq]) {
			emit(i+eq, syntax.TokenType)
			emit(i+1, syntax.TokenOperator)
			continue
		}

		// Pure numeric argument.
		if !expectCmd && isShellNumber(word) {
			emit(j, syntax.TokenNumber)
			continue
		}

		if expectCmd {
			if shellKeywords[word] {
				emit(j, syntax.TokenKeyword)
				// Keywords like "then", "do", "else", "elif", "if", "while", "until", "time", "exec", "export", "local"
				// are followed by a command or assignment.
				switch word {
				case "if", "then", "else", "elif", "do", "while", "until", "time", "coproc", "exec":
					expectCmd = true
				default:
					expectCmd = false
				}
				continue
			}
			if shellPrefixCommands[word] {
				emit(j, syntax.TokenFunction)
				expectCmd = true
				continue
			}
			emit(j, syntax.TokenFunction)
			expectCmd = false
			continue
		}

		if shellKeywords[word] && (word == "in" || word == "do" || word == "then") {
			emit(j, syntax.TokenKeyword)
			if word == "do" || word == "then" {
				expectCmd = true
			}
			continue
		}

		emit(j, syntax.TokenText)
	}

	return tokens, state
}

func tokenizeShellSingleQuote(line string, i int, emit func(int, syntax.TokenKind)) (int, uint64) {
	if idx := strings.IndexByte(line[i:], '\''); idx >= 0 {
		emit(i+idx+1, syntax.TokenString)
		return i + idx + 1, shellStateCode
	}
	emit(len(line), syntax.TokenString)
	return len(line), shellStateSingleQuote
}

func tokenizeShellDoubleQuote(line string, i int, emit func(int, syntax.TokenKind)) (int, uint64) {
	n := len(line)
	j := i
	for j < n {
		c := line[j]
		if c == '\\' && j+1 < n {
			emit(j, syntax.TokenString)
			emit(j+2, syntax.TokenEscape)
			j += 2
			continue
		}
		if c == '"' {
			emit(j+1, syntax.TokenString)
			return j + 1, shellStateCode
		}
		if c == '$' {
			end := shellVarEnd(line, j)
			if end > j+1 {
				emit(j, syntax.TokenString)
				emit(end, syntax.TokenType)
				j = end
				continue
			}
		}
		j++
	}
	emit(n, syntax.TokenString)
	return n, shellStateDoubleQuote
}

func shellVarEnd(line string, i int) int {
	n := len(line)
	j := i + 1
	if j >= n {
		return i
	}
	if line[j] == '{' {
		for j < n && line[j] != '}' {
			j++
		}
		if j < n {
			j++
		}
		return j
	}
	if strings.IndexByte("@*#?$!-0123456789", line[j]) >= 0 {
		return j + 1
	}
	for j < n && (isAsmIdentPart(line[j])) {
		j++
	}
	return j
}

func isShellBreak(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\f', '|', '&', ';', '<', '>', '(', ')', '{', '}', '[', ']', '\'', '"', '`', '$', '#':
		return true
	}
	return false
}

func isShellIdent(s string) bool {
	if len(s) == 0 || !isAsmIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isAsmIdentPart(s[i]) {
			return false
		}
	}
	return true
}

func isShellNumber(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

package markdown

import (
	"strings"

	"github.com/egoist/mygo/ui/syntax"
)

type assemblyTokenizer struct{}

const asmStateBlockComment uint64 = 1

func (assemblyTokenizer) Tokenize(line string, state uint64, tokens []syntax.Token) ([]syntax.Token, uint64) {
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

	if state == asmStateBlockComment {
		if idx := strings.Index(line, "*/"); idx >= 0 {
			emit(idx+2, syntax.TokenComment)
			state = 0
		} else {
			emit(n, syntax.TokenComment)
			return tokens, asmStateBlockComment
		}
	}

	// Track whether we have seen an opcode/directive on this line so the first bare instruction
	// word is highlighted as an opcode even for less-common mnemonics (e.g. movzbl, cmovge, vfmadd213pd).
	seenOpcode := false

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

		// Line comments: ';' (Intel/NASM/ARM), '//' (GAS/C-preprocessed), and '#' unless ARM immediate (#4, #-16, #0x10).
		if c == ';' || (c == '/' && i+1 < n && line[i+1] == '/') {
			emit(n, syntax.TokenComment)
			break
		}
		if c == '#' {
			if j := asmImmediateEnd(line, i); j > i+1 && seenOpcode {
				emit(j, syntax.TokenNumber)
				continue
			}
			emit(n, syntax.TokenComment)
			break
		}

		// Block comment: /* ... */
		if c == '/' && i+1 < n && line[i+1] == '*' {
			if end := strings.Index(line[i+2:], "*/"); end >= 0 {
				emit(i+2+end+2, syntax.TokenComment)
				continue
			}
			emit(n, syntax.TokenComment)
			return tokens, asmStateBlockComment
		}

		// String / char literals.
		if c == '"' || c == '\'' {
			q := c
			j := i + 1
			for j < n {
				if line[j] == '\\' && j+1 < n {
					if j > i {
						emit(j, syntax.TokenString)
					}
					emit(min(n, j+2), syntax.TokenEscape)
					j = i
					continue
				}
				if line[j] == q {
					j++
					break
				}
				j++
			}
			emit(j, syntax.TokenString)
			continue
		}

		// AT&T register: %rax, %rdi, %r8d, %xmm0, %rip, ...
		if c == '%' && i+1 < n && isAsmIdentStart(line[i+1]) {
			j := i + 2
			for j < n && isAsmIdentPart(line[j]) {
				j++
			}
			emit(j, syntax.TokenType)
			continue
		}

		// AT&T immediate ($0x10, $-8, $42) or MIPS register ($t0, $sp, $ra, $zero).
		if c == '$' {
			if j := asmImmediateEnd(line, i); j > i+1 {
				emit(j, syntax.TokenNumber)
				continue
			}
			if i+1 < n && isAsmIdentStart(line[i+1]) {
				j := i + 2
				for j < n && isAsmIdentPart(line[j]) {
					j++
				}
				if isAsmRegister(strings.ToLower(line[i+1 : j])) {
					emit(j, syntax.TokenType)
					continue
				}
			}
		}

		// Numeric literal (decimal, 0x..., 0b..., 0ffh).
		if c >= '0' && c <= '9' {
			j := asmNumberEnd(line, i)
			emit(j, syntax.TokenNumber)
			continue
		}

		// Identifier, label (foo:, .L2:), directive (.globl, .text, section, db, ...), register, or opcode.
		if c == '.' || isAsmIdentStart(c) {
			j := i + 1
			for j < n && (isAsmIdentPart(line[j]) || line[j] == '.') {
				j++
			}
			word := line[i:j]
			lower := strings.ToLower(word)

			// Label definition: identifier immediately followed by ':'.
			if j < n && line[j] == ':' {
				emit(j, syntax.TokenFunction)
				emit(j+1, syntax.TokenPunctuation)
				continue
			}

			// Assembler directive starting with '.' (e.g. .text, .globl, .cfi_startproc) or NASM keyword.
			if c == '.' {
				if len(word) > 1 {
					// Local label reference like .L2 inside operands (after opcode) vs directive at statement start.
					if seenOpcode {
						emit(j, syntax.TokenFunction)
					} else {
						emit(j, syntax.TokenMeta)
						seenOpcode = true
					}
					continue
				}
				emit(j, syntax.TokenPunctuation)
				continue
			}

			if asmDirectives[lower] {
				emit(j, syntax.TokenMeta)
				if !seenOpcode {
					seenOpcode = true
				}
				continue
			}

			if isAsmRegister(lower) {
				emit(j, syntax.TokenType)
				continue
			}

			if !seenOpcode {
				emit(j, syntax.TokenKeyword)
				seenOpcode = true
				continue
			}

			emit(j, syntax.TokenText)
			continue
		}

		// Punctuation and operators.
		switch c {
		case '(', ')', '[', ']', '{', '}', ',', ':':
			emit(i+1, syntax.TokenPunctuation)
		case '+', '-', '*', '/', '&', '|', '^', '~', '<', '>', '=', '!':
			emit(i+1, syntax.TokenOperator)
		default:
			emit(i+1, syntax.TokenText)
		}
	}
	return tokens, state
}

func asmImmediateEnd(line string, i int) int {
	n := len(line)
	j := i + 1
	if j < n && (line[j] == '-' || line[j] == '+') {
		j++
	}
	if j >= n || line[j] < '0' || line[j] > '9' {
		return i
	}
	return asmNumberEnd(line, j)
}

func asmNumberEnd(line string, i int) int {
	n := len(line)
	j := i
	if j+1 < n && line[j] == '0' && (line[j+1] == 'x' || line[j+1] == 'X' || line[j+1] == 'b' || line[j+1] == 'B') {
		j += 2
		for j < n && isAsmHexDigit(line[j]) {
			j++
		}
		return j
	}
	for j < n && isAsmHexDigit(line[j]) {
		j++
	}
	if j < n && (line[j] == 'h' || line[j] == 'H') {
		j++
	}
	return j
}

func isAsmHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') || c == '_'
}

func isAsmIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isAsmIdentPart(c byte) bool {
	return isAsmIdentStart(c) || (c >= '0' && c <= '9')
}

var asmDirectives = map[string]bool{
	"section": true, "segment": true, "global": true, "extern": true, "public": true,
	"bits": true, "use16": true, "use32": true, "use64": true, "org": true, "equ": true,
	"times": true, "align": true, "db": true, "dw": true, "dd": true, "dq": true, "dt": true,
	"resb": true, "resw": true, "resd": true, "resq": true,
	"byte": true, "word": true, "dword": true, "qword": true, "oword": true, "xmmword": true, "ymmword": true,
	"ptr": true, "offset": true, "proc": true, "endp": true, "macro": true, "endm": true,
}

var asmRegisters = map[string]bool{
	// x86 / x86-64
	"rax": true, "rbx": true, "rcx": true, "rdx": true, "rsi": true, "rdi": true, "rbp": true, "rsp": true, "rip": true,
	"eax": true, "ebx": true, "ecx": true, "edx": true, "esi": true, "edi": true, "ebp": true, "esp": true, "eip": true,
	"ax": true, "bx": true, "cx": true, "dx": true, "si": true, "di": true, "bp": true, "sp": true, "ip": true,
	"al": true, "bl": true, "cl": true, "dl": true, "ah": true, "bh": true, "ch": true, "dh": true,
	"sil": true, "dil": true, "bpl": true, "spl": true,
	"cs": true, "ds": true, "es": true, "fs": true, "gs": true, "ss": true,
	"eflags": true, "rflags": true,
	// ARM64 / ARM
	"lr": true, "fp": true, "pc": true, "xzr": true, "wzr": true, "cpsr": true, "spsr": true,
	// RISC-V
	"zero": true, "ra": true, "gp": true, "tp": true,
}

func isAsmRegister(w string) bool {
	if asmRegisters[w] {
		return true
	}
	// x86-64 r8..r15 (+ b/w/d suffix), xmm/ymm/zmm/mm/cr/dr, ARM x0..x30/w0..w30/v0..v31/d0..d31/s0..s31/q0..q31, RISC-V t0..t6/a0..a7/s0..s11.
	switch {
	case strings.HasPrefix(w, "xmm") || strings.HasPrefix(w, "ymm") || strings.HasPrefix(w, "zmm"):
		return isSmallRegIndex(w[3:], 31)
	case strings.HasPrefix(w, "r") && len(w) >= 2:
		rest := w[1:]
		if last := rest[len(rest)-1]; last == 'b' || last == 'w' || last == 'd' {
			rest = rest[:len(rest)-1]
		}
		return isSmallRegIndex(rest, 15)
	case (w[0] == 'x' || w[0] == 'w') && len(w) >= 2:
		return isSmallRegIndex(w[1:], 30)
	case (w[0] == 'v' || w[0] == 'd' || w[0] == 's' || w[0] == 'q') && len(w) >= 2:
		return isSmallRegIndex(w[1:], 31)
	case (w[0] == 't' || w[0] == 'a') && len(w) >= 2:
		return isSmallRegIndex(w[1:], 7)
	}
	return false
}

func isSmallRegIndex(s string, maxVal int) bool {
	if len(s) == 0 || len(s) > 2 {
		return false
	}
	val := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		val = val*10 + int(s[i]-'0')
	}
	return val <= maxVal
}

package pkgset

import (
	"bytes"
	"unicode/utf8"

	"github.com/liuchang/mksetupini-go/internal/logx"
	"github.com/liuchang/mksetupini-go/internal/pystr"
)

// SetupProblem is a byte sequence setup.exe's flex lexer (inilex.ll) cannot
// handle: outside a "quoted string" the lexer returns each unknown byte as a
// token, and a NUL or any byte >= 0x80 (char is signed) is taken by bison as
// end of input, giving "syntax error, unexpected $end".
type SetupProblem struct {
	Line    int
	Package string
	Text    string // the offending rune(s), quoted
}

// SanitizeForSetup returns data with every non-ASCII or NUL character
// outside double-quoted strings replaced (Unicode whitespace becomes a
// space, anything else is dropped), plus the list of what was changed.
// Clean data is returned unchanged.
func SanitizeForSetup(data []byte) ([]byte, []SetupProblem) {
	var probs []SetupProblem
	var out bytes.Buffer
	line := 1
	pkg := ""
	inQuote := false
	lineStart := true
	changed := false
	for i := 0; i < len(data); {
		b := data[i]
		if lineStart && !inQuote && b == '@' {
			// remember the current package for messages
			end := bytes.IndexByte(data[i:], '\n')
			if end < 0 {
				end = len(data) - i
			}
			pkg = string(bytes.TrimSpace(data[i+1 : i+end]))
		}
		lineStart = false
		if b == '"' {
			// a quote only opens a string if a closing quote follows
			if inQuote || bytes.IndexByte(data[i+1:], '"') >= 0 {
				inQuote = !inQuote
			}
		}
		if b == '\n' {
			line++
			lineStart = true
		}
		if inQuote || (b != 0 && b < 0x80) {
			out.WriteByte(b)
			i++
			continue
		}
		r, size := utf8.DecodeRune(data[i:])
		probs = append(probs, SetupProblem{line, pkg, string(data[i : i+size])})
		changed = true
		if r != utf8.RuneError && pystr.IsSpace(r) {
			out.WriteByte(' ')
		}
		i += size
	}
	if !changed {
		return data, nil
	}
	return out.Bytes(), probs
}

// CheckSetupIni reports the characters setup.exe would choke on.
func CheckSetupIni(data []byte) []SetupProblem {
	_, p := SanitizeForSetup(data)
	return p
}

func logSetupProblems(probs []SetupProblem, fixed bool) {
	for _, p := range probs {
		what := "setup.exe cannot parse"
		if fixed {
			what = "removed"
		}
		logx.Warning("setup.ini line %d (package '%s'): %s character %+q outside quotes", p.Line, p.Package, what, p.Text)
	}
}

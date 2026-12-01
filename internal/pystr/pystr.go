// Package pystr reproduces the handful of Python str semantics that
// calm's behaviour depends on (whitespace definition, splitlines, split()).
package pystr

import (
	"strings"
	"unicode"
)

// IsSpace reports whether r is whitespace according to Python's str.isspace().
func IsSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0:
		return true
	}
	return unicode.IsSpace(r)
}

// Strip is Python's str.strip().
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// RStrip is Python's str.rstrip().
func RStrip(s string) string { return strings.TrimRightFunc(s, IsSpace) }

// Split is Python's str.split() with no separator.
func Split(s string) []string { return strings.FieldsFunc(s, IsSpace) }

func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// SplitLines is Python's str.splitlines() (without keepends).
func SplitLines(s string) []string {
	var out []string
	rs := []rune(s)
	start := 0
	for i := 0; i < len(rs); i++ {
		if isLineBreak(rs[i]) {
			out = append(out, string(rs[start:i]))
			if rs[i] == '\r' && i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}

// Len is Python's len() of a str (code points).
func Len(s string) int { return len([]rune(s)) }

// Lower is Python's str.lower() (close enough for package names).
func Lower(s string) string { return strings.ToLower(s) }

// CompareRunes compares two strings by code point, as Python does.
func CompareRunes(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			if ra[i] < rb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ra) < len(rb):
		return -1
	case len(ra) > len(rb):
		return 1
	}
	return 0
}

// ReSpace is a regexp character class body matching exactly what Python's
// re module matches with \s on str patterns (Unicode whitespace). Go's \s
// only matches ASCII whitespace, so regexps ported from calm use this.
const ReSpace = `\t\n\v\f\r \x1c-\x1f\x85\xa0\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// Re rewrites \s and \S in a Python-style pattern to Python's Unicode
// whitespace classes (only outside [...] classes; inside a class use
// ReSpace directly).
func Re(pat string) string {
	pat = strings.ReplaceAll(pat, `\s`, `[`+ReSpace+`]`)
	pat = strings.ReplaceAll(pat, `\S`, `[^`+ReSpace+`]`)
	return pat
}

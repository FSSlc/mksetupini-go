// Package version implements the same version ordering as Cygwin's setup
// (a port of calm's version.SetupVersion).
package version

import (
	"regexp"
	"strings"
)

var (
	seqRe     = regexp.MustCompile(`(\d+|[a-zA-Z]+|[^a-zA-Z\d]+)`)
	sepRe     = regexp.MustCompile(`^[^a-zA-Z\d]+`)
	leadZeros = regexp.MustCompile(`^0+(\d)`)
)

// SetupVersion is a parsed version-release string.
type SetupVersion struct {
	Str     string
	E, V, R string
	e, v, r []string
}

// Parse splits a version string into epoch, version and release.
func Parse(s string) SetupVersion {
	sv := SetupVersion{Str: s}

	// split release on the last '-', if any (default '')
	v, r := s, ""
	if i := strings.LastIndex(s, "-"); i >= 0 {
		v, r = s[:i], s[i+1:]
	}
	// split epoch on the first ':', if any (default '0')
	e := "0"
	if i := strings.Index(v, ":"); i >= 0 {
		e, v = v[:i], v[i+1:]
	}
	sv.E, sv.V, sv.R = e, v, r
	sv.e, sv.v, sv.r = sequences(e), sequences(v), sequences(r)
	return sv
}

func sequences(s string) []string {
	var out []string
	for _, m := range seqRe.FindAllString(s, -1) {
		if sepRe.MatchString(m) {
			continue
		}
		if loc := leadZeros.FindStringSubmatchIndex(m); loc != nil {
			m = m[loc[2]:loc[3]] + m[loc[1]:]
		}
		out = append(out, m)
	}
	return out
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func cmpStr(a, b string) int { return strings.Compare(a, b) }

func isDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func compareSeq(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		ad, bd := isDigit(a[i]), isDigit(b[i])
		// sort a non-digit sequence before a digit sequence
		if ad != bd {
			if ad {
				return 1
			}
			return -1
		}
		if ad {
			if c := cmp(len(a[i]), len(b[i])); c != 0 {
				return c
			}
		}
		if c := cmpStr(a[i], b[i]); c != 0 {
			return c
		}
	}
	return cmp(len(a), len(b))
}

// Compare returns -1, 0 or 1.
func (a SetupVersion) Compare(b SetupVersion) int {
	if c := compareSeq(a.e, b.e); c != 0 {
		return c
	}
	if c := compareSeq(a.v, b.v); c != 0 {
		return c
	}
	return compareSeq(a.r, b.r)
}

// Compare parses and compares two version strings.
func Compare(a, b string) int { return Parse(a).Compare(Parse(b)) }

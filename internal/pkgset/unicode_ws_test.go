package pkgset

import (
	"reflect"
	"testing"
)

// Python's \s and str.split() treat Unicode whitespace (NBSP, ideographic
// space, thin space...) as separators; calm's depends2 lines therefore never
// carry those bytes. setup.exe's lexer stops at any non-ASCII byte outside
// quotes ("unexpected $end, expecting COMMA or NL").
func TestConstraintListUnicodeWhitespace(t *testing.T) {
	cases := map[string][]string{
		"foo\u00a0bar":           {"bar", "foo"},
		"cygwin\u3000(>= 3.4)":   {"cygwin (>= 3.4)"},
		"a,\u00a0b (>= 1)\u00a0": {"a", "b (>= 1)"},
		"x\u2009y":               {"x", "y"},
	}
	for in, want := range cases {
		if got := ProcessPackageConstraintList(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestSanitizeForSetup(t *testing.T) {
	in := "\n@ foo\nsdesc: \"caf\u00e9 \u00a0ok\"\ndepends2: a\u00a0b, c\u00e9\n"
	out, probs := SanitizeForSetup([]byte(in))
	want := "\n@ foo\nsdesc: \"caf\u00e9 \u00a0ok\"\ndepends2: a b, c\n"
	if string(out) != want {
		t.Errorf("got %q want %q", out, want)
	}
	if len(probs) != 2 || probs[0].Line != 4 || probs[0].Package != "foo" {
		t.Errorf("problems: %+v", probs)
	}
	clean := []byte("\n@ foo\nsdesc: \"x\"\n")
	if o, p := SanitizeForSetup(clean); string(o) != string(clean) || p != nil {
		t.Errorf("clean input changed")
	}
}

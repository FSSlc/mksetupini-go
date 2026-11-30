package hint

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type fixture struct {
	Content   string
	Kind      string
	Strict    bool
	Hints     [][2]string
	Errors    []string
	Warnings  []string
	Exception *string
}

// latin1 restores the raw bytes the fixture generator encoded as latin-1.
func latin1(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return b
}

func TestAgainstCalmFixtures(t *testing.T) {
	data, err := os.ReadFile("../../testdata/fixtures/hints.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fixture
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]Kind{"pvr": PVR, "spvr": SPVR, "override": Override, "none": None}
	checked := 0
	for i, c := range cases {
		if c.Exception != nil {
			continue // calm itself crashes on these inputs
		}
		checked++
		res := Parse(latin1(c.Content), kinds[c.Kind], c.Strict)
		var got [][2]string
		for _, k := range res.Hints.Keys() {
			got = append(got, [2]string{k, res.Hints.Str(k)})
		}
		norm := func(x [][2]string) [][2]string {
			if len(x) == 0 {
				return nil
			}
			return x
		}
		ns := func(x []string) []string {
			if len(x) == 0 {
				return nil
			}
			return x
		}
		if !reflect.DeepEqual(norm(got), norm(c.Hints)) || !reflect.DeepEqual(ns(res.Errors), ns(c.Errors)) || !reflect.DeepEqual(ns(res.Warnings), ns(c.Warnings)) {
			t.Errorf("case %d (%s strict=%v) %q:\n got hints=%q errors=%q warnings=%q\nwant hints=%q errors=%q warnings=%q",
				i, c.Kind, c.Strict, c.Content, got, res.Errors, res.Warnings, c.Hints, c.Errors, c.Warnings)
		}
	}
	if checked < 1000 {
		t.Fatalf("too few cases checked: %d", checked)
	}
}

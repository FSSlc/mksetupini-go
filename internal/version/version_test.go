package version

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAgainstCalmFixtures(t *testing.T) {
	data, err := os.ReadFile("../../testdata/fixtures/versions.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		A, B string
		Cmp  int
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 1000 {
		t.Fatalf("too few cases: %d", len(cases))
	}
	for _, c := range cases {
		if got := Compare(c.A, c.B); got != c.Cmp {
			t.Errorf("Compare(%q, %q) = %d, calm says %d", c.A, c.B, got, c.Cmp)
		}
	}
}

func TestBasic(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0-1", "1.0-2", -1},
		{"1.10-1", "1.9-1", 1},
		{"1:0.1-1", "2.0-1", 1},
		{"1.0a-1", "1.0-1", 1},
		{"1.010-1", "1.10-1", 0},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

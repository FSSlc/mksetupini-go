package pkgset

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/liuchang/mksetupini-go/internal/logx"
)

func TestConstraintListAgainstCalm(t *testing.T) {
	logx.SetLevel(logx.ERROR)
	defer logx.SetLevel(logx.WARNING)
	data, err := os.ReadFile("../../testdata/fixtures/constraints.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		In  string
		Out []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := ProcessPackageConstraintList(c.In)
		if len(got) == 0 && len(c.Out) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.Out) {
			t.Errorf("ProcessPackageConstraintList(%q) = %q, calm: %q", c.In, got, c.Out)
		}
	}
}

package tarcheck

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liuchang/mksetupini-go/internal/logx"
)

func TestAgainstCalmFixtures(t *testing.T) {
	dir := "../../testdata/tarcases"
	data, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		File  string
		Empty bool
		Log   []string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	defer logx.Setup("mksetupini", logx.WARNING, os.Stderr)
	for _, c := range cases {
		var buf bytes.Buffer
		logx.Setup("p", logx.ERROR, &buf)
		fn := filepath.Join(dir, c.File)
		got := IsEmpty(fn)
		var logs []string
		for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if l != "" {
				logs = append(logs, strings.ReplaceAll(strings.TrimPrefix(l, "p: "), fn, "<FILE>"))
			}
		}
		if got != c.Empty || strings.Join(logs, "|") != strings.Join(c.Log, "|") {
			t.Errorf("%s: got empty=%v logs=%q; calm: empty=%v logs=%q", c.File, got, logs, c.Empty, c.Log)
		}
	}
}

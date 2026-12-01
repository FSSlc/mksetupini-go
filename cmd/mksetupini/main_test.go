package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// copyTree copies src to dst, giving every file the same mtime (so the
// curr-most-recent check sees no ordering discrepancy, as in calm's tests).
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	mt := time.Unix(1700000000, 0)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			return err
		}
		return os.Chtimes(target, mt, mt)
	})
	if err != nil {
		t.Fatal(err)
	}
}

var (
	hdrRe = regexp.MustCompile(`(?m)\A(# This file was automatically generated at ).*`)
	tsRe  = regexp.MustCompile(`(?m)^setup-timestamp: .*$`)
)

func normIni(s string) string {
	s = hdrRe.ReplaceAllString(s, "${1}X.")
	return tsRe.ReplaceAllString(s, "setup-timestamp: X")
}

func sortedLines(s string) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l != "" {
			out = append(out, strings.TrimPrefix(l, "mksetupini: "))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func setup(t *testing.T) (string, func()) {
	src, _ := filepath.Abs("../../testdata/calm")
	work := t.TempDir()
	copyTree(t, filepath.Join(src, "relarea"), filepath.Join(work, "relarea"))
	old, _ := os.Getwd()
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	return src, func() { os.Chdir(old) }
}

func TestGoldenAgainstCalm(t *testing.T) {
	src, done := setup(t)
	defer done()
	os.Args[0] = "mksetupini"

	for _, arch := range []string{"x86_64", "aarch64"} {
		var stderr bytes.Buffer
		rc := run([]string{"--arch", arch, "--inifile", arch + ".ini", "--releasearea", "relarea",
			"--release", "repo-label", "--strict", "--ignore-errors", "-v"}, &stderr)
		if rc != 0 {
			t.Fatalf("%s: rc=%d\n%s", arch, rc, stderr.String())
		}
		got, err := os.ReadFile(arch + ".ini")
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(filepath.Join(src, "expected-"+arch+".ini"))
		if normIni(string(got)) != string(want) {
			t.Errorf("%s: setup.ini differs from calm's output", arch)
			os.WriteFile(filepath.Join(os.TempDir(), "mksetupini-"+arch+".got"), got, 0o644)
		}
		wantLog, _ := os.ReadFile(filepath.Join(src, "expected-"+arch+".log"))
		if sortedLines(stderr.String()) != sortedLines(string(wantLog)) {
			t.Errorf("%s: log differs\n got:\n%s\nwant:\n%s", arch, sortedLines(stderr.String()), sortedLines(string(wantLog)))
		}
	}
}

func TestStrictModeRefusesToWrite(t *testing.T) {
	src, done := setup(t)
	defer done()
	os.Args[0] = "mksetupini"
	var stderr bytes.Buffer
	rc := run([]string{"--arch", "x86_64", "--inifile", "strict.ini", "--releasearea", "relarea", "--strict"}, &stderr)
	if rc != 1 {
		t.Fatalf("rc=%d", rc)
	}
	if _, err := os.Stat("strict.ini"); err == nil {
		t.Errorf("setup.ini written despite errors")
	}
	want, _ := os.ReadFile(filepath.Join(src, "expected-strict.log"))
	if sortedLines(stderr.String()) != sortedLines(string(want)) {
		t.Errorf("log differs\n got:\n%s\nwant:\n%s", sortedLines(stderr.String()), sortedLines(string(want)))
	}
}

func TestCompressAndTimestamp(t *testing.T) {
	_, done := setup(t)
	defer done()
	var stderr bytes.Buffer
	rc := run([]string{"--arch", "x86_64", "-u", "setup.ini", "--releasearea", "relarea", "--ignore-errors",
		"--compress", "xz,zst,bz2", "--timestamp", "1680890562"}, &stderr)
	if rc != 0 {
		t.Fatalf("rc=%d %s", rc, stderr.String())
	}
	for _, f := range []string{"setup.xz", "setup.zst", "setup.bz2"} {
		if st, err := os.Stat(f); err != nil || st.Size() == 0 {
			t.Errorf("%s missing", f)
		}
	}
	b, _ := os.ReadFile("setup.ini")
	if !strings.Contains(string(b), "setup-timestamp: 1680890562\n") {
		t.Errorf("timestamp not applied")
	}
}

func TestBadArgs(t *testing.T) {
	var stderr bytes.Buffer
	for _, args := range [][]string{
		{"--inifile", "x"},
		{"--arch", "mips", "--inifile", "x"},
		{"--arch", "x86_64", "--inifile", "x", "--disable-check", "bogus"},
	} {
		if rc := run(args, &stderr); rc != 2 {
			t.Errorf("%v: rc=%d", args, rc)
		}
	}
}

func TestLenientDefaultWrites(t *testing.T) {
	_, done := setup(t)
	defer done()
	var stderr bytes.Buffer
	rc := run([]string{"--arch", "x86_64", "-u", "lenient.ini", "--releasearea", "relarea"}, &stderr)
	if rc != 0 {
		t.Fatalf("rc=%d\n%s", rc, stderr.String())
	}
	b, err := os.ReadFile("lenient.ini")
	if err != nil || !strings.Contains(string(b), "\n@ arc\n") {
		t.Fatalf("lenient.ini not written correctly: %v", err)
	}
	if strings.Contains(stderr.String(), "contains '-' in version") {
		t.Errorf("'-' in version should be quiet by default")
	}
	// hints with syntax problems are repaired and used, not dropped
	if !strings.Contains(string(b), "\n@ libtextcat\n") {
		t.Errorf("libtextcat (bad quoting in hint) should be written in lenient mode")
	}
	for _, st := range strings.Split(string(b), "\n\n@ ")[1:] {
		if strings.Count(st, `"`)%2 != 0 {
			t.Errorf("unbalanced quotes in stanza %q", strings.SplitN(st, "\n", 2)[0])
		}
	}
}

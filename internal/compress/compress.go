// Package compress writes compressed copies of setup.ini (setup.xz,
// setup.zst, setup.bz2), which setup.exe prefers over setup.ini.
package compress

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	dbzip2 "github.com/dsnet/compress/bzip2"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// Formats supported.
var Formats = []string{"xz", "zst", "bz2"}

// OutputName returns setup.<ext> next to inifile (setup.ini -> setup.xz).
func OutputName(inifile, format string) string {
	dir := filepath.Dir(inifile)
	base := strings.TrimSuffix(filepath.Base(inifile), ".ini")
	return filepath.Join(dir, base+"."+format)
}

// WriteCompressed compresses inifile into the given format, atomically.
func WriteCompressed(inifile, format string) (string, error) {
	out := OutputName(inifile, format)
	in, err := os.Open(inifile)
	if err != nil {
		return "", err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(out), ".tmp-"+filepath.Base(out)+"-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())

	var w io.WriteCloser
	switch format {
	case "xz":
		w, err = xz.NewWriter(tmp)
	case "zst":
		w, err = zstd.NewWriter(tmp, zstd.WithEncoderLevel(zstd.SpeedBestCompression))
	case "bz2":
		w, err = dbzip2.NewWriter(tmp, &dbzip2.WriterConfig{Level: dbzip2.BestCompression})
	default:
		err = fmt.Errorf("unknown format %q", format)
	}
	if err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := io.Copy(w, in); err != nil {
		tmp.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	return out, os.Rename(tmp.Name(), out)
}

// Package tarcheck determines whether a (compressed) tar archive is empty,
// following calm's tarfile_is_empty() heuristics.
package tarcheck

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/flate"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"

	"github.com/liuchang/mksetupini-go/internal/logx"
)

// ExceptionError names the Python exception class calm would have reported.
type ExceptionError struct {
	Name string
	Err  error
}

func (e *ExceptionError) Error() string { return e.Name + ": " + e.Err.Error() }

func readErr(err error) error { return &ExceptionError{"ReadError", err} }
func zstdErr(err error) error { return &ExceptionError{"ZstdError", err} }
func notImplemented() error {
	return &ExceptionError{"NotImplementedError", errors.New("unsupported compression")}
}

// IsEmpty mirrors calm.package.tarfile_is_empty.
func IsEmpty(fn string) bool {
	st, err := os.Stat(fn)
	if err != nil {
		logx.Error("exception %s while reading %s", "FileNotFoundError", fn)
		return false
	}
	size := st.Size()

	// report invalid files (smaller than the smallest possible compressed
	// file for any of the compressions we support)
	if size < 14 {
		logx.Error("tar archive %s is too small (%d bytes)", fn, size)
		return true
	}
	// sometimes compressed empty files are used rather than a compressed
	// empty tar archive
	if size <= 32 {
		return true
	}
	// assume anything over this size contains something
	if size > 1024 {
		return false
	}

	empty, err := HasNoMembers(fn)
	if err != nil {
		name := "Exception"
		var ee *ExceptionError
		if errors.As(err, &ee) {
			name = ee.Name
		}
		logx.Error("exception %s while reading %s", name, fn)
		logx.Debug("%v", err)
		return false
	}
	return empty
}

// HasNoMembers opens the archive and reports whether it has zero members.
func HasNoMembers(fn string) (bool, error) {
	data, err := os.ReadFile(fn)
	if err != nil {
		return false, readErr(err)
	}

	// compression selection follows xtarfile: by file extension
	ext := strings.TrimPrefix(filepath.Ext(fn), ".")
	var payload []byte
	switch ext {
	case "zst", "zstd", "tzst", "tzstd":
		dec, err := zstd.NewReader(nil)
		if err != nil {
			return false, zstdErr(err)
		}
		defer dec.Close()
		payload, err = dec.DecodeAll(data, nil)
		if err != nil {
			return false, zstdErr(err)
		}
		return autoTar(payload)
	case "gz", "bz2", "xz", "tar", "":
		return autoTar(data)
	default:
		return false, notImplemented()
	}
}

// autoTar mimics tarfile.open(mode='r'), which tries gzip, bzip2, xz/lzma
// and finally plain tar. As in CPython, a truncated gzip stream (EOFError)
// or corrupt deflate data (zlib.error) aborts the search instead of falling
// through to the next method.
func autoTar(data []byte) (bool, error) {
	// gzip
	if gr, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
		buf, rerr := readChunk(gr)
		var ce flate.CorruptInputError
		switch {
		case errors.Is(rerr, io.ErrUnexpectedEOF):
			return false, &ExceptionError{"EOFError", rerr}
		case errors.As(rerr, &ce):
			return false, &ExceptionError{"error", rerr}
		case rerr == nil:
			if empty, err := firstMember(bytes.NewReader(buf)); err == nil {
				return empty, nil
			}
		}
	}
	// bzip2
	if bytes.HasPrefix(data, []byte("BZh")) {
		if buf, err := readChunk(bzip2.NewReader(bytes.NewReader(data))); err == nil {
			if empty, err := firstMember(bytes.NewReader(buf)); err == nil {
				return empty, nil
			}
		}
	}
	// xz, or legacy lzma ("alone") format
	var xr io.Reader
	var err error
	if bytes.HasPrefix(data, []byte{0xfd, '7', 'z', 'X', 'Z', 0x00}) {
		xr, err = xz.NewReader(bytes.NewReader(data))
	} else {
		xr, err = lzma.NewReader(bufio.NewReader(bytes.NewReader(data)))
	}
	if err == nil {
		if buf, err := readChunk(xr); err == nil {
			if empty, err := firstMember(bytes.NewReader(buf)); err == nil {
				return empty, nil
			}
		}
	}
	// plain tar
	if empty, err := firstMember(bytes.NewReader(data)); err == nil {
		return empty, nil
	}
	return false, readErr(errors.New("file could not be opened successfully"))
}

// readChunk decompresses like CPython's buffered readers do for the first
// header read: up to 8 KiB, reporting any error met within that window.
func readChunk(r io.Reader) ([]byte, error) {
	const window = 8192
	buf := make([]byte, 0, window)
	tmp := make([]byte, window)
	for len(buf) < window {
		n, err := r.Read(tmp[:window-len(buf)])
		buf = append(buf, tmp[:n]...)
		if err == io.EOF {
			return buf, nil
		}
		if err != nil {
			return buf, err
		}
	}
	return buf, nil
}

// firstMember reads the first tar header. It returns (true, nil) for a valid
// archive with no members and an error when the stream is not a tar archive
// (including a zero-length stream, which Python reports as "empty file").
func firstMember(r io.Reader) (bool, error) {
	br := bufio.NewReader(r)
	if _, err := br.Peek(1); err != nil {
		return false, readErr(errors.New("empty file"))
	}
	tr := tar.NewReader(br)
	_, err := tr.Next()
	if err == io.EOF {
		return true, nil
	}
	if err != nil {
		return false, readErr(err)
	}
	return false, nil
}

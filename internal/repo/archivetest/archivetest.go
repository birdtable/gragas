// Package archivetest builds the gzipped tars the tests of a reader feed it,
// so no test file imports archive/tar or compress/gzip beside the archive's
// owner (arch.shared.8). A test imports it from _test.go files only.
package archivetest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"testing"
	"time"
)

// The type of an entry; a zero Type is a regular file.
const (
	Reg  = tar.TypeReg
	Link = tar.TypeSymlink
)

// Entry is one entry of a tar: its name, type, link target, mode and time,
// and the bytes a regular file holds.
type Entry struct {
	Name string
	Type byte
	Link string
	Mode int64
	Time time.Time
	Body []byte
}

// TarGz is the gzipped tar of entries, in order.
func TarGz(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Typeflag: e.Type, Name: e.Name, Linkname: e.Link, Mode: e.Mode, ModTime: e.Time, Size: int64(len(e.Body))}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(e.Body); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

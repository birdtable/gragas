package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"strings"

	"github.com/birdtable/go-files/confine"
)

// entry is one file of an archive.
type entry struct {
	Name string
	Mode int64
	Data []byte
}

// ReadArchive answers the entries of a gzipped tar that are not folders, by
// name, each with its bytes (none for a link). It writes nothing, and holds no
// name and no type: hatch release check, which runs before this, refuses an
// unsafe name and anything that is not a plain file or a folder.
func ReadArchive(data []byte) ([]entry, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out []entry
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		out = append(out, entry{Name: h.Name, Mode: h.Mode, Data: b})
	}
}

// safeName says whether name stays inside the folder it is unpacked into: a
// name of a file or folder below it, as go-files' confine.Local reads a path
// inside a root on every system.
func safeName(name string) bool {
	local, err := confine.Local(name)
	return err == nil && local != "."
}

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"path"
	"strings"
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
// relative, clean, slash-separated path that never climbs above it.
func safeName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return false
	}
	clean := path.Clean(name)
	return clean == name && clean != ".." && !strings.HasPrefix(clean, "../")
}

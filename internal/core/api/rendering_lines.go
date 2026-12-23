package coreapi

// A text page a checkout has written with CR LF is the page gragas wrote: its
// line ends are read alike, as a placed file's are, and every other byte
// counts. Other exported files are held byte for byte.

import (
	"path"

	"github.com/birdtable/gragas/internal/core/project"
)

// asWritten is data as it is compared with what gragas writes at name: a text
// page and the manifest with \n for each \r\n.
func asWritten(name string, data []byte) []byte {
	if ext := path.Ext(name); ext == ".md" || ext == ".html" || name == RenderingManifestFile {
		return project.OneLineEnd(data)
	}
	return data
}

// standingDigest is the digest a listed file stands at: written where it
// differs from it by line ends alone, else that of its bytes.
func standingDigest(name string, data []byte, written string) string {
	now := RenderingDigest(data)
	if now != written && RenderingDigest(asWritten(name, data)) == written {
		return written
	}
	return now
}

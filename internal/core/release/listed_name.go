package release

// A release held to a names list: what a release writes and what its tag
// holds go to people the list is not for.

import (
	"bytes"
	"strings"
)

// Unlisted holds the files of a release at paths, each read by read, to a names
// list. say is what hides the list's names in everything gragas prints, so a
// text it changes holds one; a nil say is no list, and nothing is asked. Every
// path is asked before the first file is read, and then the whole of each file
// that is text. One that is not, by the NUL its bytes hold and never by its
// name, is not judged, and unjudged counts them. The refusal says neither the
// name nor where it stands.
func Unlisted(paths []string, read func(at string) ([]byte, error), say func(string) string) (unjudged int, err error) {
	if say == nil {
		return 0, nil
	}
	for _, at := range paths {
		if holdsListed(at, say) {
			return 0, refuse(ListedName, "a name on the names list stands in the release")
		}
	}
	for _, at := range paths {
		data, err := read(at)
		if err != nil {
			return 0, err
		}
		if len(data) > MaxFile {
			return 0, refuse(FileNotPlain, "the release's %s holds %d bytes, over the %d a release file may, and is not read", cut(at), len(data), MaxFile)
		}
		if bytes.IndexByte(data, 0) >= 0 {
			unjudged++
			continue
		}
		if text := string(data); say(text) != text {
			return 0, refuse(ListedName, "a name on the names list stands in the release")
		}
	}
	return unjudged, nil
}

// holdsListed says whether the path at holds a listed name, as a whole or in
// one of its parts, the two ways a path is shown.
func holdsListed(at string, say func(string) string) bool {
	if say(at) != at {
		return true
	}
	for part := range strings.SplitSeq(at, "/") {
		if say(part) != part {
			return true
		}
	}
	return false
}

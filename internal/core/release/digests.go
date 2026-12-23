package release

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The bounds a release is read to. A file past one is refused, never read
// whole.
const (
	// MaxEntries is the most files a release may hold.
	MaxEntries = 20000
	// MaxFile is the most bytes one file of a release may hold.
	MaxFile = 16 << 20
)

// List is the files of a release's tree, as the fetch lists them: each file
// of the tag, but the list itself, by the lowercase hex of its digest, in
// strict byte order of path.
type List struct {
	// Contract is the contract version, "major.minor". Decides: a major
	// this engine does not read ends not ready.
	Contract string
	// MinEngine is the oldest gragas the rulebook table says reads the release,
	// as it is written there; "" where it asks for none. Decides: init and upgrade refuse the release under an
	// older build.
	MinEngine string
	// Files is every file of the tag but the list, in byte order of path.
	// Decides: the tag holds these files and no other, each with its digest.
	Files []Entry
	// FormBytes is the bytes of the file Form names, the rulebook table, held to the digest of the walk that gave the
	// fingerprint, so that file is read once and used as it was judged; nil
	// from a list made with no walk.
	FormBytes []byte
}

// Entry is one file of the tree: a path and its digest.
type Entry struct {
	// Path is slash-separated and relative to the tag's root. Decides.
	Path string
	// Digest is the lowercase hex of the file's sha256. Decides.
	Digest string
}

// clip is s for a message: its words within 80 bytes, so a line of a hostile
// list never fills the terminal.
func clip(s string) string { return model.CutWords(s, 80, clipMark) }

// clipMark follows a word clip has cut.
const clipMark = "..."

// clipped is whether s can be a word clip has cut. How long it is says nothing:
// a word of broken characters is cut shorter.
func clipped(s string) bool { return strings.HasSuffix(s, clipMark) }

// isHex64 is whether s is 64 lowercase hex digits.
func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

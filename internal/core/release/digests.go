package release

import "strings"

// The bounds a release is read to. A file past one is refused, never read
// whole.
const (
	// MaxEntries is the most files a release may hold.
	MaxEntries = 20000
	// MaxFile is the most bytes one file of a release may hold.
	MaxFile = 16 << 20
)

// List is the files of a release's tree, as the fetch lists them: the format and contract versions the
// release was written in, and each file of the tag, but the list itself, by
// the lowercase hex of its digest, in strict byte order of path.
type List struct {
	// Format is the format version the release was written in. Decides:
	// a version this engine does not read ends not ready.
	Format int
	// Contract is the contract version, "major.minor". Decides: a major
	// this engine does not read ends not ready.
	Contract string
	// Files is every file of the tag but the list, in byte order of path.
	// Decides: the tag holds these files and no other, each with its digest.
	Files []Entry
	// Bundle is the bundle as the tree's check parsed it, from the bytes
	// whose digest Files gives it, so one read parses it once; nil from a list
	// that was not made from the tree.
	Bundle any
	// FormBytes is the bytes of the file Form names, the bundle or else the
	// rulebook table, held to the digest of the walk that gave the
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

// clip is at most 80 bytes of s, for a message, so a line of a hostile
// list never fills the terminal.
func clip(s string) string {
	const most = 80
	if len(s) <= most {
		return s
	}
	cut := most
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + clipMark
}

// clipMark follows a word clip has cut.
const clipMark = "..."

// clipped is whether s can be a word clip has cut. How long it is says nothing:
// a word of broken characters is cut shorter.
func clipped(s string) bool { return strings.HasSuffix(s, clipMark) }

// contractForm is whether c is a contract version, major.minor, each a whole
// number written with no sign and no leading zero.
func contractForm(c string) bool {
	major, minor, dot := strings.Cut(c, ".")
	return dot && wholeNumber(major) && wholeNumber(minor)
}

// wholeNumber is whether s is a whole number written with no sign, no leading
// zero and no more than nine digits, so it fits any int.
func wholeNumber(s string) bool {
	return s != "" && len(s) <= 9 && (len(s) == 1 || s[0] != '0') && strings.Trim(s, "0123456789") == ""
}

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

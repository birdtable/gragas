package release

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ListPath is where a release holds its digest list, relative to the tag's
// root: every other file of the tag by its digest, written at release.
const ListPath = "release/digests.txt"

// ListVersion is the version of the digest list's own format this engine
// reads, the number on its first line.
const ListVersion = 1

// The bounds a release is read to. A file past one is refused, never read
// whole.
const (
	// MaxList is the most bytes the digest list may hold.
	MaxList = 4 << 20
	// MaxEntries is the most files the digest list may name.
	MaxEntries = 20000
	// MaxFile is the most bytes one listed file may hold.
	MaxFile = 16 << 20
)

// List is a digest list as read: the format and contract versions the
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
}

// Entry is one line of the list: a path and its digest.
type Entry struct {
	// Path is slash-separated and relative to the tag's root. Decides.
	Path string
	// Digest is the lowercase hex of the file's sha256. Decides.
	Digest string
}

// ParseList reads a digest list. The format, which docs/architecture.md
// holds in prose, is lines each ended by "\n" and no other byte: the first
// "gragas-digests 1", then "format <n>" and "contract <major>.<minor>",
// then one line a file, "<64 lowercase hex>  <path>", two spaces between.
// Paths are in strict byte order, so none is named twice. A path is
// slash-separated, clean and relative, names no ".git" and not the list
// itself, and holds no backslash, colon, space at either end or control
// character. Anything else, a blank line or a carriage return included, is
// refused with the line it is on. A list of a newer first line ends not ready.
func ParseList(data []byte) (List, error) {
	if len(data) > MaxList {
		return List{}, refuse(ListMalformed, "%s holds %d bytes, over the %d a digest list may", ListPath, len(data), MaxList)
	}
	if !validText(data) {
		return List{}, refuse(ListMalformed, "%s is not UTF-8 text", ListPath)
	}
	if len(data) == 0 {
		return List{}, refuse(ListMalformed, "%s is empty: its first line is %q", ListPath, header(ListVersion))
	}
	if data[len(data)-1] != '\n' {
		return List{}, refuse(ListMalformed, "%s does not end in a line break, so its last line may be cut short", ListPath)
	}
	lines := strings.Split(string(data[:len(data)-1]), "\n")
	if err := listHeader(lines[0]); err != nil {
		return List{}, err
	}
	var out List
	if len(lines) < 3 {
		return List{}, refuse(ListMalformed, "%s ends before its format and contract lines", ListPath)
	}
	n, err := formatLine(lines[1])
	if err != nil {
		return List{}, err
	}
	out.Format = n
	c, err := contractLine(lines[2])
	if err != nil {
		return List{}, err
	}
	out.Contract = c
	if len(lines)-3 > MaxEntries {
		return List{}, refuse(ListMalformed, "%s names %d files, over the %d a release may hold", ListPath, len(lines)-3, MaxEntries)
	}
	out.Files = make([]Entry, 0, len(lines)-3)
	for i, l := range lines[3:] {
		at := i + 4
		e, err := entryLine(l, at)
		if err != nil {
			return List{}, err
		}
		if k := len(out.Files); k > 0 {
			prev := out.Files[k-1].Path
			switch {
			case e.Path == prev:
				return List{}, refuse(ListMalformed, "%s:%d: %s is named twice", ListPath, at, e.Path)
			case e.Path < prev:
				return List{}, refuse(ListMalformed, "%s:%d: %s comes after %s, out of byte order", ListPath, at, e.Path, prev)
			}
		}
		out.Files = append(out.Files, e)
	}
	return out, nil
}

func header(v int) string { return "gragas-digests " + strconv.Itoa(v) }

// listHeader holds the first line to "gragas-digests 1". A whole number
// above it is a list newer than this engine, not ready; anything else is
// refused.
func listHeader(l string) error {
	if l == header(ListVersion) {
		return nil
	}
	rest, ok := strings.CutPrefix(l, "gragas-digests ")
	if n, err := wholeNumber(rest); ok && err == nil && n > ListVersion {
		return &NotReady{What: "digest list", Theirs: rest, Ours: strconv.Itoa(ListVersion),
			Msg: ListPath + " is version " + rest + " of the digest list, and this engine reads version " + strconv.Itoa(ListVersion) + ": not ready"}
	}
	return refuse(ListMalformed, "%s:1: the first line is %q, not %q", ListPath, clip(l), header(ListVersion))
}

func formatLine(l string) (int, error) {
	rest, ok := strings.CutPrefix(l, "format ")
	n, err := wholeNumber(rest)
	if !ok || err != nil || n < 1 {
		return 0, refuse(ListMalformed, "%s:2: the second line is %q, not \"format\" and a whole number from 1", ListPath, clip(l))
	}
	return n, nil
}

func contractLine(l string) (string, error) {
	rest, ok := strings.CutPrefix(l, "contract ")
	major, minor, dot := strings.Cut(rest, ".")
	if _, err := wholeNumber(major); !ok || !dot || err != nil {
		return "", refuse(ListMalformed, "%s:3: the third line is %q, not \"contract\" and a version major.minor", ListPath, clip(l))
	}
	if _, err := wholeNumber(minor); err != nil {
		return "", refuse(ListMalformed, "%s:3: the third line is %q, not \"contract\" and a version major.minor", ListPath, clip(l))
	}
	return rest, nil
}

// wholeNumber reads a whole number written with no sign, no leading zero
// and no more than nine digits, so it fits any int.
func wholeNumber(s string) (int, error) {
	if s == "" || len(s) > 9 || (len(s) > 1 && s[0] == '0') || strings.Trim(s, "0123456789") != "" {
		return 0, strconv.ErrSyntax
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("read the number: %w", err)
	}
	return n, nil
}

func entryLine(l string, at int) (Entry, error) {
	sum, p, ok := strings.Cut(l, "  ")
	if !ok || !isHex64(sum) {
		return Entry{}, refuse(ListMalformed, "%s:%d: %q is not a digest of 64 lowercase hex digits, two spaces and a path", ListPath, at, clip(l))
	}
	if why := pathFault(p); why != "" {
		return Entry{}, refuse(ListMalformed, "%s:%d: the path %q %s", ListPath, at, clip(p), why)
	}
	return Entry{Path: p, Digest: sum}, nil
}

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

// pathFault is why p cannot name a file of the tag, or "": it must stay in
// the tag, be clean, slash-separated and relative, and name neither the list
// nor anything of .git.
func pathFault(p string) string {
	switch {
	case p == "":
		return "is empty"
	case strings.HasPrefix(p, "/"):
		return "is absolute, and leaves the tag"
	case strings.ContainsAny(p, `\:`):
		return "holds a backslash or a colon, which some systems read as a separator or a drive, and may leave the tag"
	case p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, "/../") || strings.HasSuffix(p, "/.."):
		return "climbs, and leaves the tag"
	case slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return part == "" || part == "." }):
		return "is not clean"
	case strings.IndexFunc(p, unicode.IsControl) >= 0:
		return "holds a control character"
	case strings.TrimSpace(p) != p || strings.Contains(p, " /") || strings.Contains(p, "/ "):
		return "has a space at an end of a part"
	case p == ".git" || strings.HasPrefix(p, ".git/"):
		return "names .git, which a release never holds"
	case p == ListPath:
		return "is the digest list itself, which no line names"
	}
	return ""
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
	return s[:cut] + "..."
}

// MarshalList writes l in the format ParseList reads. The release writer
// will call it; the tests build their tagged fixtures with it, and a fuzz
// target holds the two to each other.
func MarshalList(l List) []byte {
	var b bytes.Buffer
	b.WriteString(header(ListVersion) + "\n")
	b.WriteString("format " + strconv.Itoa(l.Format) + "\n")
	b.WriteString("contract " + l.Contract + "\n")
	for _, e := range l.Files {
		b.WriteString(e.Digest + "  " + e.Path + "\n")
	}
	return b.Bytes()
}

// validText is whether data is UTF-8 throughout.
func validText(data []byte) bool {
	return strings.ToValidUTF8(string(data), "") == string(data)
}

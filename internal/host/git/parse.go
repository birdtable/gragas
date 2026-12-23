package git

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// maxRev is the longest revision this adapter runs.
const maxRev = 255

// parseRev checks a caller's revision on its parsed form and answers it as a
// value for a slot: 1 to 255 bytes of printable ASCII, no space, not
// starting with - or / or ., and none of what makes a name more than a
// name: .., @{, //, /., a backslash, ~ ^ : ? * [, or an end in /, . or
// .lock. A tag, a branch name and a full object name pass. It is run again
// by run at the slot.
func parseRev(s string) (value, error) {
	if s == "" || len(s) > maxRev {
		return value{}, fmt.Errorf("%w: %d bytes", errBadRev, len(s))
	}
	for i := range len(s) {
		if c := s[i]; c <= ' ' || c >= 0x7f || strings.IndexByte(`\~^:?*[`, c) >= 0 {
			return value{}, fmt.Errorf("%w: %q holds %q", errBadRev, s, c)
		}
	}
	switch {
	case strings.HasPrefix(s, "-"), strings.HasPrefix(s, "/"), strings.HasPrefix(s, "."):
		return value{}, fmt.Errorf("%w: %q starts with %q", errBadRev, s, s[0])
	case strings.Contains(s, ".."), strings.Contains(s, "@{"), strings.Contains(s, "//"), strings.Contains(s, "/."):
		return value{}, fmt.Errorf("%w: %q", errBadRev, s)
	case strings.HasSuffix(s, "/"), strings.HasSuffix(s, "."), strings.HasSuffix(s, ".lock"):
		return value{}, fmt.Errorf("%w: %q ends as no name does", errBadRev, s)
	}
	return value{kind: kindRev, text: s}, nil
}

// parseOID checks an object name: 40 or 64 lower-case hexadecimal digits,
// SHA-1's or SHA-256's.
func parseOID(say func(string) string, s string) (value, error) {
	if len(s) != 40 && len(s) != 64 {
		return value{}, fmt.Errorf("%q is no object name: %d digits", clip(say, []byte(s)), len(s))
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return value{}, fmt.Errorf("%q is no object name", clip(say, []byte(s)))
		}
	}
	return value{kind: kindOID, text: s}, nil
}

// parseOIDLine reads one object name ended by a newline, and nothing else.
func parseOIDLine(say func(string) string, out []byte) (value, error) {
	line, ok := bytes.CutSuffix(out, []byte{'\n'})
	if !ok || bytes.IndexByte(line, '\n') >= 0 {
		return value{}, fmt.Errorf("%q is not one line", clip(say, out))
	}
	return parseOID(say, string(line))
}

// checkPath holds a path of a tree to what model.Entry promises, and more:
// relative and slash-separated, UTF-8, no empty, "." or ".." part, no part
// that is .git in any case, and no control character or backslash, which
// a terminal or another system would read as more than a name.
func checkPath(say func(string) string, p string) error {
	if p == "" || len(p) > 4096 || !utf8.ValidString(p) {
		return fmt.Errorf("%w: %q", errBadPath, clip(say, []byte(p)))
	}
	for _, r := range p {
		if unicode.IsControl(r) || r == '\\' {
			return fmt.Errorf("%w: %q holds %q", errBadPath, p, r)
		}
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return fmt.Errorf("%w: %q", errBadPath, p)
		}
	}
	return nil
}

// entry is one regular file, symbolic link or submodule of a tree or the
// index.
type entry struct {
	path string
	oid  value
	size int64
	exec bool
	// link is mode 120000, git's own mode field: a symbolic link, whose
	// size is the length of the path it names.
	link bool
	// gitlink is mode 160000: a submodule, the commit it names in oid and
	// no size. Only Commit reads one, to refuse a file written over it or
	// below it; every listing leaves it out.
	gitlink bool
}

func (e entry) model() model.Entry {
	return model.Entry{Path: e.path, Size: e.size, Exec: e.exec, Link: e.link, Submodule: e.gitlink, Object: e.oid.text}
}

// fileMode is the tree's mode field of e, as git writes it: 160000 for a
// submodule, 120000 for a link, 100755 for a file it runs, 100644 for any
// other.
func (e entry) fileMode() string {
	switch {
	case e.gitlink:
		return "160000"
	case e.link:
		return "120000"
	case e.exec:
		return "100755"
	}
	return "100644"
}

// parseSize reads a blob's size: decimal digits, no sign, no leading zero.
func parseSize(s string) (int64, error) {
	if s == "" || len(s) > 18 || s[0] == '0' && len(s) > 1 {
		return 0, fmt.Errorf("%q is no size", s)
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("%q is no size", s)
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse int: %w", err)
	}
	return n, nil
}

// records splits NUL-ended records; output not ended by NUL is an error.
func records(out []byte) ([][]byte, error) {
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, errors.New("a record is not ended by NUL")
	}
	return bytes.Split(out[:len(out)-1], []byte{0}), nil
}

// fileOf reads the fields every listing shares, a mode, an object name and a
// size, and answers the entry when the mode is a regular file's, a link's
// (120000) or a submodule's (160000), the link and the submodule marked so.
// Only a submodule's size is "-", and its entry's size is 0.
func fileOf(say func(string) string, mode, oid, size, path string, width *int) (entry, error) {
	v, err := parseOID(say, oid)
	if err != nil {
		return entry{}, err
	}
	if *width == 0 {
		*width = len(v.text)
	}
	if len(v.text) != *width {
		return entry{}, errors.New("the object names are of two lengths")
	}
	if err := checkPath(say, path); err != nil {
		return entry{}, err
	}
	if mode == "160000" {
		if size != "-" {
			return entry{}, fmt.Errorf("the submodule %q has a size", path)
		}
		return entry{path: path, oid: v, gitlink: true}, nil
	}
	n, err := parseSize(size)
	if err != nil {
		return entry{}, err
	}
	switch mode {
	case "100644", "100755":
		return entry{path: path, oid: v, size: n, exec: mode == "100755"}, nil
	case "120000":
		return entry{path: path, oid: v, size: n, link: true}, nil
	}
	return entry{}, fmt.Errorf("the mode %q is no mode of a file", mode)
}

// parseTree reads what tree-files prints: records of "mode type object
// size" with the size padded by spaces, a tab and the path, each ended by
// NUL. -z is what leaves the path unquoted in this form; --format's %(path)
// quotes it whatever -z says, so the listing is not read with --format. It answers the regular
// files, the links and the submodules, in git's order.
//
// git's order is the paths' bytes, each path after the one before it, and
// every lookup in a listing searches it so. A listing out of that order, a
// hand-made tree's, is refused, naming the first path out of place: a search
// would miss what it holds, and a Commit would write over a link it never
// found.
func parseTree(say func(string) string, out []byte) ([]entry, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	var files []entry
	width := 0
	for _, rec := range recs {
		head, path, ok := strings.Cut(string(rec), "\t")
		f := strings.Fields(head)
		if !ok || len(f) != 4 {
			return nil, fmt.Errorf("%q is no record of a tree", clip(say, rec))
		}
		if want := map[string]string{"100644": "blob", "100755": "blob", "120000": "blob", "160000": "commit"}[f[0]]; want == "" || f[1] != want {
			return nil, fmt.Errorf("the mode %q and the type %q are no file of a tree", f[0], f[1])
		}
		e, err := fileOf(say, f[0], f[2], f[3], path, &width)
		if err != nil {
			return nil, err
		}
		if n := len(files); n > 0 && files[n-1].path >= e.path {
			return nil, fmt.Errorf("the tree lists %q after %q, out of git's order", clip(say, []byte(e.path)), clip(say, []byte(files[n-1].path)))
		}
		files = append(files, e)
	}
	return files, nil
}

// parsePath checks a path for a slot: absolute and clean on this system,
// UTF-8, at most 4096 bytes, and no control character, which an argv or
// a config value would carry as more than a name.
func parsePath(say func(string) string, s string) (value, error) {
	if s == "" || len(s) > 4096 || !utf8.ValidString(s) || !filepath.IsAbs(s) || filepath.Clean(s) != s {
		return value{}, fmt.Errorf("%w: %q is not an absolute, clean path", errBadPath, clip(say, []byte(s)))
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return value{}, fmt.Errorf("%w: %q holds %q", errBadPath, s, r)
		}
	}
	return value{kind: kindPath, text: s}, nil
}

// parseTag checks the name of a tag on its parsed form: a revision as
// parseRev holds one, that is not HEAD and does not start with refs/, so
// it names one tag and never a ref of another kind.
func parseTag(s string) (value, error) {
	r, err := parseRev(s)
	if err != nil {
		return value{}, err
	}
	if s == "HEAD" || strings.HasPrefix(s, "refs/") || s == "@" {
		return value{}, fmt.Errorf("%w: %q is no tag name", errBadRev, s)
	}
	return value{kind: kindTag, text: r.text}, nil
}

// valueKind is what a value was checked as.
type valueKind int

const (
	kindRev valueKind = iota + 1
	kindOID
	kindPath
	kindTag
	kindURL
	kindHelper
	kindSSH
)

// value is a caller's or git's value for a slot, made only by a parse
// function of this package (parse.go, shell.go), and checked again by
// gitrun at the slot, as a value of the slot's kind (verbs.go).
type value struct {
	kind valueKind
	text string
}

// entryOf is e, an entry gitrun listed, as this adapter's. gitrun holds
// e's path and object to its own rules, and they are checked here again.
func entryOf(say func(string) string, e gitrun.Entry) (entry, error) {
	oid, err := parseOID(say, e.Object)
	if err != nil {
		return entry{}, err
	}
	if err := checkPath(say, e.Path); err != nil {
		return entry{}, err
	}
	return entry{path: e.Path, oid: oid, size: e.Size, exec: e.Exec, link: e.Link, gitlink: e.Submodule}, nil
}

// clip is b for an error: its words within 80 bytes, and "..." where one is
// left out. say, the adapter's Config.Say, is laid on the words before they are
// cut; nil says them as they are.
func clip(say func(string) string, b []byte) string {
	s := string(b)
	if say != nil {
		s = say(s)
	}
	return model.CutWords(s, 80, "...")
}

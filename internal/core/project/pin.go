package project

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// PinFormat is the newest version of the pin file this gragas reads.
const PinFormat = 3

// pinKeys are the keys every pin holds, in the order a missing one is named.
func pinKeys() []string { return []string{"rulebook", "source", "parts", "format"} }

// releaseKeys are the keys pin format 2 adds, both or neither: the release a
// pin follows and the hash its tree must have.
func releaseKeys() []string { return []string{"version", "content_hash"} }

// declaredKeys are the keys pin format 3 adds, each on its own: the kinds
// the project declares (spec 16.2) and the fingerprint of the key its
// releases are signed with, written key as the spec's pins write it.
func declaredKeys() []string { return []string{"kinds", "key"} }

// keysOf is the keys a pin of format n may hold.
func keysOf(n int64) []string {
	switch {
	case n < 2:
		return pinKeys()
	case n == 2:
		return append(pinKeys(), releaseKeys()...)
	}
	return slices.Concat(pinKeys(), releaseKeys(), declaredKeys())
}

// hashPrefix starts a content hash: t2, the format of go-files' treesum,
// whose digest a pin holds as treesum gives it (the sha256 of the tree's
// listing). A digest of another format is refused, so a newer treesum format
// is a pin format of its own.
const hashPrefix = "t2:"

// PinError is a pin refused: a Finding, its file, the line (0 for the whole
// file) and what is wrong.
type PinError struct{ Finding }

func (e *PinError) Error() string { return e.String() }

// CopyRefused is a PinError for a release copy in the cache that is not the
// one the pin or the lock names: its tree's sum is not the pin's
// content_hash, or the lock's digest refuses it. The copy changed after it
// was fetched, or the file names another tree. A command that reads the
// release says it as a pin refused; upgrade, which moves the lock, ends
// refused on it (spec 15.4).
type CopyRefused struct{ PinError }

// Unwrap is the PinError, so a reader that knows only a pin refused finds it.
func (e *CopyRefused) Unwrap() error { return &e.PinError }

// PinNotReady is a pin written in a format newer than this gragas reads. It
// names both, and the line of the format key.
type PinNotReady struct {
	Path  string
	Line  int
	Found int64
	Reads int
}

func (e *PinNotReady) Error() string {
	return fmt.Sprintf("%s:%d: the pin is format %d, and this gragas reads pin format %d: install a gragas that reads pin format %d", e.Path, e.Line, e.Found, e.Reads, e.Found)
}

// ParsePin reads a project's pin: file is its path, for the refusals, and
// data its bytes. It is read strictly (ordered.ParseStrict: no anchor, alias,
// merge key or tag, and no key written twice), and every fault is refused as
// "path:line: message" in a *PinError. No fault answers a pin with a nil error.
//
// A format key is judged first, by ordered.Version, since a newer file's
// other keys are not this reader's to judge: a format newer than PinFormat is
// a *PinNotReady naming both, and one below 1 or not a whole number is
// refused. Then each key the pin holds beside those of its format is refused
// by name: format 1 holds four keys, format 2 adds version and content_hash,
// and format 3 adds kinds and key (a pin with no format key is judged by the
// newest). Then a missing key, format among them, which is never read as
// format 1. Then each key's value: rulebook a name, parts a list of at least
// one name, and source a folder of the repository (sourceFault), or, with a
// version, where the release is fetched from (releaseValues); kinds a list
// of names, none twice, and key a fingerprint, with a version alone. Whether
// a path written in source is absolute on this system is names' to answer
// (port.FileNames.Absolute), and names is asked nothing else: no file is read.
func ParsePin(names port.FileNames, file string, data []byte) (model.Pin, error) {
	pin, _, err := pinReader{file: file, names: names}.parse(data)
	return pin, err
}

// parse reads data as a pin, with r's file and its first-pin leave.
func (r pinReader) parse(data []byte) (model.Pin, pinReader, error) {
	v, err := ordered.ParseStrict(data)
	if se, ok := errors.AsType[*ordered.SyntaxError](err); ok {
		return model.Pin{}, r, r.refuse(se.Line, "%s", strings.TrimPrefix(se.Detail, fmt.Sprintf("line %d: ", se.Line)))
	} else if err != nil {
		return model.Pin{}, r, r.refuse(0, "%v", err)
	}
	if v == nil {
		return model.Pin{}, r, r.refuse(0, "is empty: a pin holds %s", keyList())
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		return model.Pin{}, r, r.refuse(1, "is not a mapping: a pin holds %s", keyList())
	}
	r.doc = doc
	if err := r.keys(); err != nil {
		return model.Pin{}, r, err
	}
	pin, err := r.values()
	if err != nil {
		return model.Pin{}, r, err
	}
	return pin, r, nil
}

// pinReader is one pin being read: its path, for the refusals, and its
// mapping once parsed. first is whether a version with no content_hash is
// read, as a first pin, whose hash fetch says: only fetch reads one so.
// names answers whether a release's path is absolute (releaseSource).
type pinReader struct {
	file  string
	doc   *ordered.Map
	first bool
	names port.FileNames
}

func (r pinReader) refuse(line int, format string, args ...any) error {
	return &PinError{Finding{Path: r.file, Line: line, Msg: fmt.Sprintf(format, args...)}}
}

// line is the line of key k, or of the mapping when k is not there.
func (r pinReader) line(k string) int {
	if l := r.doc.KeyLine(k); l > 0 {
		return l
	}
	return max(r.doc.Line, 1)
}

// keys judges a present format, then the keys beside the four, then a missing
// one, in that order.
func (r pinReader) keys() error {
	if format, ok := r.doc.Get("format"); ok {
		n, is := ordered.Version(format, PinFormat)
		switch is {
		case ordered.VersionNotWhole:
			return r.refuse(r.line("format"), "format must be a whole number, %d, and it is %s", PinFormat, ordered.Repr(format))
		case ordered.VersionBelowOne:
			return r.refuse(r.line("format"), "format %d is not a pin format: write format: %d", n, PinFormat)
		case ordered.VersionNewer:
			return &PinNotReady{Path: r.file, Line: r.line("format"), Found: n, Reads: PinFormat}
		case ordered.VersionRead:
		}
	}
	// The format chooses which keys the pin may hold. Its answer is taken
	// without its error only because the check above has already refused or
	// stopped every format this gragas does not read: keep this below it.
	format := int64(PinFormat)
	if v, ok := r.doc.Get("format"); ok {
		format, _ = ordered.Version(v, PinFormat)
	}
	for _, k := range r.doc.Keys() {
		if !slices.Contains(keysOf(format), k) {
			return r.refuse(r.line(k), "%s is not a key of the pin: %s", k, formatKeys(format))
		}
	}
	for _, k := range pinKeys() {
		if _, ok := r.doc.Get(k); !ok {
			return r.refuse(r.line(""), "has no %s key: a pin holds %s", k, keyList())
		}
	}
	return nil
}

// values judges each key's value, once keys has passed: format is then a
// version this gragas reads.
func (r pinReader) values() (model.Pin, error) {
	rulebook, ok := r.doc.Val("rulebook").(string)
	switch {
	case !ok:
		return model.Pin{}, r.refuse(r.line("rulebook"), "rulebook must be the rulebook's name, a string, and it is %s", ordered.Repr(r.doc.Val("rulebook")))
	case strings.TrimSpace(rulebook) == "":
		return model.Pin{}, r.refuse(r.line("rulebook"), "rulebook is empty: write the rulebook's name")
	}
	source, ok := r.doc.Val("source").(string)
	if !ok {
		return model.Pin{}, r.refuse(r.line("source"), "source must be a folder of the repository or where a release is fetched from, a string, and it is %s", ordered.Repr(r.doc.Val("source")))
	}
	if why := secretFault(source); why != "" {
		return model.Pin{}, r.refuse(r.line("source"), "source %s: the pin names where a secret is asked for, never the secret, so source is not shown", why)
	}
	version, hash, err := r.releaseValues(source)
	if err != nil {
		return model.Pin{}, err
	}
	parts, err := r.parts()
	if err != nil {
		return model.Pin{}, err
	}
	kinds, err := r.kinds()
	if err != nil {
		return model.Pin{}, err
	}
	key, err := r.key(version)
	if err != nil {
		return model.Pin{}, err
	}
	format, _ := ordered.Version(r.doc.Val("format"), PinFormat)
	return model.Pin{Rulebook: rulebook, Source: source, Parts: parts, Format: int(format), Version: version, ContentHash: hash, Kinds: kinds, KeyFingerprint: key}, nil
}

// kinds is the pin's list of kinds, nil when it names none: each a name,
// none blank and none twice.
func (r pinReader) kinds() ([]string, error) {
	v, ok := r.doc.Get("kinds")
	if !ok {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, r.refuse(r.line("kinds"), "kinds must be a list of kind names, and it is %s", ordered.Repr(v))
	}
	kinds := make([]string, 0, len(list))
	for i, k := range list {
		name, ok := k.(string)
		switch {
		case !ok:
			return nil, r.refuse(r.line("kinds"), "kind %d must be a kind's name, a string, and it is %s", i+1, ordered.Repr(k))
		case strings.TrimSpace(name) == "":
			return nil, r.refuse(r.line("kinds"), "kind %d is empty: write the kind's name", i+1)
		case slices.Contains(kinds, name):
			return nil, r.refuse(r.line("kinds"), "kinds names %s twice", name)
		}
		kinds = append(kinds, name)
	}
	if len(kinds) == 0 {
		return nil, nil
	}
	return kinds, nil
}

// key is the fingerprint of the key the pinned release is signed with, ""
// when the pin names none. Only a pin with a version names one: a folder of
// the repository is not signed.
func (r pinReader) key(version string) (string, error) {
	v, ok := r.doc.Get("key")
	if !ok {
		return "", nil
	}
	if version == "" {
		return "", r.refuse(r.line("key"), "has key and no version: a key's fingerprint verifies a release, and a folder of the repository is not signed; write the version, or take key out")
	}
	s, ok := v.(string)
	if !ok || !canon.IsFingerprint(s) {
		return "", r.refuse(r.line("key"), "key must be the fingerprint of the key the release is signed with, %s and 43 characters of base64, as gragas prints it, and it is %s", canon.FingerprintPrefix, ordered.Repr(v))
	}
	return s, nil
}

// releaseValues judges source with version and content_hash, the two keys
// that come both or neither. With neither, source is a folder of the
// repository (sourceFault). With both, version is a semantic version written
// whole, major.minor.patch with no build and no v (the tag is v and the
// version), content_hash is treesum's digest, t2: and 64 lowercase
// hex digits, and source is one of the three forms a release is fetched
// from (releaseSource): an https:// or ssh:// URL, or an absolute, clean path.
func (r pinReader) releaseValues(source string) (version, hash string, err error) {
	_, hasVersion := r.doc.Get("version")
	_, hasHash := r.doc.Get("content_hash")
	switch {
	case hasVersion && !hasHash && !r.first:
		return "", "", r.refuse(r.line("version"), "has version and no content_hash: a pinned release names the hash of its tree, %s and 64 hex digits", hashPrefix)
	case hasHash && !hasVersion:
		return "", "", r.refuse(r.line("content_hash"), "has content_hash and no version: write the version of the release the hash is of")
	case !hasVersion:
		if why := sourceFault(source); why != "" {
			return "", "", r.refuse(r.line("source"), "source %q %s", source, why)
		}
		return "", "", nil
	}
	version, ok := r.doc.Val("version").(string)
	switch {
	case !ok:
		return "", "", r.refuse(r.line("version"), "version must be a semantic version, a string, and it is %s", ordered.Repr(r.doc.Val("version")))
	case strings.HasPrefix(version, "v"):
		return "", "", r.refuse(r.line("version"), "version %q starts with v: write the version alone, as %s; its tag is v and the version", version, strings.TrimPrefix(version, "v"))
	case !model.VersionWhole(version):
		return "", "", r.refuse(r.line("version"), "version %q is not a semantic version: write it as major.minor.patch, as 1.0.0", version)
	}
	if hasHash {
		hash, ok = r.doc.Val("content_hash").(string)
		if !ok {
			return "", "", r.refuse(r.line("content_hash"), "content_hash must be %s and 64 hex digits, a string, and it is %s", hashPrefix, ordered.Repr(r.doc.Val("content_hash")))
		}
		if !contentHash(hash) {
			return "", "", r.refuse(r.line("content_hash"), "content_hash %q is not %s and 64 lowercase hex digits", hash, hashPrefix)
		}
	}
	switch {
	case source == "":
		return "", "", r.refuse(r.line("source"), "source is empty: write where the release is fetched from, a git host, a mirror or a path")
	case sourceFault(source) == "":
		return "", "", r.refuse(r.line("source"), "source %q is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version and content_hash out", source)
	case !r.releaseSource(source):
		return "", "", r.refuse(r.line("source"), "source %q is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::", source)
	}
	return version, hash, nil
}

// releaseSource is whether source has one of the three forms a release is
// fetched from, the forms the Remote adapter takes (port.Medium.Release): an
// https:// or ssh:// URL, or a path that is absolute on this system, as the
// FileNames port answers (port.FileNames.Absolute), whose rest past its first slash is a
// clean slash path (fs.ValidPath: no empty, . or .. step, no slash at the
// end) with no colon. What comes before that slash is the root as this system
// spells it, nothing on one and a volume on another, and is that port's to
// judge, never this package's: no system's form is written here. So a doubled
// slash at the start, where some system names a share or a device, is no
// clean rest and is refused. No form holds :: (a transport helper's name) or a
// control character.
// Anything else, http://, file://, a <name>:: helper, host:path or a relative
// path, is refused here at the pin's line. The adapter stays the full judge of
// a URL's parts when it fetches.
func (r pinReader) releaseSource(source string) bool {
	if strings.IndexFunc(source, unicode.IsControl) >= 0 || strings.Contains(source, "::") {
		return false
	}
	for _, scheme := range []string{"https://", "ssh://"} {
		if rest, ok := strings.CutPrefix(source, scheme); ok {
			host, _, _ := strings.Cut(rest, "/")
			return host != ""
		}
	}
	_, rest, rooted := strings.Cut(source, "/")
	return rooted && rest != "." && fs.ValidPath(rest) && !strings.Contains(rest, ":") && r.names.Absolute(source)
}

// secretFault is which part of a URL in source holds what only a secret
// would, "" when none does: a user part in an https:// URL, a password in a
// URL of any scheme, or a query, a fragment or a percent sign in a URL
// (where a token is written, or a secret is spelled out of sight), which no
// release URL holds, as the Remote adapter's own parse refuses. It is
// judged before any refusal quotes source, and its answer names the part,
// never the text, so no line ever shows the secret.
func secretFault(source string) string {
	scheme, rest, ok := strings.Cut(source, "://")
	if !ok {
		return ""
	}
	if strings.ContainsAny(rest, "?#%") {
		return "holds a query, a fragment or a percent sign in its URL, which a release URL never does"
	}
	authority, _, _ := strings.Cut(rest, "/")
	user, _, has := strings.Cut(authority, "@")
	switch {
	case !has:
		return ""
	case strings.Contains(user, ":"):
		return "holds a password in its URL's user part"
	case scheme == "https":
		return "names a user in an https:// URL, which only an ssh:// URL may"
	}
	return ""
}

// contentHash is whether h is hashPrefix and 64 lowercase hex digits.
func contentHash(h string) bool {
	hex, ok := strings.CutPrefix(h, hashPrefix)
	return ok && len(hex) == 64 && strings.Trim(hex, "0123456789abcdef") == ""
}

// parts is the pin's list of part names: at least one, none blank.
func (r pinReader) parts() ([]string, error) {
	list, ok := r.doc.Val("parts").([]any)
	if !ok {
		return nil, r.refuse(r.line("parts"), "parts must be a list of part names, and it is %s", ordered.Repr(r.doc.Val("parts")))
	}
	if len(list) == 0 {
		return nil, r.refuse(r.line("parts"), "parts is empty: name at least one part")
	}
	parts := make([]string, 0, len(list))
	for i, p := range list {
		name, ok := p.(string)
		switch {
		case !ok:
			return nil, r.refuse(r.line("parts"), "part %d must be a part's name, a string, and it is %s", i+1, ordered.Repr(p))
		case strings.TrimSpace(name) == "":
			return nil, r.refuse(r.line("parts"), "part %d is empty: write the part's name", i+1)
		}
		parts = append(parts, name)
	}
	return parts, nil
}

// sourceFault is why source is no folder of the repository, "" when it is
// one: the one rule of the pin's source, the standard library's alone.
//
// It must pass fs.ValidPath, slash-separated with no leading or trailing
// slash and no empty, "." or ".." step, and hold no colon, which is how a git
// host and a mirror are told from a path. "." alone is the project's own
// folder. A spelling only one system gives a meaning, a backslash or a drive,
// is not judged here: the folder is opened through the Tree port, whose
// adapter refuses what leaves the root. A git host, a mirror or an absolute
// path is where a release is fetched from, and is read only with a version.
func sourceFault(source string) string {
	switch {
	case source == "":
		return "is empty: write the folder of the repository that holds the rulebook, or . for this one"
	case strings.Contains(source, ":"):
		return "is a git host or a mirror: pin a release of it with version and content_hash, or write a folder of the repository"
	case strings.HasPrefix(source, "/"):
		return "is absolute: write the folder relative to the project, inside the repository, or pin a release with version and content_hash"
	case slices.Contains(strings.Split(source, "/"), ".."):
		return "leaves the repository: write a folder inside it, with no .. step"
	case !fs.ValidPath(source):
		return "is not a clean path: write it slash-separated, with no empty or . step and no slash at the end"
	}
	return ""
}

// keyList is the four keys every pin holds, for a refusal.
func keyList() string { return listOf(pinKeys()) }

// formatKeys says which keys a pin of format n holds, for a refusal.
func formatKeys(n int64) string {
	switch {
	case n < 2:
		return fmt.Sprintf("pin format 1 holds %s, pin format 2 adds %s, and pin format 3 adds %s", keyList(), listOf(releaseKeys()), listOf(declaredKeys()))
	case n == 2:
		return fmt.Sprintf("pin format 2 holds %s, and %s; pin format 3 adds %s", keyList(), listOf(releaseKeys()), listOf(declaredKeys()))
	}
	return fmt.Sprintf("pin format %d holds %s, %s, and %s", n, keyList(), listOf(releaseKeys()), listOf(declaredKeys()))
}

// listOf is keys as "a, b and c", "a" alone, or "nothing".
func listOf(keys []string) string {
	switch len(keys) {
	case 0:
		return "nothing"
	case 1:
		return keys[0]
	}
	return strings.Join(keys[:len(keys)-1], ", ") + " and " + keys[len(keys)-1]
}

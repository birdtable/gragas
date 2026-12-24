package project

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PinFormat is the newest version of the pin file this gragas reads, the
// pin's format member, an integer from 1 named as the lock's is.
const PinFormat = 1

// pinKeys are the members every pin holds, in the order a missing one is
// named.
func pinKeys() []string { return []string{"rulebook", "source", "tags", "format"} }

// releaseKeys are the members that name a release, both or neither: the
// release a pin follows and the hash its tree must have.
func releaseKeys() []string { return []string{"version", "content_hash"} }

// declaredKeys are the members each on its own: the fingerprint of the key
// its releases are signed with, written key as the spec's pins write it, what
// the project names for a release's places, and the publishers of checker code
// it takes.
func declaredKeys() []string { return []string{"key", "places", "publishers"} }

// mostPublishers is the most publishers a pin names.
const mostPublishers = 64

// allKeys is every member a pin may hold.
func allKeys() []string { return slices.Concat(pinKeys(), releaseKeys(), declaredKeys()) }

// maxPinLine is the longest pin line read, in bytes: a pin is a few names and
// a hash, so a longer line is no pin, and is refused before it is held whole.
const maxPinLine = 64 << 10

// hashPrefix starts a content hash: t2, the format of go-files' treesum,
// whose digest a pin holds as treesum gives it (the sha256 of the tree's
// listing). A digest of another format is refused, so a newer treesum format
// is a pin format of its own.
const hashPrefix = "t2:"

// fingerprintPrefix starts a key's fingerprint, in the form
// ssh.FingerprintSHA256 gives.
const fingerprintPrefix = "SHA256:"

// PinError is a pin refused: a Finding, its file, the line (0 for the whole
// file) and what is wrong.
type PinError struct{ Finding }

func (e *PinError) Error() string { return e.String() }

// CopyRefused is a PinError for a release copy in the cache that is not the
// one the pin or the lock names: its tree's sum is not the pin's
// content_hash, or the lock's digest refuses it. The copy changed after it
// was fetched, or the file names another tree. A command that reads the
// release says it as a pin refused; upgrade and switch, which move the lock,
// and waive, baseline and preset, which write beside it, end refused on it
// (spec 15.4).
type CopyRefused struct {
	PinError
	// Locked is whether the copy is the lock's release, which the pin was
	// bumped past, and not the pin's.
	Locked bool
}

// Unwrap is the PinError, so a reader that knows only a pin refused finds it.
func (e *CopyRefused) Unwrap() error { return &e.PinError }

// PinNotReady is a pin written in a format newer than this gragas reads. It
// names both, and the line of the format member.
type PinNotReady struct {
	Path  string
	Line  int
	Found int64
	Reads int
}

func (e *PinNotReady) Error() string {
	return fmt.Sprintf("%s:%d: the pin is format %d, and this gragas reads pin format %d: install a gragas that reads pin format %d", e.Path, e.Line, e.Found, e.Reads, e.Found)
}

// RenderPin is p as the pin's bytes: one canonical line, written by go-files'
// jsonl, its members in byte order, a member p leaves empty left out, so a pin
// read and rendered again is the same bytes. An empty Format is PinFormat.
// The error is jsonl's: a string that is not UTF-8.
func RenderPin(p model.Pin) ([]byte, error) {
	if p.Format == 0 {
		p.Format = PinFormat
	}
	if len(p.Publishers) == 0 {
		p.Publishers = nil
	}
	b, err := jsonl.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("render the pin: %w", err)
	}
	return b, nil
}

// ParsePin reads a project's pin: file is its path, for the refusals, and
// data its bytes. Every fault is refused as "path:line: message" in a
// *PinError. No fault answers a pin with a nil error.
//
// The pin is one line, read by go-files' jsonl under Canonical: one JSON
// object in the form RenderPin writes, no space outside its strings, its
// members in byte order, no member twice, a newline at its end, and nothing
// after it. A format member is judged first, since a newer file's other
// members are not this reader's to judge: one newer than PinFormat is a
// *PinNotReady naming both, and one below 1 or not a whole number is refused.
// Then each member a pin does not hold is refused by name, then a missing
// one, format among them. Then each member's value: rulebook a name, tags a
// list of dimension:name, the dimension part or kind, none twice and at
// least one of them a part, and source a folder of the repository
// (sourceFault), or, with a version, where the release is fetched from
// (releaseValues); key a fingerprint and publishers a list of publishers'
// names, each with a version alone. Whether a path written in source is absolute on this
// system is names' to answer (port.FileNames.Absolute), and names is asked
// nothing else: no file is read.
func ParsePin(names port.FileNames, file string, data []byte) (model.Pin, error) {
	pin, _, err := pinReader{file: file, names: names}.parse(data)
	return pin, err
}

// pinReader is one pin being read: its path, for the refusals, and its
// members once read, with the line they are on. first is whether a version
// with no content_hash is read, as a first pin, whose hash fetch says: only
// fetch reads one so. names answers whether a release's path is absolute
// (releaseSource).
type pinReader struct {
	file  string
	doc   map[string]any
	at    int
	first bool
	names port.FileNames
}

// refuse is a refusal of the file at line. What it quotes of the file's own
// words is written with each character a screen does not show escaped
// (model.Shown).
func (r pinReader) refuse(line int, format string, args ...any) error {
	return &PinError{finding(r.file, line, format, args...)}
}

// parse reads data as a pin, with r's file and its first-pin leave.
func (r pinReader) parse(data []byte) (model.Pin, pinReader, error) {
	if why := crlfFault(r.file, data); why != "" {
		return model.Pin{}, r, r.refuse(1, "%s", why)
	}
	rd := jsonl.NewReader(bytes.NewReader(data), jsonl.Canonical(), jsonl.MaxLine(maxPinLine))
	var doc map[string]any
	if err := rd.Next(&doc); errors.Is(err, io.EOF) {
		return model.Pin{}, r, r.refuse(0, "is empty: a pin holds %s", keyList())
	} else if err != nil {
		return model.Pin{}, r, r.lineFault(err)
	}
	r.doc, r.at = doc, rd.Line()
	var more map[string]any
	if err := rd.Next(&more); !errors.Is(err, io.EOF) {
		line := r.at + 1
		if le, ok := errors.AsType[*jsonl.LineError](err); ok {
			line = le.Line
		}
		return model.Pin{}, r, r.refuse(line, "is a second line: a pin is one JSON object on one line")
	}
	if err := r.keys(); err != nil {
		return model.Pin{}, r, err
	}
	pin, err := r.values()
	if err != nil {
		return model.Pin{}, r, err
	}
	return pin, r, nil
}

// lineFault is jsonl's refusal of the pin's line as a *PinError at that line.
func (r pinReader) lineFault(err error) error {
	le, ok := errors.AsType[*jsonl.LineError](err)
	if !ok {
		return r.refuse(0, "%v", readError{err})
	}
	switch {
	case errors.Is(le.Err, jsonl.ErrBlankLine):
		return r.refuse(le.Line, "is a blank line: a pin is one JSON object on one line, and holds %s", keyList())
	case errors.Is(le.Err, jsonl.ErrNotObject):
		return r.refuse(le.Line, "is not a JSON object: a pin holds %s", keyList())
	case errors.Is(le.Err, jsonl.ErrDuplicateName):
		return r.refuse(le.Line, "names a member twice (%v): a pin names each once", readError{le.Err})
	case errors.Is(le.Err, jsonl.ErrLineTooLong):
		return r.refuse(le.Line, "is longer than %d bytes, which no pin is: a pin holds %s", maxPinLine, keyList())
	case errors.Is(le.Err, jsonl.ErrNotCanonical):
		return r.refuse(le.Line, "is not in the form gragas writes (%v): write the pin as one line, no space outside its strings, its members in byte order and a newline at its end", readError{le.Err})
	}
	return r.refuse(le.Line, "is not one JSON object (%v): a pin is one JSON object on one line, and holds %s", readError{le.Err}, keyList())
}

// kindOf is the kind of JSON value v is, as jsonl reads a member into an any,
// for a refusal that names a value's kind and not its text.
func kindOf(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case float64:
		return "a number"
	case []any:
		return "a list"
	case map[string]any:
		return "an object"
	case bool:
		return "true or false"
	case nil:
		return "null"
	}
	return "no JSON value"
}

// asJSON is v as JSON, in the canonical form the pin is read in: the value of
// the one member of the line jsonl writes of {"v": v}, and each character a
// screen does not show, which JSON may leave as it is, escaped (model.Shown).
func asJSON(v any) jsonWord { return jsonWord{v} }

// asJSONText is asJSON's text.
func asJSONText(v any) string {
	b, err := jsonl.Marshal(map[string]any{"v": v})
	if err != nil {
		return kindOf(v)
	}
	return model.Shown(strings.TrimSuffix(strings.TrimPrefix(string(b), `{"v":`), "}\n"))
}

// plainOrJSON is a word of the pin's line as it stands when each of its
// characters prints, and as JSON when one does not.
func plainOrJSON(s string) string {
	if strings.IndexFunc(s, func(c rune) bool { return !unicode.IsPrint(c) }) < 0 {
		return s
	}
	return asJSONText(s)
}

// keys judges a present format, then the members beside a pin's, then a
// missing one, in that order.
func (r pinReader) keys() error {
	if raw, ok := r.doc["format"]; ok {
		n, isNumber := raw.(float64)
		// 2^53 bounds the integers a double holds exactly, and so a whole
		// format any JSON reader reads alike.
		if !isNumber || n >= 1<<53 || n <= -(1<<53) || n != float64(int64(n)) {
			return r.refuse(r.at, "format must be a whole number, %d, and it is %s", PinFormat, asJSON(raw))
		}
		switch format := int64(n); {
		case format < 1:
			return r.refuse(r.at, "format %d is not a pin format: write format %d", format, PinFormat)
		case format > PinFormat:
			return &PinNotReady{Path: r.file, Line: r.at, Found: format, Reads: PinFormat}
		}
	}
	names := make([]string, 0, len(r.doc))
	for k := range r.doc {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		if !slices.Contains(allKeys(), k) {
			return r.refuse(r.at, "%s is not a member of the pin: pin format %d holds %s, %s, and %s", memberWord(k), PinFormat, keyList(), listOf(releaseKeys()), listOf(declaredKeys()))
		}
	}
	for _, k := range pinKeys() {
		if _, ok := r.doc[k]; !ok {
			return r.refuse(r.at, "has no %s member: a pin holds %s", k, keyList())
		}
	}
	return nil
}

// str is member k as a string, and whether it is one.
func (r pinReader) str(k string) (string, bool) {
	s, ok := r.doc[k].(string)
	return s, ok
}

// nameList is member k as a list of names, nil when it is not a list: what is
// wrong with it is told by bad, which is "" when each is a name, none blank,
// and names it by what, its kind of name. The first of each name is kept.
func (r pinReader) nameList(k, what string) (list []string, bad *said) {
	items, ok := r.doc[k].([]any)
	if !ok {
		return nil, &said{"%s must be a list of %s names, and it is %s", []any{k, what, asJSON(r.doc[k])}}
	}
	list = make([]string, 0, len(items))
	for i, v := range items {
		name, ok := v.(string)
		switch {
		case !ok:
			return nil, &said{"%s %d must be a %s's name, a string, and it is %s", []any{what, i + 1, what, asJSON(v)}}
		case strings.TrimSpace(name) == "":
			return nil, &said{"%s %d is empty: write the %s's name", []any{what, i + 1, what}}
		}
		list = append(list, name)
	}
	return list, nil
}

// values judges each member's value, once keys has passed: format is then a
// version this gragas reads.
func (r pinReader) values() (model.Pin, error) {
	rulebook, ok := r.str("rulebook")
	switch {
	case !ok:
		return model.Pin{}, r.refuse(r.at, "rulebook must be the rulebook's name, a string, and it is %s", kindOf(r.doc["rulebook"]))
	case strings.TrimSpace(rulebook) == "":
		return model.Pin{}, r.refuse(r.at, "rulebook is empty: write the rulebook's name")
	case model.SecretFault(rulebook) != "":
		return model.Pin{}, r.refuse(r.at, "rulebook is an address that may hold a secret, so it is not shown: write the rulebook's name, and its address as source")
	}
	source, ok := r.str("source")
	if !ok {
		return model.Pin{}, r.refuse(r.at, "source must be a folder of the repository or where a release is fetched from, a string, and it is %s, not shown, since a secret in it would be", kindOf(r.doc["source"]))
	}
	// A folder of the repository may have any character in its name but a
	// colon, so only a source that is none, or has a version, is an address.
	_, released := r.doc["version"]
	if why := model.SecretFault(source); why != "" && (released || sourceFault(source) != "") {
		return model.Pin{}, r.refuse(r.at, "source %s: the pin names where a secret is asked for, never the secret, so source is not shown; %s", why, model.SourceMend)
	}
	version, hash, err := r.releaseValues(source)
	if err != nil {
		return model.Pin{}, err
	}
	tags, err := r.tags()
	if err != nil {
		return model.Pin{}, err
	}
	key, err := r.key(version)
	if err != nil {
		return model.Pin{}, err
	}
	places, err := r.places()
	if err != nil {
		return model.Pin{}, err
	}
	publishers, err := r.publishers(version)
	if err != nil {
		return model.Pin{}, err
	}
	return model.Pin{Rulebook: rulebook, Source: source, Tags: tags, Format: PinFormat, Version: version, ContentHash: hash, KeyFingerprint: key, Places: places, Publishers: publishers}, nil
}

// tags is the pin's list of declared tags: each dimension:name, neither half
// blank, none twice, and at least one of the part dimension.
func (r pinReader) tags() ([]string, error) {
	tags, bad := r.nameList("tags", "tag")
	if bad != nil {
		return nil, r.refuse(r.at, bad.format, bad.args...)
	}
	for i, t := range tags {
		dimension, name, _ := strings.Cut(t, ":")
		if strings.TrimSpace(dimension) == "" || strings.TrimSpace(name) == "" {
			return nil, r.refuse(r.at, "tag %s is not dimension:name, as %s:go", asJSON(t), model.PartDimension)
		}
		if dimension != model.PartDimension && dimension != model.KindDimension {
			return nil, r.refuse(r.at, "tag %s is of the unknown dimension %s: the dimensions are %s and %s", asJSON(t), asJSON(dimension), model.PartDimension, model.KindDimension)
		}
		if slices.Contains(tags[:i], t) {
			return nil, r.refuse(r.at, "tags names %s twice", asJSON(t))
		}
	}
	if len((model.Pin{Tags: tags}).Parts()) == 0 {
		return nil, r.refuse(r.at, "tags names no part: name at least one, as %s:go", model.PartDimension)
	}
	return tags, nil
}

// key is the fingerprint of the key the pinned release is signed with, ""
// when the pin names none. Only a pin with a version names one: a folder of
// the repository is not signed.
func (r pinReader) key(version string) (string, error) {
	if _, ok := r.doc["key"]; !ok {
		return "", nil
	}
	if version == "" {
		return "", r.refuse(r.at, "has key and no version: a key's fingerprint verifies a release, and a folder of the repository is not signed; write the version, or take key out")
	}
	s, ok := r.str("key")
	if !ok || !isFingerprint(s) {
		return "", r.refuse(r.at, "key must be the fingerprint of the key the release is signed with, %s and 43 characters of base64, as gragas prints it, and it is %s", fingerprintPrefix, asJSON(r.doc["key"]))
	}
	return s, nil
}

// publishers is the pin's list of publishers of checker code, nil when it
// names none: each a name model.PublisherName takes, in byte order, none
// twice, at least one and at most mostPublishers. Only a pin with a version
// names any: a folder of the repository is the project's own. A name of
// another form is told by its place in the list and isn't shown.
func (r pinReader) publishers(version string) ([]string, error) {
	if _, ok := r.doc["publishers"]; !ok {
		return nil, nil
	}
	if version == "" {
		return nil, r.refuse(r.at, "has publishers and no version: they are the publishers of a release's checks, and a folder of the repository has no release; write the version, or take publishers out")
	}
	list, ok := r.doc["publishers"].([]any)
	switch {
	case !ok:
		return nil, r.refuse(r.at, "publishers must be a list of publishers' names, and it is %s", kindOf(r.doc["publishers"]))
	case len(list) == 0:
		return nil, r.refuse(r.at, "publishers is empty: take it out, as a pin with none names no publisher")
	case len(list) > mostPublishers:
		return nil, r.refuse(r.at, "publishers names %d, and a pin names at most %d", len(list), mostPublishers)
	}
	names := make([]string, 0, len(list))
	for i, v := range list {
		name, ok := v.(string)
		if !ok || !model.PublisherName(name) {
			return nil, r.refuse(r.at, "publisher %d is not a publisher's name: small letters, digits, dots, underscores and hyphens, after one @ or none, at most %d characters", i+1, model.MostPublisherName)
		}
		if i > 0 && names[i-1] >= name {
			return nil, r.refuse(r.at, "publishers names %s after %s: write each once, in byte order", name, names[i-1])
		}
		names = append(names, name)
	}
	return names, nil
}

// isFingerprint is whether s has the form ssh.FingerprintSHA256 gives:
// fingerprintPrefix and 43 characters of unpadded standard base64 of a
// sha256, the last character carrying no stray bits. It says nothing of which
// key it is.
func isFingerprint(s string) bool {
	b64, ok := strings.CutPrefix(s, fingerprintPrefix)
	if !ok || len(b64) != 43 {
		return false
	}
	sum, err := base64.RawStdEncoding.Strict().DecodeString(b64)
	return err == nil && len(sum) == 32 // the bytes of a SHA-256 sum
}

// releaseValues judges source with version and content_hash, the two members
// that come both or neither. With neither, source is a folder of the
// repository (sourceFault). With both, version is a semantic version written
// whole, major.minor.patch with no build and no v (the tag is v and the
// version), content_hash is treesum's digest, t2: and 64 lowercase
// hex digits, and source is one of the three forms a release is fetched
// from (releaseSource): an https:// or ssh:// URL, or an absolute, clean path.
func (r pinReader) releaseValues(source string) (version, hash string, err error) {
	_, hasVersion := r.doc["version"]
	_, hasHash := r.doc["content_hash"]
	switch {
	case hasVersion && !hasHash && !r.first:
		return "", "", r.refuse(r.at, "has version and no content_hash: a pinned release names the hash of its tree, %s and 64 hex digits", hashPrefix)
	case hasHash && !hasVersion:
		return "", "", r.refuse(r.at, "has content_hash and no version: write the version of the release the hash is of")
	case !hasVersion:
		if why := sourceFault(source); why != "" {
			return "", "", r.refuse(r.at, "source %q %s", plainWord(source), why)
		}
		return "", "", nil
	}
	version, ok := r.str("version")
	switch {
	case !ok:
		return "", "", r.refuse(r.at, "version must be a semantic version, a string, and it is %s", asJSON(r.doc["version"]))
	case strings.HasPrefix(version, "v"):
		return "", "", r.refuse(r.at, "version %q starts with v: write the version alone, as %s; its tag is v and the version", plainWord(version), plainWord(versionAlone(version)))
	case !model.VersionWhole(version):
		return "", "", r.refuse(r.at, "version %q is not a semantic version: write it as major.minor.patch, as 1.0.0", plainWord(version))
	}
	if hasHash {
		hash, ok = r.str("content_hash")
		if !ok {
			return "", "", r.refuse(r.at, "content_hash must be %s and 64 hex digits, a string, and it is %s", hashPrefix, asJSON(r.doc["content_hash"]))
		}
		if !contentHash(hash) {
			return "", "", r.refuse(r.at, "content_hash %q is not %s and 64 lowercase hex digits", plainWord(hash), hashPrefix)
		}
	}
	switch {
	case source == "":
		return "", "", r.refuse(r.at, "source is empty: write where the release is fetched from, a git host, a mirror or a path")
	case sourceFault(source) == "":
		return "", "", r.refuse(r.at, "source %q is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version and content_hash out", plainWord(source))
	case r.slashesWanted(source):
		return "", "", r.refuse(r.at, "source %q is not where a release is fetched from: write it with forward slashes, as %q", plainWord(source), plainWord(strings.ReplaceAll(source, `\`, "/")))
	case !r.releaseSource(source):
		return "", "", r.refuse(r.at, "source %q is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::", plainWord(source))
	}
	return version, hash, nil
}

// versionAlone is version with its v cut, or 1.0.0 as the example where what is
// left is no version to write.
func versionAlone(version string) string {
	if alone := strings.TrimPrefix(version, "v"); model.VersionWhole(alone) {
		return alone
	}
	return "1.0.0"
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
// clean rest and is refused. Where something stands before the first slash,
// what follows the first slash is clean with each backslash read as a slash
// too, as the adapter reads it. No form holds :: (a transport helper's name) or a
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
	root, rest, rooted := strings.Cut(source, "/")
	if !rooted || rest == "." || !fs.ValidPath(rest) || strings.Contains(rest, ":") {
		return false
	}
	if root != "" {
		_, slashed, _ := strings.Cut(strings.ReplaceAll(source, `\`, "/"), "/")
		if !fs.ValidPath(slashed) {
			return false
		}
	}
	return r.names.Absolute(source)
}

// slashesWanted is whether source is refused for its backslashes alone, on a
// system whose paths start at a drive: written with forward slashes it is a
// path a release is fetched from, and it starts with what is no slash. Which
// system that is, the FileNames port answers (releaseSource).
func (r pinReader) slashesWanted(source string) bool {
	slashed := strings.ReplaceAll(source, `\`, "/")
	return slashed != source && !strings.HasPrefix(slashed, "/") &&
		!r.releaseSource(source) && r.names.Absolute(slashed) && r.releaseSource(slashed)
}

// contentHash is whether h is hashPrefix and 64 lowercase hex digits.
func contentHash(h string) bool {
	hex, ok := strings.CutPrefix(h, hashPrefix)
	return ok && len(hex) == 64 && strings.Trim(hex, "0123456789abcdef") == ""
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

// keyList is the four members every pin holds, for a refusal.
func keyList() string { return listOf(pinKeys()) }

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

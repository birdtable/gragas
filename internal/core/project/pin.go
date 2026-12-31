package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// PinFormat is the newest version of the pin file this gragas reads, the
// pin's format member, an integer from 1 named as the lock's is.
const PinFormat = 1

// pinKeys are the members every pin holds, in the order a missing one is
// named.
func pinKeys() []string { return []string{"format", "rulebooks", "tags"} }

// topMay are the members a pin may hold beside pinKeys.
func topMay() []string {
	return []string{"skip", levelMember, changeMember, sameMember, preferMember, requireMember, renderingsKey, ownKey, nameKey, privateKey}
}

// privateKey is the pin's member that says the project is private.
const privateKey = "private"

// entryKeys are the members every rulebook's entry holds.
func entryKeys() []string { return []string{"name", "source"} }

// declaredKeys are the members an entry may leave out: the release it follows,
// what the project names for a release's places, the publishers of checker code
// it takes, and the rules it takes.
func declaredKeys() []string { return []string{"version", "places", "publishers", "take"} }

// mostPublishers is the most publishers a pin names.
const mostPublishers = 64

// maxPinLine is the longest pin read or written, in bytes: a pin is a few names
// and its skips, so a longer file is no pin, and is refused before it is parsed.
const maxPinLine = 1 << 20

// pinFits is data, the text of a pin about to be written, or the refusal of one
// longer than gragas reads: every writer of the pin answers through it.
func pinFits(data []byte) ([]byte, error) {
	if len(data) > maxPinLine {
		return nil, &FileError{finding(".gragas/pin.json", 0, "would be longer than %d bytes, the longest pin gragas reads, so it is not written", maxPinLine)}
	}
	return data, nil
}

// PinError is a pin refused: a Finding, its file, the line (0 for the whole
// file) and what is wrong.
type PinError struct{ Finding }

func (e *PinError) Error() string { return e.String() }

// CopyRefused is a PinError for a release copy in the cache that is not the
// one the lock names: its tree's sum is not the lock's fingerprint, or the
// lock's digest refuses it. The copy changed after it
// was fetched, or the file names another tree. A command that reads the
// release says it as a pin refused; upgrade and switch, which move the lock,
// and waive, baseline and preset, which write beside it, end refused on it
// (spec 15.4).
type CopyRefused struct {
	PinError
}

// Unwrap is the refusal as a pin refused, which is what a command that reads
// the release says it as.
func (e *CopyRefused) Unwrap() error { return &e.PinError }

// ListRefused is a PinError for a pin whose first rulebook is not the lock's
// first where the pin's list is not the lock's: upgrade takes the list in, so
// its line to type is UpgradeLine and no edit of the pin.
type ListRefused struct {
	PinError
}

// Unwrap is the refusal as a pin refused.
func (e *ListRefused) Unwrap() error { return &e.PinError }

// PinAnew is what to do about a pin with no rulebooks member, in words: the steps
// that set the project up anew, in the order a person does them. It names what to
// note and takes no value of the file, which is refused: a source in it may hold a
// login, and a publisher is a yes to run its code. The placed files go by the
// lock's list and not by their folder, where a project keeps settings of its own
// too: with no lock to hold them, init refuses one that is not as the release has
// it.
const PinAnew = "1: note what .gragas/pin.json says and the fingerprint in " + LockPath + ", and keep a copy of what you changed in a file that the lock names in tools or written. " +
	"2: take away the pin, each file the lock names in tools, and the lock; a file of your own in .gragas/presets stays. " +
	"3: run gragas init --kind project with what you noted: --rulebook, --from, --version, --tags, --content-hash with the fingerprint, --places with a file of the places, and --publisher for each publisher whose checks you still want; approve a plugin first where init asks for it. " +
	"4: where the lock named files in written, run gragas init --kind project --agents with each plugin it named there. " +
	"A pin with no version follows a folder and takes no init: take the lock away if there is one, and let the pin hold format, tags and " + PinMember + " alone, with the places in that object if it had them"

// PinMember is the rulebooks member of a pin that follows a folder, whole.
const PinMember = `"rulebooks": [{"name": "the rulebook", "source": "the folder"}]`

// RulebooksMissing is a PinError for a pin of a format this gragas reads that is
// one JSON object with no rulebooks member. No edit of a line mends it, so what
// to do next is PinAnew.
type RulebooksMissing struct {
	PinError
}

// Unwrap is the refusal as a pin refused.
func (e *RulebooksMissing) Unwrap() error { return &e.PinError }

// MissingRulebooks is the *RulebooksMissing of the pin data, of file, and nil
// for any other data, refused or not: for a command that reads the lock and not
// the pin, so that a lock refused beside such a pin sends nobody to init alone.
func MissingRulebooks(file string, data []byte) error {
	r := pinReader{file: file}
	top, err := r.object(data)
	if err == nil {
		err = r.keys(top)
	}
	if missing, ok := errors.AsType[*RulebooksMissing](err); ok {
		return missing
	}
	return nil
}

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

// RenderPin is p as the bytes of a new pin: format, rulebooks with the one
// entry, then tags, indented by two spaces with a newline at its end, a member
// p leaves empty left out. An empty Format is PinFormat. The error is of a
// string that is not UTF-8, or of a pin longer than one is read (pinFits).
func RenderPin(p model.Pin) ([]byte, error) {
	if p.Format == 0 {
		p.Format = PinFormat
	}
	if len(p.Publishers) == 0 {
		p.Publishers = nil
	}
	if _, err := jsonl.Marshal(p); err != nil {
		return nil, fmt.Errorf("render the pin: %w", err)
	}
	return pinFits([]byte(pinText(pinTree(p))))
}

// ParsePin reads a project's pin: file is its path, for the refusals, and
// data its bytes. Every fault is refused as "path:line: message" in a
// *PinError. No fault answers a pin with a nil error.
//
// The pin is one JSON object, laid out in any way whose lines end in a line
// feed alone, with no member twice and nothing after it. A format member is
// judged first, since a newer file's other members are not this reader's to
// judge: one newer than PinFormat is a *PinNotReady naming both, and one below
// 1 or not a whole number is refused. A pin of a format it reads with no
// rulebooks member is a *RulebooksMissing. Then each member the pin, or its one
// entry of rulebooks, does not hold is refused by name, then a missing one,
// format among them. Then each member's value: the entry's name a name, tags a
// list of dimension:name, the dimension part or kind, none twice and at least
// one of them a part, and source a folder of the repository (sourceFault), or,
// with a version, where the release is fetched from (releaseValue); publishers
// a list of publishers' names, with a version alone. Last the skips, each
// at its line (skips). Whether a path written in
// source is absolute on this system is names' to answer
// (port.FileNames.Absolute), and names is asked nothing else: no file is read.
func ParsePin(names port.FileNames, file string, data []byte) (model.Pin, error) {
	pin, _, err := pinReader{file: file, names: names}.parse(data)
	return pin, err
}

// pinReader is one pin being read: its path, for the refusals, and its
// members once read, with the line they are on. names answers whether a release's path is absolute
// (releaseSource).
type pinReader struct {
	file  string
	doc   map[string]any
	at    int
	lines map[string]int
	names port.FileNames
	// data is the file's bytes, for the line of an element that is no object.
	data []byte
	// ofPackage reads a package's pin, where a skip may be a lift and a line
	// of take may name a rulebook.
	ofPackage bool
}

// refuse is a refusal of the file at line. What it quotes of the file's own
// words is written with each character a screen does not show escaped
// (model.Shown).
func (r pinReader) refuse(line int, format string, args ...any) error {
	return &PinError{finding(r.file, line, format, args...)}
}

// object is data as the one JSON object a pin is, its members not judged.
func (r pinReader) object(data []byte) (*ordered.Map, error) {
	if why := crlfFault(r.file, data); why != "" {
		return nil, r.refuse(1, "%s", why)
	}
	switch {
	case len(data) > maxPinLine:
		return nil, r.refuse(0, "is longer than %d bytes, which no pin is: a pin holds %s", maxPinLine, keyList())
	case len(bytes.TrimSpace(data)) == 0:
		return nil, r.refuse(0, "is empty: a pin holds %s", keyList())
	}
	doc, line, err := pinJSON(data)
	switch {
	case errors.Is(err, ordered.ErrAfterValue):
		return nil, r.refuse(line, "holds more than one JSON value: a pin is one JSON object")
	case errors.Is(err, ordered.ErrDuplicateName):
		return nil, r.refuse(line, "names a member twice (%v): a pin names each once", readError{err})
	case err != nil:
		return nil, r.refuse(line, "is not one JSON object (%v): a pin is one JSON object, and holds %s", readError{err}, keyList())
	}
	top, ok := doc.(*ordered.Map)
	if !ok {
		return nil, r.refuse(1, "is not a JSON object: a pin holds %s", keyList())
	}
	return top, nil
}

// parse reads data as a pin, with r's file.
func (r pinReader) parse(data []byte) (model.Pin, pinReader, error) {
	r.data = data
	top, err := r.object(data)
	if err != nil {
		return model.Pin{}, r, err
	}
	if err := r.keys(top); err != nil {
		return model.Pin{}, r, err
	}
	pin, err := r.values()
	if err != nil {
		return model.Pin{}, r, err
	}
	if pin.Take, err = r.takes(entryOf(top)); err != nil {
		return model.Pin{}, r, err
	}
	if pin.More, err = r.more(top, pin.Rulebook); err != nil {
		return model.Pin{}, r, err
	}
	if err := r.eachReleased(pin); err != nil {
		return model.Pin{}, r, err
	}
	if pin.Skips, err = r.skips(top); err != nil {
		return model.Pin{}, r, err
	}
	if pin.Levels, err = r.levels(top); err != nil {
		return model.Pin{}, r, err
	}
	if err := r.levelBooks(pin.Levels, pin); err != nil {
		return model.Pin{}, r, err
	}
	var listed []string
	for _, e := range pin.Entries() {
		listed = append(listed, e.Rulebook)
	}
	if pin.Changes, err = r.changes(top, listed); err != nil {
		return model.Pin{}, r, err
	}
	if pin.Prefer, err = r.prefer(top, listed); err != nil {
		return model.Pin{}, r, err
	}
	if pin.Same, err = r.same(top); err != nil {
		return model.Pin{}, r, err
	}
	if pin.Require, err = r.require(top); err != nil {
		return model.Pin{}, r, err
	}
	return pin, r, nil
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

// asJSON is v as JSON, in the canonical form jsonl writes: the value of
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

// plainOrJSON is a word of the pin as it stands when each of its
// characters prints, and as JSON when one does not.
func plainOrJSON(s string) string {
	if strings.IndexFunc(s, func(c rune) bool { return !unicode.IsPrint(c) }) < 0 {
		return s
	}
	return asJSONText(s)
}

// format judges the pin's format member, where it has one.
func (r *pinReader) format(top *ordered.Map) error {
	raw, ok := top.Get("format")
	if !ok {
		return nil
	}
	r.at = top.KeyLine("format")
	n, isNumber := plainPin(raw).(float64)
	// 2^53 bounds the integers a double holds exactly, and so a whole
	// format any JSON reader reads alike.
	if !isNumber || n >= 1<<53 || n <= -(1<<53) || n != float64(int64(n)) {
		return r.refuse(r.at, "format must be a whole number, %d, and it is %s", PinFormat, asJSON(plainPin(raw)))
	}
	switch format := int64(n); {
	case format < 1:
		return r.refuse(r.at, "format %d is not a pin format: write format %d", format, PinFormat)
	case format > PinFormat:
		return &PinNotReady{Path: r.file, Line: r.at, Found: format, Reads: PinFormat}
	}
	return nil
}

// keys judges the members of the pin and of its one rulebook's entry, and
// gathers their values in r.doc, the rulebook's name as rulebook, each with
// its line in r.lines.
func (r *pinReader) keys(top *ordered.Map) error {
	if err := r.format(top); err != nil {
		return err
	}
	if _, ok := top.Get("format"); ok {
		if _, listed := top.Get("rulebooks"); !listed {
			return &RulebooksMissing{PinError{finding(r.file, max(top.Line, 1), "has no rulebooks member: the pin holds %s", listOf(pinKeys()))}}
		}
	}
	r.doc, r.lines = map[string]any{}, map[string]int{}
	if err := r.members(top, "the pin", pinKeys(), topMay()); err != nil {
		return err
	}
	raw, _ := top.Get("rulebooks")
	r.at = top.KeyLine("rulebooks")
	books, ok := raw.([]any)
	ok = ok && len(books) > 0 && !slices.ContainsFunc(books, func(v any) bool { _, object := v.(*ordered.Map); return !object })
	if !ok {
		return r.refuse(r.at, "rulebooks must be a list of rulebooks, at least one, each an object that holds %s", listOf(entryKeys()))
	}
	return r.members(entryOf(top), entryWhat, entryKeys(), declaredKeys())
}

// more reads the second and later entries of rulebooks, each as the first is
// read, and refuses a name two of them have.
func (r pinReader) more(top *ordered.Map, first string) ([]model.PinEntry, error) {
	raw, _ := top.Get("rulebooks")
	books, listed := raw.([]any)
	if !listed {
		return nil, nil // the first entry's reading has refused this
	}
	var out []model.PinEntry
	names := []string{first}
	for _, v := range books[min(1, len(books)):] {
		m, held := v.(*ordered.Map)
		if !held {
			return nil, r.refuse(r.at, "rulebooks must be a list of rulebooks, at least one, each an object that holds %s", listOf(entryKeys()))
		}
		at := pinReader{file: r.file, names: r.names, data: r.data, at: max(m.Line, 1), doc: map[string]any{}, lines: map[string]int{}}
		if err := at.members(m, entryWhat, entryKeys(), declaredKeys()); err != nil {
			return nil, err
		}
		e, err := at.entry()
		if err != nil {
			return nil, err
		}
		if e.Take, err = at.takes(m); err != nil {
			return nil, err
		}
		if e.Places != nil {
			return nil, at.on("places").refuse(at.lines["places"], "the rulebook %s has places: a project names its places once, in the entry of the first rulebook, %s, where they fill the places of every rulebook; write them there and take these out", e.Rulebook, first)
		}
		if slices.Contains(names, e.Rulebook) {
			return nil, at.on("rulebook").refuse(at.lines["rulebook"], "rulebooks names %s twice: a project follows one release of a rulebook", e.Rulebook)
		}
		names = append(names, e.Rulebook)
		out = append(out, e)
	}
	return out, nil
}

// eachReleased refuses a pin of several rulebooks with an entry that names no
// version: a folder rulebook is read alone, so the others would go unread.
func (r pinReader) eachReleased(pin model.Pin) error {
	if len(pin.More) == 0 {
		return nil
	}
	for _, e := range pin.Entries() {
		if e.Version == "" {
			return r.refuse(r.at, "the rulebook %s has no version: where rulebooks lists several, each is a release; write its version, or follow that folder alone", e.Rulebook)
		}
	}
	return nil
}

// entryOf is the one entry of rulebooks, which keys has held to its form.
func entryOf(top *ordered.Map) *ordered.Map {
	raw, _ := top.Get("rulebooks")
	books, ok := raw.([]any)
	if !ok || len(books) == 0 {
		return nil
	}
	entry, ok := books[0].(*ordered.Map)
	if !ok {
		return nil
	}
	return entry
}

// members judges the names of m, which is what: each a member it may hold,
// and each of must there.
func (r *pinReader) members(m *ordered.Map, what string, must, may []string) error {
	holds := "holds " + listOf(must)
	if len(may) > 0 {
		holds += ", and may hold " + listOf(may)
	}
	names := slices.Sorted(slices.Values(m.Keys()))
	for _, k := range names {
		line := m.KeyLine(k)
		if !slices.Contains(must, k) && !slices.Contains(may, k) {
			return r.refuse(line, "%s is not a member of %s: pin format %d %s", memberWord(k), what, PinFormat, holds)
		}
		as := k
		// an entry's name is the rulebook's, and the pin's own the project's
		if k == nameKey && what == entryWhat {
			as = "rulebook"
		}
		r.doc[as], r.lines[as] = plainPin(m.Val(k)), line
	}
	for _, k := range must {
		if _, ok := m.Get(k); !ok {
			return r.refuse(max(m.Line, 1), "has no %s member: %s %s", k, what, holds)
		}
	}
	return nil
}

// on is r at the line of member k.
func (r pinReader) on(k string) pinReader {
	if line, ok := r.lines[k]; ok {
		r.at = line
	}
	return r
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

// entry judges the values of one entry of rulebooks.
func (r pinReader) entry() (model.PinEntry, error) {
	r = r.on("rulebook")
	rulebook, ok := r.str("rulebook")
	switch {
	case !ok:
		return model.PinEntry{}, r.refuse(r.at, "name must be the rulebook's name, a string, and it is %s", kindOf(r.doc["rulebook"]))
	case strings.TrimSpace(rulebook) == "":
		return model.PinEntry{}, r.refuse(r.at, "name is empty: write the rulebook's name")
	case model.SecretFault(rulebook) != "":
		return model.PinEntry{}, r.refuse(r.at, "name is an address that may hold a secret, so it is not shown: write the rulebook's name, and its address as source")
	}
	r = r.on("source")
	source, ok := r.str("source")
	if !ok {
		return model.PinEntry{}, r.refuse(r.at, "source must be a folder of the repository or where a release is fetched from, a string, and it is %s, not shown, since a secret in it would be", kindOf(r.doc["source"]))
	}
	// A folder of the repository may have any character in its name but a
	// colon, so only a source that is none, or has a version, is an address.
	_, released := r.doc["version"]
	if why := model.SecretFault(source); why != "" && (released || sourceFault(source) != "") {
		return model.PinEntry{}, r.refuse(r.at, "source %s: the pin names where a secret is asked for, never the secret, so source is not shown; %s", why, model.SourceMend)
	}
	version, err := r.on("version").releaseValue(source)
	if err != nil {
		return model.PinEntry{}, err
	}
	places, err := r.on("places").places()
	if err != nil {
		return model.PinEntry{}, err
	}
	publishers, err := r.on("publishers").publishers(version)
	if err != nil {
		return model.PinEntry{}, err
	}
	return model.PinEntry{Rulebook: rulebook, Source: source, Version: version, Places: places, Publishers: publishers}, nil
}

// values judges each member's value, once keys has passed: format is then a
// version this gragas reads.
func (r pinReader) values() (model.Pin, error) {
	e, err := r.entry()
	if err != nil {
		return model.Pin{}, err
	}
	tags, err := r.on("tags").tags()
	if err != nil {
		return model.Pin{}, err
	}
	var left []model.NotOurRendering
	if v, has := r.doc[renderingsKey]; has {
		if left, err = r.on(renderingsKey).notOurRenderings(v); err != nil {
			return model.Pin{}, err
		}
	}
	own, name, err := r.own()
	if err != nil {
		return model.Pin{}, err
	}
	private, err := r.on(privateKey).private()
	if err != nil {
		return model.Pin{}, err
	}
	return model.Pin{Own: own, Name: name, Rulebook: e.Rulebook, Source: e.Source, Tags: tags, Format: PinFormat, Version: e.Version, Places: e.Places, Publishers: e.Publishers, NotOurRenderings: left, Private: private}, nil
}

// private is whether the pin marks the project private: true or false, and
// false where the pin says nothing.
func (r pinReader) private() (bool, error) {
	raw, ok := r.doc[privateKey]
	if !ok {
		return false, nil
	}
	v, ok := raw.(bool)
	if !ok {
		return false, r.refuse(r.at, "private must be true or false, and it is %s", kindOf(raw))
	}
	return v, nil
}

// tags is the pin's list of declared tags: each dimension:name, neither half
// blank, none twice, and at least one of the part dimension.
func (r pinReader) tags() ([]string, error) {
	tags, bad := r.nameList("tags", "tag")
	if bad != nil {
		return nil, r.refuse(r.at, bad.format, bad.args...)
	}
	for i, t := range tags {
		if !isTag(t) {
			return nil, r.refuse(r.at, "tag %s is not dimension:name, as %s:go", asJSON(t), model.PartDimension)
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

// isTag says whether t is dimension:name, neither half blank and no space
// around the dimension.
func isTag(t string) bool {
	dimension, name, _ := strings.Cut(t, ":")
	return strings.TrimSpace(dimension) != "" && strings.TrimSpace(dimension) == dimension && strings.TrimSpace(name) != ""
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

// releaseValue judges source with version. With no version, source is a
// folder of the repository (sourceFault). With one, version is a semantic
// version written whole, major.minor.patch with no build and no v (the tag is v
// and the version), and source is one of the three forms a release is fetched
// from (releaseSource): an https:// or ssh:// URL, or an absolute, clean path.
func (r pinReader) releaseValue(source string) (string, error) {
	if _, has := r.doc["version"]; !has {
		if why := sourceFault(source); why != "" {
			return "", r.refuse(r.at, "source %q %s", plainWord(source), why)
		}
		return "", nil
	}
	version, ok := r.str("version")
	switch {
	case !ok:
		return "", r.refuse(r.at, "version must be a semantic version, a string, and it is %s", asJSON(r.doc["version"]))
	case strings.HasPrefix(version, "v"):
		return "", r.refuse(r.at, "version %q starts with v: write the version alone, as %s; its tag is v and the version", plainWord(version), plainWord(versionAlone(version)))
	case !model.VersionWhole(version):
		return "", r.refuse(r.at, "version %q is not a semantic version: write it as major.minor.patch, as 1.0.0", plainWord(version))
	}
	switch {
	case source == "":
		return "", r.refuse(r.at, "source is empty: write where the release is fetched from, a git host, a mirror or a path")
	case sourceFault(source) == "":
		return "", r.refuse(r.at, "source %q is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version out", plainWord(source))
	case r.slashesWanted(source):
		return "", r.refuse(r.at, "source %q is not where a release is fetched from: write it with forward slashes, as %q", plainWord(source), plainWord(strings.ReplaceAll(source, `\`, "/")))
	case !r.releaseSource(source):
		return "", r.refuse(r.at, "source %q is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::", plainWord(source))
	}
	return version, nil
}

// versionAlone is version with its v cut, or 1.0.0 as the example where what is
// left is no version to write.
func versionAlone(version string) string {
	if alone := strings.TrimPrefix(version, "v"); model.VersionWhole(alone) {
		return alone
	}
	return "1.0.0"
}

// FetchedFrom is whether source, as a lock row holds one, is where a release is
// fetched from, judged as a pin's source with a version is.
func FetchedFrom(names port.FileNames, source string) bool {
	return model.SecretFault(source) == "" && sourceFault(source) != "" && pinReader{names: names}.releaseSource(source)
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
// path, is refused here at its line in the pin. The adapter stays the full judge of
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
		return "is a git host or a mirror: pin a release of it with version, or write a folder of the repository"
	case strings.HasPrefix(source, "/"):
		return "is absolute: write the folder relative to the project, inside the repository, or pin a release with version"
	case slices.Contains(strings.Split(source, "/"), ".."):
		return "leaves the repository: write a folder inside it, with no .. step"
	case !fs.ValidPath(source):
		return "is not a clean path: write it slash-separated, with no empty or . step and no slash at the end"
	}
	return ""
}

// keyList is the members every pin holds, for a refusal.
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

// oldForm says whether err refuses data, the pin file, as a project's pin of
// the old form: no rulebooks member, and a rulebook or a source of its own.
// A format alone is no such pin.
func oldForm(file string, data []byte, err error) bool {
	if _, ok := errors.AsType[*RulebooksMissing](err); !ok {
		return false
	}
	r := pinReader{file: file}
	top, err := r.object(data)
	if err != nil {
		return false
	}
	_, rulebook := top.Get("rulebook")
	_, source := top.Get("source")
	return rulebook || source
}

package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// The index (spec S11, A10) is a list file kept in a git repository: each
// rulebook's short name, where it lives, its kind, the format version it is
// written in, its latest release and the health that release published. It
// carries no withdrawal mark: those live in the rulebook's own list. It is
// read through the Remote port, which keeps the last tip it reached, so an
// offline run reads the cache, and a run with nothing cached ends not ready.

// RulebookIndexPath is where a repository holds the index.
const RulebookIndexPath = "index.yaml"

// RulebookIndexFormat is the newest version of the index this gragas reads
// (store.schemas.2): an older file is read as it is, a newer one ends not
// ready naming both.
const RulebookIndexFormat = 1

// MaxRulebookIndex is the most bytes an index may hold.
const MaxRulebookIndex = 1 << 20

// RulebookIndex is the list as read: its entries in the order the file names them.
type RulebookIndex struct {
	Entries []RulebookEntry
}

// RulebookEntry is one rulebook of the index.
type RulebookEntry struct {
	// Name is the rulebook's short name. Decides: what init resolves.
	Name string
	// Source is where the rulebook is fetched from: a git host, a mirror or a
	// path, as a pin's source is written. Decides: init pins it.
	Source string
	// Kind is what the rulebook is, as its own format names it. Display only.
	Kind string
	// Format is the format version the rulebook is written in, so a consumer
	// sees a mismatch before it fetches. Display only.
	Format int
	// Latest is the newest release, major.minor.patch. Display only.
	Latest string
	// Health is the numbers its latest release published, by name, in the
	// order the file names them; none when it published none. Display only.
	Health []RulebookHealth
}

// RulebookHealth is one published health number.
type RulebookHealth struct {
	Name  string
	Value float64
}

func rulebookKeys() []string { return []string{"name", "source", "kind", "format", "latest", "health"} }

// ParseRulebookIndex reads an index. The file is read as every project file is (one
// reader, strict YAML, the format key judged first), and holds format and
// rulebooks, a list of entries, both required. An entry needs a name (lower
// case letters, digits and hyphens, starting with a letter, no name twice), a
// source, a kind (written as a name is), format (a whole number from 1) and
// latest (major.minor.patch); health is a mapping of name to number, and may
// be left out, which reads as none published. file names the file in a refusal.
func ParseRulebookIndex(file string, data []byte) (RulebookIndex, error) {
	r := reader{file: file, name: "the index"}
	if len(data) > MaxRulebookIndex {
		return RulebookIndex{}, r.refuse(0, "holds %d bytes, over the %d an index may", len(data), MaxRulebookIndex)
	}
	m, _, err := r.open(data, RulebookIndexFormat, []string{"rulebooks"})
	if err != nil {
		return RulebookIndex{}, err
	}
	f := r.fields(m, "")
	var out RulebookIndex
	f.missing("rulebooks", true)
	for _, row := range f.rows("rulebooks", rulebookKeys(), rowName("rulebook", "name")) {
		e := RulebookEntry{
			Name: row.str("name", true), Source: row.str("source", true), Kind: row.str("kind", true),
			Format: row.count("format", true), Latest: row.version("latest", true), Health: rulebookHealth(row),
		}
		switch {
		case row.err != nil:
		case indexSourceFault(e.Source) != "":
			row.fail(row.at("source"), "source %s: write an https:// or ssh:// URL, or an absolute, clean path, as a pin does", indexSourceFault(e.Source))
		case !shortName(e.Name):
			row.fail(row.at("name"), "name %q is not a short name: write lower case letters, digits and hyphens, starting with a letter", e.Name)
		case !shortName(e.Kind):
			row.fail(row.at("kind"), "kind %q is not a name: write lower case letters, digits and hyphens, starting with a letter", e.Kind)
		case e.Format < 1:
			row.fail(row.at("format"), "format must be a whole number from 1, and it is %d", e.Format)
		case slices.ContainsFunc(out.Entries, func(x RulebookEntry) bool { return x.Name == e.Name }):
			row.fail(row.at("name"), "name %s is written twice: a short name resolves to one rulebook", e.Name)
		}
		out.Entries = append(out.Entries, e)
		f.done(row)
	}
	if f.err != nil {
		return RulebookIndex{}, f.err
	}
	return out, nil
}

// rulebookHealth reads an entry's health mapping: each key a name, each value a
// number, none negative.
func rulebookHealth(row *fields) []RulebookHealth {
	if row.err != nil || !row.has("health") {
		return nil
	}
	h, ok := row.m.Val("health").(*ordered.Map)
	if !ok {
		row.fail(row.at("health"), "health must be a mapping of name to number, and it is %s", reprWord{row.m.Val("health")})
		return nil
	}
	var out []RulebookHealth
	for _, k := range h.Keys() {
		var v float64
		switch n := h.Val(k).(type) {
		case int64:
			v = float64(n)
		case float64:
			v = n
		default:
			row.fail(h.KeyLine(k), "health %q must be a number, and it is %s", plainWord(k), reprWord{h.Val(k)})
			return nil
		}
		if !shortName(k) || v < 0 || v-v != 0 {
			row.fail(h.KeyLine(k), "health %q is not a name with a finite number from 0: write lower case letters, digits and hyphens, and 0 or more", plainWord(k))
			return nil
		}
		out = append(out, RulebookHealth{Name: k, Value: v})
	}
	return out
}

// shortName is whether s is lower case letters, digits and hyphens, starts
// with a letter and ends with a letter or a digit.
func shortName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' || s[len(s)-1] == '-' {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// UnknownName is a short name the index does not hold. Near are the names
// closest to it, at most three, the closest first.
type UnknownName struct {
	Name string
	Near []string
}

func (e *UnknownName) Error() string {
	if len(e.Near) == 0 {
		return fmt.Sprintf("the index holds no rulebook named %s", e.Name)
	}
	return fmt.Sprintf("the index holds no rulebook named %s: the nearest names are %s", e.Name, strings.Join(e.Near, ", "))
}

// TiedName is a short name that two entries of a hand-built index hold. A
// parsed index never holds one; a tie is refused, never picked from.
type TiedName struct{ Name string }

func (e *TiedName) Error() string {
	return fmt.Sprintf("the index names %s twice: a short name resolves to one rulebook", e.Name)
}

// Resolve is the entry named name: the whole name, as written, never a
// prefix. A name the index lacks is an *UnknownName with the nearest names;
// two entries of one name are a *TiedName.
func (x RulebookIndex) Resolve(name string) (RulebookEntry, error) {
	var found []RulebookEntry
	for _, e := range x.Entries {
		if e.Name == name {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return RulebookEntry{}, &UnknownName{Name: name, Near: x.nearNames(name)}
	}
	return RulebookEntry{}, &TiedName{Name: name}
}

// nearNames are the names within two edits of name, or one holding it,
// closest first, then by name, at most three.
func (x RulebookIndex) nearNames(name string) []string {
	type cand struct {
		name string
		d    int
	}
	var cs []cand
	for _, e := range x.Entries {
		d := editDistance(name, e.Name)
		if name != "" && strings.Contains(e.Name, name) {
			d = min(d, 1)
		}
		if d <= 2 {
			cs = append(cs, cand{e.Name, d})
		}
	}
	slices.SortFunc(cs, func(a, b cand) int { return cmp.Or(cmp.Compare(a.d, b.d), strings.Compare(a.name, b.name)) })
	var out []string
	for _, c := range cs[:min(len(cs), 3)] {
		out = append(out, c.name)
	}
	return out
}

// editDistance is the Levenshtein distance of a and b over bytes.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// RulebookIndexRead is an index read through Remote, with where it came from.
type RulebookIndexRead struct {
	RulebookIndex RulebookIndex
	// Commit is the tip the list was read at.
	Commit string
	// Cached says the list is the kept copy of the last tip that was reached,
	// not a read of the source now.
	Cached bool
}

// RulebookIndexUnready is an index that cannot be read yet: its source has never been
// reached on this machine and cannot be now. It ends "not ready", naming the
// source, and wraps the port's error so errors.Is(err, port.ErrNotFetched)
// holds.
type RulebookIndexUnready struct {
	Source string
	Err    error
}

func (e *RulebookIndexUnready) Error() string {
	return fmt.Sprintf("the index at %s is not ready: it has not been fetched on this machine and cannot be reached now: %v", e.Source, e.Err)
}

func (e *RulebookIndexUnready) Unwrap() error { return e.Err }

// ReadRulebookIndex reads the index at the tip of source through Remote.TipFile: a
// warm cache serves an offline run, a cold one is an *RulebookIndexUnready. A tip
// with no index file is refused, naming the source and the file.
func ReadRulebookIndex(ctx context.Context, remote port.Remote, source string) (RulebookIndexRead, error) {
	tip, err := remote.TipFile(ctx, source, RulebookIndexPath)
	switch {
	case errors.Is(err, port.ErrNotFetched):
		return RulebookIndexRead{}, &RulebookIndexUnready{Source: source, Err: err}
	case errors.Is(err, fs.ErrNotExist):
		return RulebookIndexRead{}, fmt.Errorf("%s holds no %s at its tip: it is not an index repository", source, RulebookIndexPath)
	case err != nil:
		return RulebookIndexRead{}, fmt.Errorf("read %s at the tip of %s: %w", RulebookIndexPath, source, err)
	}
	x, err := ParseRulebookIndex(RulebookIndexPath, tip.Bytes)
	if err != nil {
		return RulebookIndexRead{}, err
	}
	return RulebookIndexRead{RulebookIndex: x, Commit: tip.Commit, Cached: tip.Cached}, nil
}

// indexSourceFault is what is wrong with an entry's source, "" when it is one
// a pin takes: init pins it, and the file is another repository's, so the
// source is held to the pin's form before anything prints or fetches it. It
// is an https:// or ssh:// URL with a host, or an absolute path whose rest is
// clean; never a control character, a :: helper, or a user part, password,
// query or fragment in a URL. The answer names the fault, never the text, so
// no line shows a secret.
func indexSourceFault(source string) string {
	if fault := model.SecretFault(source); fault != "" {
		return "holds what only a secret would: it " + fault
	}
	if strings.IndexFunc(source, unicode.IsControl) >= 0 || strings.Contains(source, "::") {
		return "holds a control character or a :: helper"
	}
	for _, scheme := range []string{"https://", "ssh://"} {
		if rest, ok := strings.CutPrefix(source, scheme); ok {
			if host, _, _ := strings.Cut(rest, "/"); host != "" {
				return ""
			}
			return "has no host"
		}
	}
	if rest, rooted := strings.CutPrefix(source, "/"); rooted && rest != "." && fs.ValidPath(rest) && !strings.Contains(rest, ":") {
		return ""
	}
	return "is not where a release is fetched from"
}

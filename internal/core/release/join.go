package release

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// Part is the release of one entry of a pin, under the name the pin gives it.
type Part struct {
	Rulebook string
	Got      Fetched
}

// Clash is what two releases of one pin both hold and do not agree on.
type Clash struct{ Msg string }

func (c *Clash) Error() string { return c.Msg }

// The folders of a release whose files a project places or runs. The rest of a
// release is its own rulebook's and is read from that release alone.
const (
	presetsFolder  = "presets/"
	pluginsFolder  = "plugins/"
	checkersFolder = "checkers/"
)

// At is the folder of the release that holds the file at: Root, but in a join
// of releases, where it is "" for a file the join does not list.
func (f Fetched) At(at string) model.Root {
	if f.Owner == nil {
		return f.Root
	}
	return f.Owner[at]
}

// Join is the files the releases of a pin place and run, as one release: parts
// in the pin's order, each file read from the release At names. read gives a
// file of one release.
//
// A file of the same bytes in two releases is one. A preset two releases give
// differently is one where they say the same, or where all but one is an empty
// object, and then the earliest release that says something gives it. A
// checker two releases hold is one with the same files, and a plugin one with
// the same version and files. Anything else is a *Clash that names both. The
// join of one release is that release.
func Join(parts []Part, read func(root model.Root, at string) ([]byte, error)) (Fetched, error) {
	if len(parts) == 1 {
		return parts[0].Got, nil
	}
	if err := oneEach(parts, pluginsFolder, "plugin"); err != nil {
		return Fetched{}, err
	}
	if err := oneEach(parts, checkersFolder, "checker"); err != nil {
		return Fetched{}, err
	}
	out := Fetched{Owner: map[string]model.Root{}}
	chosen := map[string]given{}
	for _, part := range parts {
		out.List.Contract = cmp.Or(out.List.Contract, part.Got.List.Contract)
		if err := choose(chosen, part, read); err != nil {
			return Fetched{}, err
		}
	}
	for _, at := range sortedKeys(chosen) {
		out.Owner[at] = chosen[at].part.Got.Root
		out.List.Files = append(out.List.Files, chosen[at].entry)
	}
	return out, nil
}

// choose takes into chosen the files part places and runs, beside those of the
// releases before it.
func choose(chosen map[string]given, part Part, read func(model.Root, string) ([]byte, error)) error {
	for _, e := range part.Got.List.Files {
		if !placedOrRun(e.Path) {
			continue
		}
		next := given{part: part, entry: e}
		was, had := chosen[e.Path]
		switch {
		case !had:
			chosen[e.Path] = next
		case was.entry.Digest != e.Digest:
			kept, err := onePreset(was, next, read)
			if err != nil {
				return err
			}
			chosen[e.Path] = kept
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name, digest := range a {
		if other, held := b[name]; !held || other != digest {
			return false
		}
	}
	return true
}

// oneJSONValue is what data says, where it is one JSON value, in canon's one
// writing of it, so two files that say the same value give the same text.
func oneJSONValue(data []byte) (string, bool) {
	v, err := canon.Decode(data)
	if err != nil {
		return "", false
	}
	out, err := canon.Encode(v, canon.Canonical)
	return string(out), err == nil
}

func placedOrRun(at string) bool {
	return strings.HasPrefix(at, presetsFolder) || strings.HasPrefix(at, pluginsFolder) || strings.HasPrefix(at, checkersFolder)
}

// oneEach holds every name under folder to the same files in each release that
// has it: a version of a plugin is one of those files' folders.
func oneEach(parts []Part, folder, what string) error {
	type held struct {
		rulebook string
		files    map[string]string
	}
	first := map[string]held{}
	for _, part := range parts {
		named := map[string]map[string]string{}
		for _, e := range part.Got.List.Files {
			rest, under := strings.CutPrefix(e.Path, folder)
			name, file, deep := strings.Cut(rest, "/")
			if !under || !deep {
				continue
			}
			if named[name] == nil {
				named[name] = map[string]string{}
			}
			named[name][file] = e.Digest
		}
		for _, name := range sortedKeys(named) {
			was, had := first[name]
			if !had {
				first[name] = held{part.Rulebook, named[name]}
				continue
			}
			if !sameFiles(was.files, named[name]) {
				return &Clash{fmt.Sprintf("the rulebooks %s and %s both hold the %s %s, and not the same one: a project runs one, so they release the same", was.rulebook, part.Rulebook, what, name)}
			}
		}
	}
	return nil
}

// given is one release's file.
type given struct {
	part  Part
	entry Entry
}

// onePreset is which of two releases' differing files at one path stands.
func onePreset(was, next given, read func(model.Root, string) ([]byte, error)) (given, error) {
	at := was.entry.Path
	clash := &Clash{fmt.Sprintf("the rulebooks %s and %s give %s differently: a project places one", was.part.Rulebook, next.part.Rulebook, at)}
	if !strings.HasPrefix(at, presetsFolder) {
		return given{}, clash
	}
	var values [2]string
	var parsed [2]bool
	for i, f := range []given{was, next} {
		data, err := read(f.part.Got.Root, at)
		if err != nil {
			return given{}, fmt.Errorf("read %s of the rulebook %s: %w", at, f.part.Rulebook, err)
		}
		if digest.Hex(data) != f.entry.Digest {
			return given{}, fmt.Errorf("%s of the rulebook %s is not the file its release lists", at, f.part.Rulebook)
		}
		values[i], parsed[i] = oneJSONValue(data)
	}
	switch {
	case parsed[1] && values[1] == "{}":
		return was, nil
	case parsed[0] && values[0] == "{}":
		return next, nil
	case parsed[0] && parsed[1] && values[0] == values[1]:
		return was, nil
	}
	return given{}, clash
}

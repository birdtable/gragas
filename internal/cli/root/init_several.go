package root

// A project follows several rulebooks: --rulebook, --from, --version and
// --content-hash are then given once for each, in the pin's order.

import (
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// eachFlag is a flag given once for each rulebook: the first sets first, and
// each later one is added to more. It is a pflag.SliceValue, so a line the run
// prints says each.
type eachFlag struct {
	first *string
	more  *[]string
	set   bool
}

// String is the first value.
func (e *eachFlag) String() string { return *e.first }

// Type is a plain string's, as each use of the flag takes one.
func (*eachFlag) Type() string { return "string" }

// Set takes one use of the flag.
func (e *eachFlag) Set(v string) error { return e.Append(v) }

// Append takes one more value.
func (e *eachFlag) Append(v string) error {
	if !e.set {
		*e.first, e.set = v, true
		return nil
	}
	*e.more = append(*e.more, v)
	return nil
}

// Replace takes values for those given.
func (e *eachFlag) Replace(values []string) error {
	e.set, *e.more = false, nil
	for _, v := range values {
		if err := e.Append(v); err != nil {
			return err
		}
	}
	return nil
}

// GetSlice is each value given.
func (e *eachFlag) GetSlice() []string { return append([]string{*e.first}, *e.more...) }

// valueAt is the value at i of values, "" where there is none.
func valueAt(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

// further is the rulebooks f names beside the first.
func (f *initFlags) further() []coreapi.FurtherRulebook {
	var out []coreapi.FurtherRulebook
	for i, name := range f.moreRulebooks {
		out = append(out, coreapi.FurtherRulebook{Rulebook: name, Source: valueAt(f.moreSources, i), Version: valueAt(f.moreVersions, i), ContentHash: valueAt(f.moreHashes, i)})
	}
	return out
}

// uneven is why the values of the flags given once for each rulebook do not
// pair up, "" when they do. versioned says --version was given or filled.
func (f *initFlags) uneven(versioned bool) string {
	n := len(f.moreRulebooks)
	odd := func(values []string) bool { return len(values) > 0 && len(values) != n }
	if len(f.moreSources) != n || odd(f.moreVersions) || odd(f.moreHashes) || n > 0 && versioned && len(f.moreVersions) == 0 {
		return "give --rulebook and --from once for each rulebook the project follows, and --version and --content-hash once for each or not at all"
	}
	return ""
}

// atEntries sets from pin's further entries what no flag gave.
func (f *initFlags) atEntries(given func(string) bool, pin model.Pin, fill map[string][]string) {
	var rulebooks, sources, versions []string
	for _, e := range pin.More {
		rulebooks, sources, versions = append(rulebooks, e.Rulebook), append(sources, e.Source), append(versions, e.Version)
	}
	if !given("rulebook") {
		f.moreRulebooks = rulebooks
	}
	if !given("from") {
		f.moreSources = sources
	}
	if !given("version") {
		f.moreVersions = versions
		if len(versions) > 0 {
			fill["version"] = append(fill["version"], versions...)
		}
	}
}

// keepStaying sets what no flag gave of a pin of several that init replaces:
// the further rulebooks and their sources, and, where --version isn't given,
// the version of each entry that stays, so that none is moved by the newest
// release its source lists.
func (f *initFlags) keepStaying(given func(string) bool, pin model.Pin, goes []bool) {
	if len(pin.More) == 0 {
		return
	}
	if !given("rulebook") && !given("from") {
		for _, e := range pin.More {
			f.moreRulebooks, f.moreSources = append(f.moreRulebooks, e.Rulebook), append(f.moreSources, e.Source)
		}
	}
	if given("version") {
		return
	}
	for i, e := range pin.Entries() {
		version := e.Version
		if goes[i] {
			version = ""
		}
		f.stayed = append(f.stayed, version)
	}
	if v := f.stays(0); v != "" {
		f.version = v
	}
}

// stays is the version the entry at i stays at, "" where the newest is taken.
func (f *initFlags) stays(i int) string {
	return valueAt(f.stayed, i)
}

// hashesOf is the hash of each release a form names, the first's first.
func hashesOf(first string, more []coreapi.FurtherRulebook) []string {
	out := []string{first}
	for _, m := range more {
		out = append(out, m.ContentHash)
	}
	return out
}

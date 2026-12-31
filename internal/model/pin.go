package model

import "strings"

// Pin is a project's pin, the one small file in which a repository names its
// rulebook (.gragas/pin.json). The file is one JSON object in any layout, with
// format, rulebooks, a list of one entry, and tags. This type is what gragas
// reads from it, not the file's own form: Rulebook, Source, Version, Places and
// Publishers are the entry's members, with Rulebook its name.
type Pin struct {
	// Rulebook is the rulebook's short name, never empty.
	Rulebook string `json:"rulebook"`
	// Source is where the rulebook is. With no Version, a folder of the
	// repository, relative to the folder that holds .gragas/, slash-separated,
	// with no empty, "." or ".." step and no slash at either end; "." alone is
	// that folder itself. With a Version, where its releases are fetched
	// from: a git host, a mirror or a path on this machine, never a folder of
	// the repository.
	Source string `json:"source"`
	// Tags are the tags the project declares, each dimension:name, none twice,
	// in the pin's order. The "part" dimension names the parts in play, at
	// least one, and "kind" the kinds of program (spec 16.2, S73), by which
	// status and the agent files filter and which a manifest narrows.
	Tags []string `json:"tags"`
	// Format is the pin file's own version, an integer from 1 up to the one
	// this gragas reads, named as the lock's is. It is not the rulebook's
	// format.
	Format int `json:"format"`
	// Version is the release the project follows, a semantic version with no
	// v; its tag is v and the version. Empty when the rulebook is a folder of
	// the repository.
	Version string `json:"version,omitzero"`
	// Places are what the project names, by a place's id: a list of texts,
	// one bare text where the place takes one, or a list by each group's
	// name; nil where the project names nothing.
	Places map[string]any `json:"places,omitzero"`
	// Publishers are the publishers of checker code a person of this project
	// said yes to, each by the name a release gives it (PublisherName), in
	// byte order, none twice; nil when the pin names none. Set only with a
	// Version. A name is text a release states: the lock's fingerprint of
	// the release holds the code itself.
	Publishers []string `json:"publishers,omitzero"`
	// Skips are the rules the project leaves out, in the pin's order. No
	// writer of the whole pin writes them: a write leaves them as they stand.
	Skips []Skip `json:"skip,omitzero"`
	// Levels are how loud the project has its rules, in the pin's order. No
	// writer of the whole pin writes them.
	Levels []PinLevel `json:"level,omitzero"`
	// Changes are the values the project gives rules, in the pin's order. No
	// writer of the whole pin writes them.
	Changes []PinChange `json:"change,omitzero"`
	// Prefer are rulebooks of the pin, the one that goes first before the
	// others where they want one setting differently.
	Prefer []string `json:"prefer,omitzero"`
	// Same pairs an old rule id with a new one, in the pin's order: what names
	// the old rule counts for the new one. No writer of the whole pin adds one.
	Same []PinPair `json:"same,omitzero"`
	// Require are the fields every skip, change and level line of the project
	// and its packages must hold, in the pin's order; nil asks for none.
	Require []string `json:"require,omitzero"`
	// NotOurRenderings are folders of the project whose exported pages check
	// doesn't judge: what they hold renders another book, as test data.
	NotOurRenderings []NotOurRendering `json:"not_our_renderings,omitzero"`
	// Take is what the project takes from the rulebook, in the pin's order;
	// nil takes every rule that fits.
	Take []Take `json:"take,omitzero"`
	// Own is the folder of the project's own rules, in a rulebook's own form,
	// relative to the folder that holds .gragas/; empty when it has none.
	Own string `json:"own,omitzero"`
	// Name is the word the ids of the project's own rules begin with, set
	// with Own and never without it.
	Name string `json:"name,omitzero"`
	// Private is whether the project says it is private: only then are a
	// private rulebook's texts built into it.
	Private bool `json:"private,omitzero"`
	// More are the pin's second and later entries of rulebooks, in the pin's
	// order; nil for a pin of one. Entries gives all of them.
	More []PinEntry `json:"more,omitzero"`
}

// PinPair is one line of the pin's same.
type PinPair struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// PinEntry is one entry of a pin's rulebooks, its members as Pin's of the same
// names are.
type PinEntry struct {
	Rulebook   string         `json:"rulebook"`
	Source     string         `json:"source"`
	Version    string         `json:"version,omitzero"`
	Places     map[string]any `json:"places,omitzero"`
	Publishers []string       `json:"publishers,omitzero"`
	Take       []Take         `json:"take,omitzero"`
}

// Entries are the pin's rulebooks, the first among them, in the pin's order.
func (p Pin) Entries() []PinEntry {
	return append([]PinEntry{{Rulebook: p.Rulebook, Source: p.Source, Version: p.Version, Places: p.Places, Publishers: p.Publishers, Take: p.Take}}, p.More...)
}

// The dimensions whose tags choose rules: a rule's scope names parts and kinds.
const (
	PartDimension = "part"
	KindDimension = "kind"
)

// A MissingTag is a package that declares no tag of a dimension that asks for
// one: it refuses an answer about the package, or warns of it.
type MissingTag struct {
	Package   string
	Dimension string
	// Warns is a dimension that warns. The zero value refuses.
	Warns bool
}

// BaseLayer is the slug of the layer every project follows.
const BaseLayer = "base"

// TagName is a tag of the rulebook as a project declares it, dimension:name:
// its id without its own dimension's name in front, so the kind kind.cli is
// kind:cli, and a part's tag stays its slug.
func TagName(dimension, tag string) string {
	return dimension + ":" + strings.TrimPrefix(tag, dimension+".")
}

// DeclaredTags are parts and kinds as a pin declares them.
func DeclaredTags(parts, kinds []string) []string {
	var tags []string
	for _, p := range parts {
		tags = append(tags, PartDimension+":"+p)
	}
	for _, k := range kinds {
		tags = append(tags, KindDimension+":"+k)
	}
	return tags
}

// Parts are the names of the pin's part tags, in its order.
func (p Pin) Parts() []string { return p.named(PartDimension) }

// Kinds are the names of the pin's kind tags, in its order; nil when none.
func (p Pin) Kinds() []string { return p.named(KindDimension) }

func (p Pin) named(dimension string) []string {
	var names []string
	for _, t := range p.Tags {
		if name, ok := strings.CutPrefix(t, dimension+":"); ok {
			names = append(names, name)
		}
	}
	return names
}

// NotOurRendering is a folder the pin leaves out of the check of exports, and
// why where the project says it.
type NotOurRendering struct {
	Folder string `json:"folder"`
	Reason string `json:"reason,omitzero"`
}

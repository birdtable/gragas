package coreapi

// The project form of init over several rulebooks: each release is read, held
// to its own hash and said yes to on its own, and the project is set up on the
// join of them (joinedRelease).

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FurtherRulebook is a rulebook a project follows beside the first: the answers
// that name its release, as the members of ProjectInit of the same names do.
type FurtherRulebook struct {
	Rulebook, Source, Version, ContentHash string
}

// each is f once for each rulebook it names, in the pin's order, each form
// naming its one.
func (f ProjectInit) each() []ProjectInit {
	first := f
	first.More = nil
	if !f.Installed.takes(f.Rulebook) {
		first.taken = packageTaken{}
	}
	out := []ProjectInit{first}
	for _, m := range f.More {
		v := first
		v.taken = packageTaken{}
		if f.Installed.takes(m.Rulebook) {
			v.taken = f.taken
		}
		v.Rulebook, v.Source, v.Version, v.ContentHash = m.Rulebook, m.Source, m.Version, m.ContentHash
		v.lockCommit = heldCommit(f.wasLock, m.Rulebook, m.Version, m.ContentHash, "")
		out = append(out, v)
	}
	return out
}

// releasesOf are the releases got holds, one for each rulebook.
func releasesOf(got pinnedRelease) []pinnedRelease {
	if len(got.entries) == 0 {
		return []pinnedRelease{got}
	}
	return got.entries
}

// entryFault is a release of one of several rulebooks that was not read: of is
// the form that names it.
type entryFault struct {
	of  ProjectInit
	err error
}

func (e *entryFault) Error() string { return e.err.Error() }
func (e *entryFault) Unwrap() error { return e.err }

// readReleases is the releases f names, joined into one.
func readReleases(ctx context.Context, p port.Ports, f ProjectInit) (pinnedRelease, error) {
	var names []string
	var entries []pinnedRelease
	for _, v := range f.each() {
		got, err := readOneRelease(ctx, p, v)
		if err != nil {
			return pinnedRelease{}, &entryFault{of: v, err: err}
		}
		names, entries = append(names, v.Rulebook), append(entries, got)
	}
	return joinedRelease(p.Tree, names, entries)
}

// hashed is f with each hash it lacks taken from the release read for it.
func (f ProjectInit) hashed(got pinnedRelease) ProjectInit {
	of := releasesOf(got)
	if f.ContentHash == "" {
		f.ContentHash = of[0].held.Hash
	}
	f.More = slices.Clone(f.More)
	for i := range f.More {
		if f.More[i].ContentHash == "" && i+1 < len(of) {
			f.More[i].ContentHash = of[i+1].held.Hash
		}
	}
	return f
}

// hashesGiven says whether f names the hash of each release.
func (f ProjectInit) hashesGiven() bool {
	return !slices.ContainsFunc(f.each(), func(v ProjectInit) bool { return v.ContentHash == "" })
}

// codeYeses are the yeses of each rulebook's release, in the pin's order.
type codeYeses []codeYes

// publishersOf are the publishers the pin's entry i is to name.
func (c codeYeses) publishersOf(i int) []string {
	if i >= len(c) {
		return nil
	}
	return c[i].answer.Publishers
}

// on is pin with each entry naming the publishers of its release.
func (c codeYeses) on(pin model.Pin) model.Pin {
	pin.Publishers = c.publishersOf(0)
	pin.More = slices.Clone(pin.More)
	for i := range pin.More {
		pin.More[i].Publishers = c.publishersOf(i + 1)
	}
	return pin
}

func (c codeYeses) moves() bool { return slices.ContainsFunc(c, codeYes.moves) }

func (c codeYeses) sections() []model.Section {
	var out []model.Section
	for _, y := range c {
		out = append(out, y.sections()...)
	}
	return out
}

func (c codeYeses) entries() []format.Entry {
	var out []format.Entry
	for _, y := range c {
		out = append(out, y.entries()...)
	}
	return out
}

// unanswered is why the first release with a check that has no yes can't be
// applied, and the line that names every publisher that has none.
func (c codeYeses) unanswered(applies string) (why string, way wayOn) {
	var open []project.CheckerCode
	at := -1
	for i, y := range c {
		if len(y.answer.Open) > 0 && at < 0 {
			at = i
		}
		open = append(open, y.answer.Open...)
	}
	if at < 0 {
		return "", wayOn{}
	}
	why, _ = c[at].unanswered(applies)
	all := c[at]
	all.answer.Open = open
	_, way = all.unanswered(applies)
	return why, way
}

func (c codeYeses) refusal(applies string) error {
	why, way := c.unanswered(applies)
	if why == "" {
		return nil
	}
	return &apply.RefusedError{Reason: why, Hint: way.hint, Advice: way.advice}
}

// answerEach judges the publishers f says yes to over each release read: a yes
// counts for the rulebooks whose checks its publisher has, and one that no
// release has a check by is refused.
func (f ProjectInit) answerEach(p port.Ports, root model.Root, got pinnedRelease) (codeYeses, error) {
	forms, releases := f.each(), releasesOf(got)
	if len(releases) == 1 {
		y, err := answerCode(f.Rulebook, f.Version,
			project.CodeAsk{Recorded: f.publishersThere(p, root), Given: f.Publishers, Code: codeOf(got.code)}, f.say)
		return codeYeses{y}, err
	}
	asked := make([]entryCode, len(forms))
	for i, v := range forms {
		asked[i] = entryCode{v.Rulebook, v.Version, v.publishersThere(p, root), codeOf(releases[i].code)}
	}
	return answerEntries(asked, f.Publishers, f.say)
}

// entryCode is the release of one entry of a pin as a yes is judged over it:
// the publishers the entry names and the checks the release ships.
type entryCode struct {
	rulebook, version string
	recorded          []string
	code              []project.CheckerCode
}

// answerEntries judges given over each of several releases.
func answerEntries(asked []entryCode, given []string, say func(string) string) (codeYeses, error) {
	if err := publishersFormed(given); err != nil {
		return nil, err
	}
	var out codeYeses
	borne := map[string]bool{}
	for _, e := range asked {
		has := project.PublishersOf(e.code)
		var its []string
		for _, name := range given {
			if slices.Contains(has, name) {
				its, borne[name] = append(its, name), true
			}
		}
		y, err := answerCode(e.rulebook, e.version, project.CodeAsk{Recorded: e.recorded, Given: its, Code: e.code}, say)
		if err != nil {
			return nil, err
		}
		out = append(out, y)
	}
	none := slices.DeleteFunc(slices.Clone(given), func(name string) bool { return borne[name] })
	if len(none) > 0 {
		return nil, &apply.RefusedError{
			Reason: "no check of a release named is by " + (codeYes{say: say}).names(none) + ", so there is nothing to say yes to",
			Hint:   "leave out each " + publisherFlag + " the plan names no check of", Advice: true,
		}
	}
	return out, nil
}

// pluginRows are, for several rulebooks, the plugins each release ships, as the
// lock holds them; nil for one.
func pluginRows(tree port.Tree, got pinnedRelease) ([]releasePlugged, error) {
	var out []releasePlugged
	for _, e := range got.entries {
		shipped, err := releasedPlugins(tree, e.held)
		if err != nil {
			return nil, err
		}
		out = append(out, releasePlugged{rulebook: e.pin.rulebook, shipped: shipped, hash: e.held.Hash})
	}
	return out, nil
}

// releasePlugged is one release's rulebook, plugins and hash.
type releasePlugged struct {
	rulebook string
	shipped  []releasedPlugin
	hash     string
}

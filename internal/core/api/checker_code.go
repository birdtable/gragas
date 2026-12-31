package coreapi

// Where the checker code of an entry stands: what a build request tells a
// plugin of it. The plugin writes an import of that code into the file the
// project's tool loads, so it is told only of code this run held to be the
// pinned release's, at the place Node takes it from.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// checkerEntry is the file of a checker's folder that the built file imports,
// which the plugin writes. A plugin is told where checker code stands where it
// needs the feature, and refused where it does not and a checker has this file.
const checkerEntry = "dist/plugin/index.js"

// nearerPackageError is the not ready of code Node takes before the package
// the lock names, which check says as a finding too.
type nearerPackageError struct {
	*apply.NotReadyError
	nearer nearerCode
	place  string
}

// nearerCode is what Node takes before the package the lock names, at "" for
// nothing: another package's folder, or a package.json above the built file
// that answers the import itself, and then why says how.
type nearerCode struct{ at, why string }

func (e *nearerPackageError) Unwrap() error { return e.NotReadyError }

// checkerSite is what says, beside the release's files, where the checker code
// of an entry stands in a project.
type checkerSite struct {
	// rulebook and version are the pin's, version "" for no release.
	rulebook, version string
	// listed are the checks the release lists.
	listed []model.ListedChecker
	// publishers are the ones the pin names once the command's yes is recorded.
	publishers []string
	// place is the installed package the lock names, "" for none.
	place string
	// by is, in a join of releases, the site of the entry each listed checker
	// is taken from, nil for one release. A publisher vouches for its own
	// entry's checkers alone.
	by map[string]checkerSite
	// release is, for a site of by, its entry's release.
	release release.Fetched
}

// of is the site the checker name is taken from.
func (s checkerSite) of(name string) checkerSite {
	if at, ok := s.by[name]; ok {
		return at
	}
	return s
}

// checkerSiteOf is the checkerSite of the project at l for the release got,
// the place of its package the one the lock names, and given the publishers
// this command says yes to.
func checkerSiteOf(l project.Loaded, got pinnedRelease, given []string) checkerSite {
	if got.entries != nil {
		return joinedSite(l, got, given)
	}
	s := checkerSite{rulebook: l.Pin.Rulebook, version: got.pin.version, listed: got.code, publishers: slices.Concat(l.Pin.Publishers, given)}
	s.place = ownRelease(l, l.Records.Lock).Package
	return s
}

// joinedSite is checkerSiteOf for a join of releases: each checker is taken
// from the earliest entry that lists it and names its publisher, and from the
// earliest that lists it where none does.
func joinedSite(l project.Loaded, got pinnedRelease, given []string) checkerSite {
	out := checkerSite{rulebook: l.Pin.Rulebook, version: got.pin.version, by: map[string]checkerSite{}}
	vouched := map[string]bool{}
	for i, e := range got.entries {
		at := checkerSiteOf(l.Of(i), e, given)
		at.release = e.held
		for _, c := range e.code {
			named := slices.Contains(at.publishers, c.Publisher)
			if _, had := out.by[c.Name]; !had || named && !vouched[c.Name] {
				out.by[c.Name], vouched[c.Name] = at, named
			}
		}
	}
	return out
}

// checkersOf are the checkers the bindings behind each entry name, by the key
// and target a build entry has, and the rules that name each checker.
func checkersOf(entries []link.Entry) (of map[[2]string]string, rules map[string][]string) {
	of, rules = map[[2]string]string{}, map[string][]string{}
	for _, e := range entries {
		at := [2]string{e.Binding.Key, string(e.Binding.Target)}
		for _, b := range append([]link.Bound{{Binding: e.Binding}}, e.Bound...) {
			name := b.Binding.Checker
			if name == "" {
				continue
			}
			of[at] = name
			for _, r := range e.Rules {
				if !slices.Contains(rules[name], string(r)) {
					rules[name] = append(rules[name], string(r))
				}
			}
		}
	}
	return of, rules
}

// placeCheckers sets on each entry of packages that names a checker where its
// code stands, and answers the sites of the code it named, one a rulebook. A
// checker it cannot say that of ends the build, named with its rules and why:
// the plugin builds no file of an entry it is told no code of.
func (o ownSettings) placeCheckers(ctx context.Context, m plugin.Tool, in projectBooked, entries []link.Entry, packages []plugin.BuildPackage) ([]checkerSite, error) {
	of, rules := checkersOf(entries)
	takes := slices.Contains(m.Needs, plugin.FeatureEntryChecker)
	// a tool whose checkers are not imported by a built file is told nothing
	if !takes && !slices.ContainsFunc(slices.Collect(maps.Values(of)), func(name string) bool { return holdsEntry(in.release.List.Files, name) }) {
		return nil, nil
	}
	sent := map[string][]*plugin.BuildChecker{}
	for _, p := range packages {
		for i := range p.Entries {
			name, named := of[[2]string{p.Entries[i].Key, string(p.Entries[i].Target)}]
			if !named {
				continue
			}
			code := &plugin.BuildChecker{Package: in.checkers.of(name).rulebook, Folder: path.Join(model.CheckersDir, name)}
			p.Entries[i].Checker = code
			sent[name] = append(sent[name], code)
		}
	}
	if len(sent) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(sent))
	for name := range sent {
		names = append(names, name)
	}
	slices.Sort(names)
	refused := func(name, why string) *apply.NotReadyError {
		return &apply.NotReadyError{Hint: "gragas upgrade", Reason: saidSentence(fmt.Sprintf("the files of %s are not built: %s holds the checker %s, and %s",
			m.Tool, strings.Join(rules[name], ", "), model.ShownApart(name), why), o.say)}
	}
	if !takes {
		return nil, refused(names[0], fmt.Sprintf("the plugin %s@%s does not need %s, so it takes no checker code", m.Name, m.Version, plugin.FeatureEntryChecker))
	}
	var sites []checkerSite
	for _, name := range names {
		site := in.checkers.of(name)
		if why := site.unlisted(name, m.Tool, in.release.List.Files); why != "" {
			return nil, refused(name, why)
		}
		if !slices.ContainsFunc(sites, func(s checkerSite) bool { return s.rulebook == site.rulebook }) {
			sites = append(sites, site)
		}
	}
	for _, site := range sites {
		first := names[slices.IndexFunc(names, func(name string) bool { return in.checkers.of(name).rulebook == site.rulebook })]
		if err := o.siteBuilds(ctx, m, in, site, func(why string) *apply.NotReadyError { return refused(first, why) }); err != nil {
			return nil, err
		}
	}
	return sites, nil
}

// siteBuilds is why the tool m cannot build with the checkers of site, nil
// where it can.
func (o ownSettings) siteBuilds(ctx context.Context, m plugin.Tool, in projectBooked, site checkerSite, refused func(why string) *apply.NotReadyError) error {
	of := in
	of.checkers = site
	if in.checkers.by != nil {
		of.release = site.release
	}
	why, err := o.notInstalled(ctx, of)
	if err != nil {
		return err
	}
	if why != "" {
		return refused(why)
	}
	why, nearer, err := o.notReached(site, path.Join(o.folder, project.PlaceFile{Tool: m.Tool}.Path()))
	switch {
	case err != nil:
		return err
	case nearer.at != "":
		return &nearerPackageError{NotReadyError: refused(why), nearer: nearer, place: site.place}
	case why != "":
		return refused(why)
	}
	return nil
}

// holdsEntry is whether held has the built file of the checker name.
func holdsEntry(held []release.Entry, name string) bool {
	at := path.Join(model.CheckersDir, name, checkerEntry)
	return slices.ContainsFunc(held, func(e release.Entry) bool { return e.Path == at })
}

// unlisted is why the release, whose files are held, gives no code of the
// checker name for tool to import, "" where it does.
func (s checkerSite) unlisted(name, tool string, held []release.Entry) string {
	i := slices.IndexFunc(s.listed, func(c model.ListedChecker) bool { return c.Name == name })
	switch {
	case s.version == "":
		return "the project pins no release"
	case !release.PackageName(s.rulebook):
		return "the rulebook's name is no package name"
	case i < 0:
		return "the release lists no checker of that name"
	}
	c := s.listed[i]
	switch {
	case c.ByReference:
		return "it is the checker of another rulebook, and gragas takes code from the project's own release alone"
	case c.Tool != tool:
		return "the release lists it for another tool than " + tool
	case !slices.Contains(s.publishers, c.Publisher):
		return "the pin does not name its publisher " + model.ShownApart(c.Publisher)
	}
	if !holdsEntry(held, name) {
		return "the release holds no " + model.ShownApart(path.Join(model.CheckersDir, name, checkerEntry)) + ", so the checker was not built"
	}
	return ""
}

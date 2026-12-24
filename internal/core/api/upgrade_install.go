package coreapi

// The install line of an upgrade: what init would print for the target
// release, for each tool whose packages or line differ from those of the
// release the lock holds. Nothing is written and no installer starts.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// installSide is one release of an upgrade as its install lines are made: the
// ask init's line is made from, and the tools the pin's parts use of it.
type installSide struct {
	ask   ProjectWiringAsk
	tools []string
}

// words are the install words of tool, nil where the release has no line of it.
func (s installSide) words(tool string) []string {
	m, ok := s.ask.Released[tool]
	if !ok || m.Wiring == nil || !slices.Contains(s.tools, tool) {
		return nil
	}
	return m.Wiring.Install
}

// packages are the versions of tool's packages by their names, and false where
// its words do not give each of them.
func (s installSide) packages(tool string) (map[string]string, bool, error) {
	words := s.words(tool)
	out := map[string]string{}
	if len(words) < 2 {
		return out, len(words) == 0, nil
	}
	filled, why, err := filledWords(namedPackages(words), s.ask)
	if err != nil {
		return nil, false, fmt.Errorf("the packages of %s: %w", tool, err)
	}
	if why != "" || len(filled) == 0 || AddressTyped(filled) != "" {
		return out, false, nil
	}
	for _, p := range filled {
		at := strings.LastIndex(p, "@")
		out[p[:at]] = p[at+1:]
	}
	return out, true, nil
}

// packageMoves are the packages that differ between the two, by name. One
// that left a tool's line is gone only where no line of the target, whose
// packages all are, holds it.
func packageMoves(was, is, all map[string]string) []string {
	var changed, added, gone []string
	for _, name := range slices.Sorted(maps.Keys(is)) {
		switch old, had := was[name]; {
		case !had:
			added = append(added, "added: "+name+" "+is[name])
		case old != is[name]:
			changed = append(changed, "changed: "+name+" "+old+" to "+is[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(was)) {
		if _, has := all[name]; !has {
			gone = append(gone, "gone: "+name+" "+was[name])
		}
	}
	return slices.Concat(changed, added, gone)
}

// installMoves are the lines of an upgrade's plan about the linters' packages:
// for each tool that differs, the target's line as init prints it and under it
// what changed, was added and is gone. was.ask.Released is nil where the held
// release's manifests could not be read: then each line stands whole, and one
// sentence says that the difference is not known. No line where nothing differs.
func installMoves(was, is installSide, manager packageManager) ([]string, error) {
	all := map[string]string{}
	for _, tool := range is.tools {
		of, _, err := is.packages(tool)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, of)
	}
	var out []string
	for _, tool := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(was.tools, is.tools)))) {
		lines, err := toolMoves(tool, was, is, all, manager)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	if was.ask.Released == nil && len(out) > 0 {
		out = append(out, "what changed since release "+modelplugin.Shown(was.ask.Version)+" is not known: its plugins' manifests could not be read")
	}
	return out, nil
}

// text is the install line of tool as init prints it, "" where there is none.
func (s installSide) text(tool string, manager packageManager) (string, error) {
	words := s.words(tool)
	if len(words) == 0 {
		return "", nil
	}
	text, err := installText(tool, words, s.ask, manager)
	if err != nil {
		return "", fmt.Errorf("the install line of %s: %w", tool, err)
	}
	return text, nil
}

// line sets the packages and the install line of tool as s gives them, and is
// false where one of them cannot be made.
func (s installSide) line(tool string, manager packageManager, packages *map[string]string, all *bool, text *string) bool {
	var unfilled, unmade error
	*packages, *all, unfilled = s.packages(tool)
	*text, unmade = s.text(tool, manager)
	return unfilled == nil && unmade == nil
}

// toolMoves are the lines of installMoves about tool.
func toolMoves(tool string, was, is installSide, all map[string]string, manager packageManager) ([]string, error) {
	now, nowAll, err := is.packages(tool)
	if err != nil {
		return nil, err
	}
	text, err := is.text(tool, manager)
	if err != nil {
		return nil, err
	}
	known := was.ask.Released != nil
	var old map[string]string
	var oldAll bool
	var before string
	var moves, unmade []string
	// the held release's line is only what the target's is compared with, so
	// one that cannot be made does not stop the move away from it
	if known && !was.line(tool, manager, &old, &oldAll, &before) {
		known = false
		unmade = []string{"what changed of the packages of " + tool + " is not known: the install line of release " + modelplugin.Shown(was.ask.Version) + " could not be made"}
	}
	if known {
		if oldAll && nowAll {
			moves = packageMoves(old, now, all)
		}
		if len(moves) == 0 && text == before {
			return nil, nil
		}
	}
	words := is.words(tool)
	if len(words) == 0 {
		return append(moves, unmade...), nil
	}
	// the steps are said whether or not the file is there: a person runs the
	// lines before the yes, and the plan must still read the same then
	steps, err := moduleFirst(tool, words, is.ask.Line, wired{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range steps {
		out = append(out, "where the line's module file is not there yet, first: "+s.Text)
	}
	// the command stands alone on its line, so that what is copied is the command
	out = append(out, text)
	// text is not "" here, so the target has a line of tool and its wiring
	if raises := installRaises(is.ask.Released[tool].Wiring); raises != "" {
		out = append(out, raises)
	}
	if waivesPeers(words, is.ask, manager) {
		out = append(out, peersWaived)
	}
	out = append(append(out, moves...), unmade...)
	if known && (!oldAll || !nowAll) {
		out = append(out, "what changed of the packages of "+tool+" is not known: a line of it names one with no version")
	}
	return out, nil
}

// manifestsUnread ends an upgrade whose target's plugin manifests gave err. A
// plugin that is refused is for the maintainer to mend. A file changed in this
// machine's cache, or one that cannot be read there, is no fault of the release.
func (r upgradeRead) manifestsUnread(to pinnedRelease, err error) error {
	const what = "the plugin manifests of release %s of %s: %v"
	ref, refused := errors.AsType[*release.Refused](err)
	switch {
	case refused && ref.Cause == release.PluginBad:
		return refusedOver(err, advise(r.maintainer("to mend release "+to.pin.version)), what, to.pin.version, to.pin.rulebook, err)
	case refused && ref.Cause == release.FileChanged:
		return refusedOver(err, advise("change nothing in the releases cache, "+againLine), what, to.pin.version, to.pin.rulebook, err)
	case refused:
		return fmt.Errorf("the manifests of the release to install from: %w", err)
	}
	// the manifests are read from the cache's copy
	return notReadyUpgrade(advise(cacheReach), what, to.pin.version, to.pin.rulebook, err)
}

// upgradeInstall is installMoves for the two releases r moves between, none
// where r is given no line maker.
func (r upgradeRead) upgradeInstall(from, to pinnedRelease, version string) ([]string, error) {
	if r.line == nil {
		return nil, nil
	}
	parts, kinds := r.l.Pin.Parts(), r.l.Pin.Kinds()
	side := func(p pinnedRelease, version string) (installSide, error) {
		released, err := releasedTools(r.p.Tree, p.held)
		ask := ProjectWiringAsk{Line: r.line, Source: p.source, Version: version, Released: released}
		return installSide{ask: ask, tools: usedTools(p.book, parts, kinds)}, err
	}
	was, err := side(from, r.lock.ReleaseVersion())
	if err != nil {
		was.ask.Released = nil // the held release's manifests are refused
	}
	is, err := side(to, version)
	if err != nil {
		return nil, r.manifestsUnread(to, err)
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return nil, fmt.Errorf("the project's folder: %w", err)
	}
	folder, above := repo, fs.FS(nil)
	if r.l.Folder == "" || r.l.Folder == "." {
		above = repositoryAbove(r.p.Tree, model.Root(r.l.Root))
	} else {
		if folder, err = fs.Sub(repo, r.l.Folder); err != nil {
			return nil, fmt.Errorf("the project's folder: %w", err)
		}
		above = repo
	}
	return installMoves(was, is, packageManagerBelow(folder, above))
}

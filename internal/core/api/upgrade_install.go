package coreapi

// The install line of an upgrade: what init would print for the target
// release, for each tool whose packages or line differ from those of the
// release the lock holds. Nothing is written and no installer starts.

import (
	"context"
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

// targetPackages are the packages of all the target's lines, by name. all is
// false where a line does not give each of its own.
type targetPackages struct {
	at  map[string]string
	all bool
}

// packageMoves are the packages that differ between the two, by name. One
// that left a tool's line is gone only where no line of the target, whose
// packages all are, holds it, and each line gives its packages.
func packageMoves(was, is map[string]string, all targetPackages) []string {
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
		switch _, has := all.at[name]; {
		case has:
		case all.all:
			gone = append(gone, "gone: "+name+" "+was[name])
		default:
			gone = append(gone, "not known whether gone: "+name+" "+was[name]+", since a line of the new release names a package with no version")
		}
	}
	return slices.Concat(changed, added, gone)
}

// installMoves are the lines of an upgrade's plan about the linters' packages:
// for each tool that differs, the target's line as init prints it and under it
// what changed, was added and is gone. was.ask.Released is nil where the held
// release's manifests could not be read: then each line stands whole, and one
// sentence says that the difference is not known, also where the target has no
// line and only packages of the held release may be left. No line where nothing
// differs.
func installMoves(was, is installSide, manager packageManager) ([]string, error) {
	was.ask.peersWaived = anyWaivesPeers(was.tools, was.ask, manager)
	is.ask.peersWaived = anyWaivesPeers(is.tools, is.ask, manager)
	all := targetPackages{at: map[string]string{}, all: true}
	for _, tool := range is.tools {
		of, each, err := is.packages(tool)
		if err != nil {
			return nil, err
		}
		maps.Copy(all.at, of)
		all.all = all.all && each
	}
	var out []string
	for _, tool := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(was.tools, is.tools)))) {
		lines, err := toolMoves(tool, was, is, all, manager)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	if was.ask.Released == nil && len(was.tools)+len(out) > 0 {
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

// toolLine is the install line of one tool in one release: its words, filled in
// where the release fills them, its packages, whether they are all known, and
// its text as init prints it.
type toolLine struct {
	words    []string
	packages map[string]string
	all      bool
	text     string
}

// made is the line of tool, with no words where the release has none.
func (s installSide) made(tool string, manager packageManager) (toolLine, error) {
	out := toolLine{words: s.words(tool)}
	filled, why, err := filledWords(out.words, s.ask)
	if err != nil {
		return toolLine{}, fmt.Errorf("the words of %s: %w", tool, err)
	}
	if why == "" {
		out.words = filled
	}
	if out.packages, out.all, err = s.packages(tool); err != nil {
		return toolLine{}, err
	}
	out.text, err = s.text(tool, manager)
	return out, err
}

// line sets out to the line of tool, and is false where it cannot be made.
func (s installSide) line(tool string, manager packageManager, out *toolLine) bool {
	var unmade error
	*out, unmade = s.made(tool, manager)
	return unmade == nil
}

// others are the words of the line that name no package: the command and its flags.
func (l toolLine) others() []string {
	var out []string
	for i, w := range l.words {
		if i < 2 || strings.HasPrefix(w, "-") {
			out = append(out, w)
		}
	}
	return out
}

// lineMoves are the sentences on what differs between tool's line in the held
// release and in the target. A word that names no package is said to have changed
// and not shown: the packages alone would read as the whole difference.
func lineMoves(tool string, was, is toolLine, all targetPackages) []string {
	var out []string
	if was.all && is.all {
		out = packageMoves(was.packages, is.packages, all)
	}
	if len(was.words) > 0 && len(is.words) > 0 && !slices.Equal(was.others(), is.others()) {
		out = append(out, "the line's other words changed: compare it with the one you ran before")
	}
	if !was.all || !is.all {
		out = append(out, "what changed of the packages of "+tool+" is not known: a line of it names one with no version")
	}
	return out
}

// toolMoves are the lines of installMoves about tool.
func toolMoves(tool string, was, is installSide, all targetPackages, manager packageManager) ([]string, error) {
	now, err := is.made(tool, manager)
	if err != nil {
		return nil, err
	}
	var old toolLine
	var moves []string
	switch {
	case was.ask.Released == nil:
	case !was.line(tool, manager, &old):
		// the held release's line is only what the target's is compared with, so
		// one that cannot be made does not stop the move away from it
		moves = []string{"what changed of the packages of " + tool + " is not known: the install line of release " + modelplugin.Shown(was.ask.Version) + " could not be made"}
	case now.text == old.text && slices.Equal(now.words, old.words):
		return nil, nil
	default:
		moves = lineMoves(tool, old, now, all)
	}
	words := is.words(tool)
	if len(words) == 0 {
		return moves, nil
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
	out = append(out, now.text)
	// the target has a line of tool here, and so its wiring
	if raises := installRaises(is.ask.Released[tool].Wiring); raises != "" {
		out = append(out, raises)
	}
	if waivesPeers(words, is.ask, manager) {
		out = append(out, peersWaived)
	}
	return append(out, moves...), nil
}

// manifestsUnread ends a move whose target's plugin manifests gave err. A
// plugin that is refused is for the maintainer to mend. A file changed in this
// machine's cache, or one that cannot be read there, is no fault of the release.
func (r upgradeRead) manifestsUnread(to pinnedRelease, err error) error {
	const what = "the plugin manifests of release %s of %s: %v"
	ref, refused := errors.AsType[*release.Refused](err)
	switch {
	case refused && ref.Cause == release.PluginBad:
		return refusedOver(err, advise(r.maintainer("to mend release "+to.pin.version)), what, to.pin.version, to.pin.rulebook, err)
	case refused && ref.Cause == release.FileChanged:
		return refusedOver(err, advise("change nothing in the releases cache, "+r.again()), what, to.pin.version, to.pin.rulebook, err)
	case refused:
		return fmt.Errorf("the manifests of the release to install from: %w", err)
	}
	// the manifests are read from the cache's copy
	return notReadyUpgrade(advise(r.cacheReach()), what, to.pin.version, to.pin.rulebook, err)
}

// upgradeInstall is installMoves for the two releases r moves between, none
// where r is given no line maker.
func (r upgradeRead) upgradeInstall(ctx context.Context, from, to pinnedRelease, version string) ([]string, error) {
	if r.line == nil {
		return nil, nil
	}
	side := func(p pinnedRelease, version string) (installSide, error) {
		released, err := releasedTools(r.p.Tree, p.held)
		ask := ProjectWiringAsk{Line: r.line, Source: p.source, Version: version, Released: released}
		return installSide{ask: ask, tools: usedTools(p.book(), packageScopes(ctx, r.p, r.l, r.ask, p.book()))}, err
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

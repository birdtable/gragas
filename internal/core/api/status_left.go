package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// statusLeft is check's two numbers of rules that nothing checks, with a
// sentence for each row behind them. status opens no plugin: what a tool's
// plugin reads is taken from the manifests of the pinned release.
func statusLeft(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book, got *pinnedRelease) (model.StatusLeft, []string, error) {
	var none model.StatusLeft
	if ask.Readers.Refused != "" {
		return none, []string{"the rules nothing checks were not counted: " + ask.Readers.Refused}, nil
	}
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return none, nil, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, nested, err := takenUnits(ctx, p, repo, l, ask, takeOfBook{project.ImplicationsOf(book.Vocabulary), book.Rules})
	if err != nil {
		// status answered over such a package before it counted, and still does
		return none, []string{"the rules nothing checks were not counted: " + err.Error()}, nil
	}
	manifests, refused := releasedManifests(p.Tree, got)
	if len(refused) > 0 {
		return none, []string{"the rules nothing checks were not counted: " + refused[0].said()}, nil
	}
	sources, _ := withReleased(manifests, givingWay(sourcesOf(ask.Readers.Rows), manifests, refused))
	sc := scopeBook(book, units)
	asked, rows := ofOtherParts(book, units, sc, sources, partsShown{p: p, l: l, open: ask.OpenHistory}.look(ctx, repo, book, got, units, nested))
	open := unjudgedTools(notByContract(sc.all), sources, "no reader is held for this tool, so its rules were not checked")
	for _, s := range sources {
		if n := countOf(sc.all, s.Tool); s.Kind == audit.KindNoConfig && n > 0 {
			open = append(open, model.NotChecked{Tool: s.Tool, Bindings: n})
		}
	}
	gone := droppedEverywhere(everyTool(sc), sc, asked)
	for _, r := range askedNowhere(leftTools(book, sc.all, sources, lockedTools(p.Tree, got), nil, open), gone) {
		if r.Left != nil {
			rows = append(rows, r)
		}
	}
	counted := model.ProjectCheck{NotChecked: rows}
	var out model.StatusLeft
	out.NoPlugin, out.NoPluginMust = counted.Left(false)
	out.OtherParts, out.OtherPartsMust = counted.Left(true)
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, r.Msg)
	}
	return out, lines, nil
}

// withReleased is sources with each tool none of them reads whose plugin in the
// release names its tool's config files, and those tools. Only the names are
// taken: nothing of the plugin is run.
func withReleased(manifests map[string]plugin.Tool, sources []audit.Source) (all []audit.Source, added map[string]bool) {
	all, added = slices.Clone(sources), map[string]bool{}
	for _, tool := range slices.Sorted(maps.Keys(manifests)) {
		c := manifests[tool].Config
		if c == nil || len(c.Files) == 0 || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == tool }) {
			continue
		}
		added[tool] = true
		all = append(all, audit.Source{Tool: tool, Kind: audit.KindEntries, Files: c.Files, Beside: c.Beside})
	}
	return all, added
}

// refusedManifest is a plugin of the release whose manifest could not be read.
type refusedManifest struct {
	// tool is the plugin's folder in the release, named after its tool
	tool string
	why  error
}

// said is the refusal in the words check and status both give it.
func (r refusedManifest) said() string { return r.why.Error() }

// refusedRows is a row for each of refused whose tool a rule of bs is bound to.
// It names no tool, so it changes nothing in how the run ends: the rows that
// count the tool's bindings do that.
func refusedRows(refused []refusedManifest, bs []audit.Binding) []model.NotChecked {
	var out []model.NotChecked
	for _, r := range refused {
		if countOf(bs, r.tool) > 0 {
			out = append(out, model.NotChecked{Msg: r.said()})
		}
	}
	return out
}

// releasedManifests are, by tool, the manifests of the release's plugins that
// read their tool's config, at the version the release's own list holds, and
// why each other could not be read. No module is opened. check and status both
// read the names here, so their numbers agree, but for a plugin that is
// installed and fails for another cause: check then leaves every tool as it
// was, and status, which opens none, still counts them.
func releasedManifests(tree port.Tree, got *pinnedRelease) (out map[string]plugin.Tool, refused []refusedManifest) {
	out, refused = heldManifests(tree, got)
	maps.DeleteFunc(out, func(_ string, m plugin.Tool) bool { return !readByPlugin(m) })
	return out, refused
}

// heldManifests is releasedManifests with those of the plugins that do not read
// their tool's config too.
func heldManifests(tree port.Tree, got *pinnedRelease) (out map[string]plugin.Tool, refused []refusedManifest) {
	out = map[string]plugin.Tool{}
	if got == nil {
		return out, nil
	}
	seen := map[string]bool{}
	for _, e := range got.held.List.Files {
		steps := strings.Split(e.Path, "/")
		if len(steps) != 4 || steps[0] != folderPlugins || steps[3] != pluginbundle.ManifestFile {
			continue
		}
		// a release holds one version of a tool; with two, neither answers
		if seen[steps[1]] {
			delete(out, steps[1])
			continue
		}
		seen[steps[1]] = true
		m, err := releasedTool(tree, got.held, steps[1], steps[2])
		if err != nil {
			refused = append(refused, refusedManifest{tool: steps[1], why: err})
			continue
		}
		if m != nil {
			out[m.Tool] = *m
		}
	}
	return out, refused
}

// absentManifests are the release's manifests of the tools whose plugin is not
// installed, and why each other of those could not be read: its tool stays as it
// was. One that was opened answers for itself (bound). Where one failed for
// another cause, being unapproved among them (broken), every tool stays as it
// was: the opening stops at the first failure, for all tools.
func absentManifests(tree port.Tree, got *pinnedRelease, bound map[string]plugin.Tool, broken bool) (map[string]plugin.Tool, []refusedManifest) {
	if broken {
		return nil, nil
	}
	out, refused := releasedManifests(tree, got)
	for tool := range bound {
		delete(out, tool)
	}
	return out, slices.DeleteFunc(refused, func(r refusedManifest) bool {
		_, opened := bound[r.tool]
		return opened
	})
}

// readUnits are the project's packages, none where they cannot be read:
// status then answers by the pin's scope, as statusLeft says why.
func readUnits(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) ([]unit, []project.PackagePin, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return nil, nil, nil
	}
	units, _, nested, err := takenUnits(ctx, p, repo, l, ask, takeOfBook{project.ImplicationsOf(book.Vocabulary), book.Rules})
	if _, wrong := errors.AsType[*project.PinError](err); wrong {
		return nil, nil, projectNotReady(err)
	}
	if err != nil {
		return nil, nil, nil
	}
	return units, nested.Pins, nil
}

// scopesOf are the scopes of units.
func scopesOf(units []unit) []project.Scope {
	out := make([]project.Scope, len(units))
	for i, u := range units {
		out[i] = u.scope
	}
	return out
}

// undecidedRows are check's lines of the rules undecided in a unit that names
// no kind (unitRows).
func undecidedRows(book model.Book, units []unit, pinPath string) []string {
	var out []string
	for _, row := range unitRows(scopeBook(book, units), units, pinPath, 0) {
		out = append(out, row.Msg)
	}
	return out
}

// unitScopes are the scopes of the project's packages, none where they cannot
// be read.
func unitScopes(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) []project.Scope {
	units, _, err := readUnits(ctx, p, l, ask, book)
	if err != nil {
		return nil
	}
	return scopesOf(units)
}

// packageScopes are the scopes of the packages of the project at l, or the scope
// of tags alone where the packages cannot be read.
func packageScopes(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) []project.Scope {
	if out := unitScopes(ctx, p, l, ask, book); len(out) > 0 {
		return out
	}
	return []project.Scope{project.DeclaredScope(book, l.Pin.Tags).Under(l.Folder, project.TakeOf(l.Pin, book.Rules), nil, "")}
}

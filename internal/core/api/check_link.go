package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// linkChecked is what the link's part of check found in the working folder:
// its findings, and how many committed preset files it compared.
type linkChecked struct {
	findings []model.GateFinding
	presets  int
	// noneKept: the rulebook keeps no generated preset, so none was compared
	noneKept bool
	// unchecked are the rows of the presets a refusal left unjudged
	unchecked []model.Unavailable
}

// gateLink puts the link's part of check into the gate's facts and the
// check: nothing where the history is gone, a value not available where
// validate found anything, for the link reads no book with a finding, and
// otherwise the link's findings and the presets it compared.
func gateLink(ctx context.Context, p port.Ports, root model.Root, rep BookReport, in *release.GateIn, out *model.RulebookCheck) error {
	switch {
	case in.Gone != "":
	case len(out.Validation.Findings) > 0:
		out.Unavailable = append(out.Unavailable, release.LinkNotRead())
	default:
		l, err := checkLink(ctx, p, root, rep)
		if err != nil {
			return err
		}
		in.Link, out.Presets, out.NoPresetsKept = l.findings, l.presets, l.noneKept
		out.Unavailable = append(out.Unavailable, l.unchecked...)
	}
	return nil
}

// missingPlugins are the tools book asks a plugin for that none of served is,
// less those it writes the presets of by hand.
func missingPlugins(book model.Book, served map[string]port.Plugin, answered func(model.Binding) bool) []string {
	var out []string
	for _, tool := range link.Unserved(book, func(tool string) bool { _, ok := served[tool]; return ok }, answered) {
		if !slices.Contains(book.Identity.HandWrittenPresets, tool) {
			out = append(out, tool)
		}
	}
	return out
}

// checkLink is the link's part of check in a rulebook (S14, S8, S7): the
// facts the link judges, read from the working folder and the plugins, and
// the findings link.Findings makes of them. The book is the one validate read,
// with no finding: the link reads no book that has one. The plugins are the
// ones the preset chooses, opened once: a tool none of them writes a preset
// for is a finding, never a refusal, and the rest of the presets are still
// generated and compared. A plugin that is refused, fails to open or fails to
// rank or write ends the run on the error, naming it (fail closed).
func checkLink(ctx context.Context, p port.Ports, root model.Root, rep BookReport) (out linkChecked, err error) {
	// a refusal is escaped as it is made into a finding, so a listed name in
	// what a plugin said is masked before that
	p.Plugins = maskingPlugins(p.Plugins, rep.names)
	book := rep.Book
	rk := newRankers(p.Plugins, root).reading(book.Identity)
	book = rk.told(ctx, book)
	rep.Book = book
	chain := link.ChainOf(book, rk.of(ctx))
	served, err := presetPlugins(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return out, errors.Join(err, rk.close())
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			out, err = linkChecked{}, cerr
		}
	}()
	// unranked also holds what gragas answers itself, which no plugin ranks
	unserved := missingPlugins(book, served, answeredByGragas)
	unranked := missingPlugins(book, served, func(model.Binding) bool { return false })
	if err := rk.close(); err != nil {
		// a tool no plugin serves cannot be ranked: that is its finding
		// below, never a refusal; any other error ends the run
		if u, ok := errors.AsType[*UnservedTools](err); !ok || !allIn(u.Tools, unranked) {
			return out, err
		}
	}
	held, err := ViewStanding(ctx, p, rep.files, book, model.Grid{}, chain)
	if err != nil {
		return out, fmt.Errorf("derive what is held: %w", err)
	}
	up, err := readUpstream(p.Tree, root, rep.Dir, p.Schema)
	if err != nil {
		return out, err
	}
	stale, n, err := stalePresets(ctx, p, root, rep, chain, served)
	var refused []link.PluginRefusal
	if r, ok := errors.AsType[*presetsRefused](err); ok {
		refused, err = r.Refused, nil
	}
	if err != nil {
		return out, err
	}
	coverage := link.Coverage(book, held, up)
	coverage.Dir = rep.Dir
	f := link.Facts{Lists: up, Book: book, Conflicts: chain.Conflicts, Coverage: coverage,
		Today: p.Clock.Now().UTC().Format("2006-01-02"), Unserved: unserved,
		UnservedTargets: link.UnservedTargets(book, targetsOf(served)), OutOfRange: outOfRange(book.Identity.Tested, served), Stale: stale, Refused: refused}
	var unchecked []model.Unavailable
	for i, r := range refused {
		if i > 0 && refused[i-1].Tool == r.Tool {
			continue
		}
		unchecked = append(unchecked, model.Unavailable{Name: "the preset of " + r.Tool,
			Reason: "its plugin refused an entry, so it was not generated or compared"})
	}
	return linkChecked{findings: link.Findings(f), presets: n, noneKept: book.Identity.NoGeneratedPresets(), unchecked: unchecked}, nil
}

// allIn says whether every one of tools is in of.
func allIn(tools, of []string) bool {
	for _, t := range tools {
		if !slices.Contains(of, t) {
			return false
		}
	}
	return true
}

// outOfRange is each tool of served whose plugin does not serve the version
// of it the tested set names. A tool the set names no version of has none to
// be out of.
func outOfRange(tested *model.Tested, served map[string]port.Plugin) []link.Range {
	var out []link.Range
	for tool, pl := range served {
		m := pl.Manifest()
		if v := testedVersionOf(tested, tool); v != "" && !servesTested(tested, m) {
			out = append(out, link.Range{Tool: tool, Tested: v, Served: m.ToolVersions})
		}
	}
	return out
}

// stalePresets generates the presets of the tools of served and compares each
// with the committed file, as preset --check does: the files that differ,
// and how many were compared. Where a file differs is said by the run's names
// list here, before a line of it is cut and quoted; its path is the true one,
// which the link sorts by. A book that makes no file compares none.
func stalePresets(ctx context.Context, p port.Ports, root model.Root, rep BookReport, chain model.Chain, served map[string]port.Plugin) ([]link.StalePreset, int, error) {
	gen, err := generatePresets(ctx, p, root, rep.Book, chain, toldOwn(served, rep.Book, rep.Checkers))
	// a refusal leaves the files of the other tools, which are compared and
	// answered with it
	if _, refused := errors.AsType[*presetsRefused](err); err != nil && !refused || len(gen.Files) == 0 {
		return nil, 0, err
	}
	refused := err
	var made presetsMade
	for _, f := range gen.Files {
		made.files = append(made.files, PresetFile{Tool: f.Tool, Path: path.Join(presetsDir, f.Tool, f.File.Path), Data: f.File.Data, CopyOnce: f.CopyOnce, Mark: f.Mark})
	}
	made.noneKept = rep.Book.Identity.NoGeneratedPresets()
	r, err := compareMade(p, root, made)
	if err != nil {
		return nil, 0, err
	}
	var out []link.StalePreset
	for _, f := range r.Files {
		if f.State == PresetDiffers || f.State == PresetUnwanted {
			out = append(out, link.StalePreset{Tool: f.Tool, Path: f.Path, First: r.firsts[f.Path](rep.names.Mask), Unwanted: f.State == PresetUnwanted})
		}
	}
	return out, r.Compared, refused
}

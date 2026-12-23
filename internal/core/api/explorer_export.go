package coreapi

// gragas explorer: the built explorer with a rulebook's rows, written into a
// folder by the docs planner and the journal.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// ErrPackaging is the refusal of a packaging the command does not know.
var ErrPackaging = errors.New("no such packaging")

// explorerBuild is a packaging's folder of the built copy, and "" for a
// packaging the command does not write.
func explorerBuild(packaging string) string {
	switch packaging {
	case "element":
		return "element"
	case "standalone":
		return "standalone"
	case "iframe":
		return "embed"
	}
	return ""
}

// explorerData is where the release's or the rulebook's own files go, beside
// the page.
const explorerData = "rulebook"

// explorerPath says whether a write of the explorer may replace or remove p.
func explorerPath(p string) bool {
	for _, form := range []string{"index.html", "NOTICES.txt", elementScript, RowsFile, "explorer*.js", "explorer*.css", "assets/*", "fonts/*", explorerData + "/**"} {
		if ok, err := pathglob.Matches(form, p); err == nil && ok {
			return true
		}
	}
	return false
}

// ExplorerPackagings are the packagings the command writes, sorted.
func ExplorerPackagings() []string { return []string{"element", "iframe", "standalone"} }

// elementScript is the one file of the element packaging's built copy.
const elementScript = "gragas-element.js"

// otherPackaging is what the refusal of a packaging says beyond the names: a
// plugin is a package a site builds with, and its data is the element's.
func otherPackaging(packaging string) string {
	switch packaging {
	case "plugin-docs", "plugin-portal":
		return "; " + packaging + " is a package your site's build takes, not a folder, and --packaging element writes the data it reads"
	}
	return ""
}

// ExplorerExport writes the explorer of req's packaging into its folder, with
// the rows of the pinned release in a project and of the working files,
// marked unreleased, in a rulebook. It reads a release as releases says and
// the proof grid by contracts, and makes the lines of its hints by line. An
// error is an unknown packaging, ErrDocsOut, or something not ready; every
// other end is the answer's word.
func ExplorerExport(ctx context.Context, p port.Ports, req model.ExplorerRequest, releases Releases, contracts port.Schema, line func(argv []string) (string, error)) (model.ExplorerExport, error) {
	none := model.ExplorerExport{Schema: model.ExplorerExportSchema}
	build := explorerBuild(req.Packaging)
	if build == "" {
		return none, fmt.Errorf("%w: %q; the packagings are %s%s", ErrPackaging, req.Packaging, strings.Join(ExplorerPackagings(), ", "), otherPackaging(req.Packaging))
	}
	made, err := explorerPage(ctx, p, req, releases, contracts)
	if err != nil {
		return none, err
	}
	app, err := builtExplorer(p.Assets, build, req.Engine)
	if err != nil {
		return none, err
	}
	files, err := explorerFiles(req.Packaging, app, made)
	if err != nil {
		return none, err
	}
	got, err := writeExplorer(ctx, p, req, explorerWanted(req.Packaging, made.rows, files), line)
	got.Released, got.Version = req.Pinned, made.version
	got.Report = got.Word == model.Done && made.report != nil
	got.OverInline = got.Word == model.Done && overInline(req.Packaging, len(made.rows), len(made.report))
	return shownExplorer(got, made.names), maskErr(made.names, err)
}

// overInline says whether a page of packaging holds more data than a page is
// meant to hold. Only standalone holds its data.
func overInline(packaging string, rows, report int) bool {
	return packaging == "standalone" && rows+report > model.InlineDataLimit
}

// builtExplorer is the built copy of one packaging, by path below its folder,
// every file held to the copy's manifest. A program without a copy, and one
// whose copy was built for another version, is not ready: a folder with no
// page, or with a page that refuses its rows, is no use.
func builtExplorer(assets port.Assets, build, program string) ([]model.File, error) {
	held, err := ReadExplorerCopy(assets)
	switch {
	case errors.Is(err, ErrNoExplorerCopy):
		return nil, docsNotReady("this program was built without the explorer: it holds no explorer/manifest.json; use a released program")
	case err != nil:
		return nil, docsNotReady("%w", err)
	case held.Version != program:
		return nil, docsNotReady("the explorer this program holds was built for %s, and the program is %s: its page would refuse the rows; use a released program", held.Version, program)
	}
	entry := "index.html"
	if build == "element" {
		entry = elementScript
	}
	out, err := ReadExplorerFiles(assets, held, build)
	if err != nil {
		return nil, docsNotReady("%w", err)
	}
	if !slices.ContainsFunc(out, func(f model.File) bool { return f.Path == entry }) {
		return nil, docsNotReady("the explorer this program holds has no %s/%s; use a released program", build, entry)
	}
	return out, nil
}

// explorerPage is the rows and the files beside them of the rulebook the
// request stands in.
func explorerPage(ctx context.Context, p port.Ports, req model.ExplorerRequest, releases Releases, contracts port.Schema) (pageMade, error) {
	if !req.Pinned {
		made, err := rulebookPage(ctx, p, req.Here, contracts, req.NamesFile, req.Engine)
		if found, ok := errors.AsType[*FindingsError](err); ok {
			return pageMade{}, docsNotReady("the rulebook has %s; gragas validate lists them", model.Plural(found.Count, "finding"))
		}
		return made, err
	}
	l, err := loadProject(ctx, p, req.NamesFile, string(req.Here), req.PinFile)
	if err != nil {
		return pageMade{}, projectNotReady(err)
	}
	if err := refuseOpenRun(ctx, p, l.Root); err != nil {
		return pageMade{}, err
	}
	releases.Contracts = contracts
	ask := ProjectAsk{Releases: releases, NamesFile: req.NamesFile, Engine: req.Engine}
	rep, got, err := projectBook(ctx, p, l, ProjectAsk{Releases: releases, NamesFile: req.NamesFile})
	if err != nil {
		return pageMade{}, err
	}
	if got == nil {
		return pageMade{}, docsNotReady("the pin names no release that holds a bundle, and the explorer is made from one: pin such a release")
	}
	listed := map[string]string{}
	for _, e := range got.held.List.Files {
		listed[e.Path] = e.Digest
	}
	trials, err := releaseTrials(p, got, contracts, rep.Book.Rules)
	if err != nil {
		return pageMade{}, err
	}
	made, err := releasePage(ctx, p, got.held.Root, listed, releasedBook{book: rep.Book, trials: &trials}, ask)
	made.version = l.Pin.Version
	if err == nil && req.Packaging == "standalone" {
		made.report, err = hereReport(p.Tree, l.Root, l.Folder, req.Report, made.names)
	}
	return made, err
}

// shownExplorer is got as it may be said: a path an older manifest holds may
// carry a name the list has gained since.
func shownExplorer(got model.ExplorerExport, names *format.Names) model.ExplorerExport {
	if names == nil {
		return got
	}
	got.Why, got.Hint = names.Mask(got.Why), names.Mask(got.Hint)
	for _, paths := range [][]string{got.Written, got.Removed, got.Edited, got.Left} {
		for i := range paths {
			paths[i] = names.Mask(paths[i])
		}
	}
	return got
}

// explorerFiles are the files of the folder: the built copy, the rows in the
// standalone page's block or beside the iframe's page, and the rulebook's own
// files in their folder. A release's bundle.json is not one of them.
func explorerFiles(packaging string, app []model.File, made pageMade) ([]model.File, error) {
	out := slices.Clone(app)
	if packaging == "standalone" {
		i := slices.IndexFunc(out, func(f model.File) bool { return f.Path == "index.html" })
		page, err := PutRows(out[i].Data, made.rows)
		if err != nil {
			return nil, fmt.Errorf("fill the explorer's page: %w", err)
		}
		if made.report != nil {
			if page, err = putBlock(page, reportBlock, made.report); err != nil {
				return nil, fmt.Errorf("fill the explorer's page: %w", err)
			}
		}
		out[i].Data = page
	} else {
		out = append(out, model.File{Path: RowsFile, Data: made.rows})
	}
	for _, f := range made.files {
		if path.Base(f.Path) == "bundle.json" {
			continue
		}
		out = append(out, model.File{Path: path.Join(explorerData, f.Path), Data: f.Data})
	}
	return out, nil
}

// explorerWanted is files as the planner takes them, under the packaging's
// name in the manifest.
func explorerWanted(packaging string, rows []byte, files []model.File) docsWanted {
	want := docsWanted{profile: "explorer-" + packaging, own: explorerPath}
	for _, f := range files {
		want.pages = append(want.pages, model.DocsPage{Path: f.Path, Data: f.Data, Rendering: model.Rendering{
			Path: f.Path, SourceHash: RenderingDigest(rows), WrittenHash: RenderingDigest(f.Data), Language: "en",
		}})
	}
	return want
}

// writeExplorer runs the write of want into the folder of req.
func writeExplorer(ctx context.Context, p port.Ports, req model.ExplorerRequest, want docsWanted, line func(argv []string) (string, error)) (model.ExplorerExport, error) {
	none := model.ExplorerExport{Schema: model.ExplorerExportSchema}
	ask := docsAsk{Out: req.Out, Below: req.Below, Here: req.Here}
	root, err := p.Tree.Open(req.Out)
	if err != nil {
		root, err = makeDocsFolder(p, req.Out, want.profile)
	}
	if err != nil {
		return none, err
	}
	var cur docsPlanned
	journal, base := docsJournal(ask, root)
	out := apply.Run(ctx, p, journal, apply.Spec{
		Command: "gragas explorer", Engine: req.Engine, Run: req.Run, Line: line, Said: saidCommand,
		Scope: []string{path.Join(base, "**")},
		Plan: func(context.Context) (model.Plan, error) {
			made, err := planDocs(p, root, want)
			if err != nil {
				return model.Plan{}, err
			}
			cur = made
			return model.Plan{Command: "gragas explorer", Delta: made.delta()}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			out := slices.Clone(cur.targets)
			for i := range out {
				out[i].Path = path.Join(base, out[i].Path)
			}
			return out, nil
		},
	})
	if out.Word != model.Done {
		none.Word = out.Word
		if out.Refusal != nil {
			none.Why, none.Hint = out.Refusal.Observed(), out.Refusal.Hint()
		}
		if out.Failure != nil {
			none.Why = string(out.Failure.Kind())
			if out.Cause != nil {
				none.Why += ": " + out.Cause.Error()
			}
		}
		return none, nil
	}
	got := cur.answer
	return model.ExplorerExport{Schema: model.ExplorerExportSchema, Word: model.Done,
		Written: got.Written, Removed: got.Removed, Edited: got.Edited, Left: got.Left}, nil
}

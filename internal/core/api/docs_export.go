package coreapi

// docs: the pages of a rulebook written into a folder, under the folder's
// lock and journal. Only the files the folder's manifest lists are ever
// replaced or removed.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrDocsOut is an --out that names no folder.
var ErrDocsOut = errors.New("--out names a file, not a folder")

// docsAsk is the request of an export with the means it is done by.
type docsAsk struct {
	model.DocsRequest
	// through is ProjectAsk.through, for the exports a check makes again.
	through   *port.Readers
	releases  Releases
	contracts port.Schema
	line      func(argv []string) (string, error)
}

// DocsExport writes the pages of req's rulebook into its folder. It reads a
// pinned release as releases says, the proof grid by contracts, and makes the
// lines of its hints by line. An error is
// a rulebook or a profile that is not ready, or ErrDocsOut; every other end
// is the answer's word.
func DocsExport(ctx context.Context, p port.Ports, req model.DocsRequest, releases Releases, contracts port.Schema, line func(argv []string) (string, error)) (got model.DocsExport, err error) {
	none := model.DocsExport{Schema: model.DocsExportSchema}
	ask := docsAsk{DocsRequest: req, releases: releases, contracts: contracts, line: line}
	want, names, err := readDocs(ctx, p, ask)
	if err != nil {
		return none, err
	}
	got, err = writeDocs(ctx, p, ask, want)
	return shownExport(got, names), maskErr(names, err)
}

// readDocs makes the pages ask wants, with the names that are hidden in them.
func readDocs(ctx context.Context, p port.Ports, ask docsAsk) (want docsWanted, names *format.Names, err error) {
	src, err := openDocsSource(ctx, p, ask)
	if err != nil {
		return docsWanted{}, nil, err
	}
	defer func() { err = errors.Join(err, src.rb.Close()) }()
	rb := maskedBook{src.rb, src.names}
	profile, refused, err := LoadDocsProfile(ctx, p, rb, ask.Profile, src.project, src.rulebook)
	if err != nil {
		return docsWanted{}, nil, maskErr(src.names, err)
	}
	if len(refused) > 0 {
		return docsWanted{}, nil, docsNotReady("%s", textSaid(src.names, refused[0].Msg))
	}
	chapters, err := chapterPages(p.Assets)
	if err != nil {
		return docsWanted{}, nil, err
	}
	pages, bad, err := DocsPages(ctx, rb, profile, src.pairs, chapters...)
	if err != nil {
		return docsWanted{}, nil, maskErr(src.names, docsNotReady("%w", err))
	}
	if src.unreleased {
		publish.MarkUnreleased(pages)
		for i := range pages {
			pages[i].Rendering.WrittenHash = RenderingDigest(pages[i].Data)
		}
	}
	return docsWanted{profile: profile.Name, nav: profile.Nav, pages: pages, bad: bad, record: src.record, left: src.left}, src.names, nil
}

// writeDocs runs the write of want into the folder of ask.
func writeDocs(ctx context.Context, p port.Ports, ask docsAsk, want docsWanted) (model.DocsExport, error) {
	none := model.DocsExport{Schema: model.DocsExportSchema}
	root, err := p.Tree.Open(ask.Out)
	if err != nil {
		root, err = makeDocsFolder(p, ask.Out, want.profile)
	}
	if err != nil {
		return none, err
	}
	var cur docsPlanned
	journal, base := docsJournal(ask, root)
	out := apply.Run(ctx, p, journal, apply.Spec{
		Command: "gragas docs", Engine: ask.Engine, Run: ask.Run, Line: ask.line, Said: saidCommand,
		Scope: []string{path.Join(base, "**")},
		Plan: func(context.Context) (model.Plan, error) {
			made, err := planDocs(p, root, want)
			if err != nil {
				return model.Plan{}, err
			}
			cur = made
			return model.Plan{Command: "gragas docs", Delta: made.delta()}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			out := slices.Clone(cur.targets)
			for i := range out {
				out[i].Path = path.Join(base, out[i].Path)
			}
			return out, nil
		},
	})
	switch out.Word {
	case model.Done:
	default:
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
	got.NotJudged = leftNote(want.left, root)
	got.Word = model.Done
	if len(got.Findings) > 0 {
		got.Word = model.Findings
	}
	return got, nil
}

// docsJournal is the root the write of an export is locked and journalled in,
// and the folder below it that holds the export. A folder below the working
// folder is journalled there, where journal recover looks; any other is a
// root of its own, and the next export into it puts a stopped run back.
func docsJournal(ask docsAsk, folder model.Root) (model.Root, string) {
	if ask.Below == "" {
		return folder, ""
	}
	return ask.Here, ask.Below
}

// makeDocsFolder makes the folder out, which is missing, by its first file: a
// manifest that lists nothing, so a run stopped there leaves no empty folder
// and the next one takes it as any other.
func makeDocsFolder(p port.Ports, out, profile string) (model.Root, error) {
	below, at := path.Base(out), path.Dir(out)
	for {
		above, err := p.Tree.Open(at)
		if err != nil && path.Dir(at) != at {
			below, at = path.Join(path.Base(at), below), path.Dir(at)
			continue
		}
		if err != nil {
			return "", fmt.Errorf("open %s: %w", at, err)
		}
		for part := below; part != "."; part = path.Dir(part) {
			e, err := p.Tree.Stat(above, part)
			switch {
			case err == nil && !e.Dir:
				return "", fmt.Errorf("%w: %s", ErrDocsOut, path.Join(at, part))
			case err != nil && !errors.Is(err, fs.ErrNotExist):
				// a part below a file is not a folder; the next part names it
				continue
			}
		}
		stub, err := EncodeRenderingManifest(nil, model.RenderingManifest{Profile: profile, Renderings: []model.Rendering{}})
		if err != nil {
			return "", err
		}
		if err := p.Writer.Replace(above, path.Join(below, RenderingManifestFile), stub); err != nil {
			return "", fmt.Errorf("make the folder %s: %w", out, err)
		}
		made, err := p.Tree.Open(out)
		if err != nil {
			return "", fmt.Errorf("open %s: %w", out, err)
		}
		return made, nil
	}
}

// docsWanted is the export to write.
type docsWanted struct {
	profile string
	pages   []model.DocsPage
	nav     model.DocsNav
	bad     []model.Finding
	record  docsHistory
	// own says which paths this export writes, nil for those of nav's docs.
	own func(path string) bool
	// left are the folders the pin leaves out of the check of exports.
	left []leftFolder
}

// sortedPaths are the targets' paths that are deletes, or are not.
func sortedPaths(targets []model.Target, removed bool) []string {
	out := []string{}
	for _, t := range targets {
		if t.Delete == removed {
			out = append(out, t.Path)
		}
	}
	slices.Sort(out)
	return out
}

// leftNote says that check won't judge an export in root, when it is a folder
// the pin leaves out or lies below one, and "" otherwise.
func leftNote(left []leftFolder, root model.Root) string {
	for _, f := range left {
		rest, below := strings.CutPrefix(string(root), string(f.root))
		if below && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
			return "gragas check won't judge these pages: the pin names " + model.Shown(f.name) + " in not_our_renderings"
		}
	}
	return ""
}

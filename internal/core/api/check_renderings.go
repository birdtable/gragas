package coreapi

// check holds every export to its rendering manifest (docs/spec.md S14): a
// file that was edited, is gone, or whose source has moved. It opens only the
// files a manifest lists, and none of a manifest no export could have written.

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// renderingAsk is one run's look at the exports below folder of root.
type renderingAsk struct {
	root   model.Root
	folder string
	open   func() (port.History, error)
	// docs makes the pages again, its Profile aside; a Here of "" makes none.
	docs  docsAsk
	names *format.Names
	// line makes the lines to paste; nil says them in words.
	line LineMaker
	// nested are the projects below folder, whose exports their own check judges.
	nested project.Nested
	// left are the folders of root, of another book's renderings, the pin
	// leaves out.
	left []string
}

func rulebookRenderings(ctx context.Context, p port.Ports, ask CheckAsk, names *format.Names, say func(string) string) ([]model.GateFinding, []model.Notice, error) {
	return renderingFindings(ctx, p, renderingAsk{root: ask.Root, open: ask.OpenHistory, names: names, line: ask.Line,
		docs: docsAsk{Here: ask.Root, NamesFile: ask.NamesFile,
			releases: Releases{Cache: ask.Cache, Contracts: ask.Contracts, Say: say}, contracts: ask.Contracts}})
}

// addRenderings adds to out what the project's exports hold: the findings, and
// a row for each whose pages could not be made again.
func addRenderings(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, names *format.Names, out *model.ProjectCheck) error {
	a := renderingAsk{root: l.Root, folder: l.Folder, open: ask.OpenHistory, names: names, line: ask.Line,
		nested: project.Nested{Projects: out.Nested}}
	if ask.pinFile != "" {
		a.docs = docsAsk{Here: model.Root(ask.start), Pinned: true, PinFile: ask.pinFile, NamesFile: ask.NamesFile,
			releases: ask.Releases, contracts: ask.Releases.Contracts, through: ask.through}
	}
	if err := leaveOut(ctx, p, l, ask, &a, out); err != nil {
		return err
	}
	found, unjudged, err := renderingFindings(ctx, p, a)
	if err != nil {
		return err
	}
	out.Findings = append(out.Findings, found...)
	for _, u := range unjudged {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: u.Msg})
	}
	return nil
}

// renderingFindings are those of every manifest check's own walk finds, and a
// row for each folder whose pages could not be made again.
func renderingFindings(ctx context.Context, p port.Ports, a renderingAsk) ([]model.GateFinding, []model.Notice, error) {
	repo, err := p.Tree.FS(a.root)
	if err != nil {
		return nil, nil, fmt.Errorf("open the folder to read: %w", err)
	}
	if !holdsExport(repo, a.folder) {
		return nil, nil, ctx.Err()
	}
	paths, _, err := repoPaths(ctx, repo, a.root, a.folder, a.open)
	if err != nil {
		return nil, nil, err
	}
	var found []model.GateFinding
	var unjudged []model.Notice
	made := map[string]madePages{}
	slices.Sort(paths)
	for _, file := range slices.Compact(paths) {
		if path.Base(file) != RenderingManifestFile || a.folder != "" && !strings.HasPrefix(file, a.folder+"/") || a.nested.Holds(file) || a.leftOut(file) {
			continue
		}
		got, why := a.manifest(ctx, p, file, made)
		found = append(found, got...)
		if why != "" {
			unjudged = append(unjudged, model.Notice{Entity: a.shown(file), Msg: a.shown("whether the files " + file + " lists are stale was not judged: " + why)})
		}
	}
	return found, unjudged, ctx.Err()
}

// holdsExport is whether a rendering manifest lies on disk below folder. With
// none there is nothing to judge, and the history is not opened to list files;
// a folder that cannot be read holds none that could be.
func holdsExport(repo fs.FS, folder string) bool {
	start := folder
	if start == "" {
		start = "."
	}
	found := false
	walked := fs.WalkDir(repo, start, func(at string, d fs.DirEntry, err error) error {
		switch {
		case err != nil, d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case !d.IsDir() && d.Name() == RenderingManifestFile:
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return walked == nil && found
}

// madePages are the pages of one profile as the rules make them now, or why
// they were not made.
type madePages struct {
	want docsWanted
	err  error
}

func (a renderingAsk) shown(text string) string { return model.Shown(textSaid(a.names, text)) }

func (a renderingAsk) finding(kind model.GateKind, file, msg, fix string) model.GateFinding {
	return gateFinding(kind, "file "+a.shown(file), a.shown(file), 0, a.shown(msg), a.shown(fix))
}

// manifest judges the export whose manifest is file: its findings, and why its
// sources were not judged, "" when they were or need not be.
func (a renderingAsk) manifest(ctx context.Context, p port.Ports, file string, made map[string]madePages) ([]model.GateFinding, string) {
	refused := func(why string) ([]model.GateFinding, string) {
		return []model.GateFinding{a.finding(model.GateRenderingEdited, file, why+": none of its files was opened", "export into a new folder")}, ""
	}
	dir := path.Dir(file)
	root := a.root
	if dir != "." {
		var err error
		if root, err = p.Tree.OpenIn(a.root, dir); err != nil {
			// a manifest the index holds and the work tree lost says nothing
			return nil, ""
		}
	}
	m, err := ReadRenderingManifest(p, root)
	switch {
	case err != nil:
		return refused(err.Error())
	case m == nil || len(m.Renderings) == 0:
		return nil, ""
	}
	explorer := m.Profile == explorerStandalone || m.Profile == explorerIframe
	for _, r := range m.Renderings {
		if !exportWrites(explorer, r.Path) {
			return refused("the manifest lists " + r.Path + ", which no export writes")
		}
	}
	sources, why, strange := a.sources(ctx, p, m, explorer, made)
	if strange != "" {
		return refused(strange)
	}
	states, err := CheckRenderings(p, root, *m, func(at string) string { return sources[at] })
	if err != nil {
		return []model.GateFinding{a.finding(model.GateRenderingEdited, file, err.Error(), "export into a new folder")}, ""
	}
	fix := a.again(m.Profile, dir)
	if explorer {
		fix = "export the folder " + dir + " again"
	}
	var out []model.GateFinding
	for _, s := range states {
		at := path.Join(dir, s.Path)
		switch s.State {
		case model.RenderingEdited:
			out = append(out, a.finding(model.GateRenderingEdited, at, at+" was edited since gragas wrote it, and the next export drops the change", a.moved(at)+fix))
		case model.RenderingStale:
			out = append(out, a.finding(model.GateRenderingStale, at, at+" is out of date: what it was made from changed since gragas wrote it", fix))
		case model.RenderingMissing:
			out = append(out, a.finding(model.GateRenderingMissing, at, at+" is not there, and gragas wrote it", fix))
		case model.RenderingCurrent:
		}
	}
	return append(out, a.unrecorded(file, m, made)...), why
}

// unrecorded are the entries of m's accepted that no line of the history says.
// Only a manifest whose pages were made again has had its history read.
func (a renderingAsk) unrecorded(file string, m *model.RenderingManifest, made map[string]madePages) []model.GateFinding {
	got, ok := made[m.Profile]
	if !ok || got.err != nil {
		return nil
	}
	var out []model.GateFinding
	for _, y := range m.Accepted {
		if !recordedYes(m.Profile, y, got.want.record.entries) {
			out = append(out, a.finding(model.GateRenderingEdited, file, unrecordedYes(y),
				"take the entry out of accepted, or say yes again with gragas docs --accept-omissions"))
		}
	}
	return out
}

// moved is what to do with an edited page before the line that exports again:
// the path is the repository's, so it is quoted as the line is, or not given: a
// path with a login or a listed name is not.
func (a renderingAsk) moved(file string) string {
	if a.line != nil && textSaid(a.names, file) == file {
		if typed, err := a.line([]string{file}); err == nil {
			return "move " + typed + " away, then "
		}
	}
	return "move the edited file away, then "
}

// again is the line that exports into dir once more. Both values are the
// repository's, so the program's line maker quotes them; none is made of one
// with a login or a listed name, since the line would name no real file.
func (a renderingAsk) again(profile, dir string) string {
	if a.line != nil && textSaid(a.names, profile) == profile && textSaid(a.names, dir) == dir {
		typed, err := a.line([]string{"gragas", "docs", "--profile", profile, "--out", dir})
		if err == nil {
			return typed
		}
	}
	return "export the folder " + dir + " again"
}

// sources are the digests of what each listed file is made from now, its own
// where it is not made again; why that was not done, "" when it was or need not
// be; and what makes the manifest one no export could have written.
func (a renderingAsk) sources(ctx context.Context, p port.Ports, m *model.RenderingManifest, explorer bool, made map[string]madePages) (map[string]string, string, string) {
	held := map[string]string{}
	for _, r := range m.Renderings {
		held[r.Path] = r.SourceHash
	}
	if explorer || a.docs.Here == "" {
		return held, "", ""
	}
	got, seen := made[m.Profile]
	if !seen {
		ask := a.docs
		ask.Profile = m.Profile
		got.want, _, got.err = readDocs(ctx, p, ask)
		made[m.Profile] = got
	}
	if got.err != nil {
		return held, got.err.Error(), ""
	}
	if err := notOurs(m, got.want.nav); err != nil {
		return nil, "", err.Error()
	}
	now := map[string]string{}
	for _, page := range got.want.pages {
		now[page.Path] = page.Rendering.SourceHash
	}
	return now, "", ""
}

// The profiles the explorer's export writes into a manifest. check holds those
// files to their digests and does not make them again.
const (
	explorerStandalone = "explorer-standalone"
	explorerIframe     = "explorer-iframe"
)

// exportWrites is whether an export could have written the file at: for the
// explorer's, any file outside git's own folder; else a file of a docs export.
func exportWrites(explorer bool, at string) bool {
	if explorer {
		return !slices.ContainsFunc(strings.Split(at, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
	}
	return publish.Writes(model.DocsNavMarkdown, at) || publish.Writes(model.DocsNavDocusaurus, at)
}

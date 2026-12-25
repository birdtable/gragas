package coreapi

// The files a project's placed tools read are the answers of their plugins'
// build: the one call, for what is placed and for whether what is there is
// still that.

import (
	"context"
	"errors"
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
	"github.com/birdtable/gragas/internal/port"
)

// projectBooked is what a project's build is made from beside the release's
// files: its book, its packages, the places its pin names and the files its
// lock holds.
type projectBooked struct {
	release release.Fetched
	book    model.Book
	units   []unit
	pinned  map[string]any
	held    []model.LockFile
}

// bookedAt is what the build of the project at l is made from: of, which holds
// the places its pin names and the files its lock holds, filled from the release
// got and the project's packages.
func bookedAt(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, got pinnedRelease, of projectBooked) (projectBooked, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return projectBooked{}, projectNotReady(err)
	}
	units, _, _, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(got.book.Vocabulary))
	if err != nil {
		return projectBooked{}, projectNotReady(err)
	}
	of.release, of.book, of.units = got.held, got.book, units
	return of, nil
}

// built is from with the files of each tool replaced by those its plugin's
// build answers for the project: a package each of units, the entries completed
// with the pin's places, and the project's own file where the tool's config
// can't take one in. With a plugin of the release not approved none is opened,
// and every file is left out as one the plan can't show.
func (o ownSettings) built(ctx context.Context, from toPlace, in projectBooked) (_ toPlace, err error) {
	// A tool read from its package is not built: what the project keeps for it
	// is read by nothing, and is said here.
	for _, tool := range slices.Sorted(maps.Keys(from.packaged)) {
		if err := o.noteUnread(tool, nil, in.held, &from); err != nil {
			return toPlace{}, err
		}
	}
	var tools []string
	for _, f := range from.files {
		if !slices.Contains(tools, f.Tool) {
			tools = append(tools, f.Tool)
		}
	}
	if len(tools) == 0 {
		return from, nil
	}
	if o.release != nil && len(o.release.open) > 0 {
		for _, tool := range tools {
			from = o.release.leaveTool(from, o.folder, tool)
			noteNoBuild(tool, &from)
		}
		return from, nil
	}
	chosen, err := chosenPlugins(ctx, o.plugins, o.at, from.tested)
	if err != nil {
		return toPlace{}, o.unopened(err)
	}
	defer func() { err = errors.Join(err, closePresetPlugins(chosen)) }()
	from.files = slices.Clone(from.files)
	for _, tool := range tools {
		pl, found := chosen[tool]
		if !found {
			way := o.wayTo(nil, "gragas upgrade")
			return toPlace{}, &apply.NotReadyError{Hint: way.hint, Advice: way.advice,
				Reason: "no plugin is installed for " + o.say(tool) + ", so the file the release places for it cannot be built"}
		}
		if err := o.buildTool(ctx, pl, in, &from); err != nil {
			return toPlace{}, err
		}
	}
	return from, nil
}

// buildTool replaces the files of pl's tool in to with those pl builds, and adds
// what it says it can't do.
func (o ownSettings) buildTool(ctx context.Context, pl port.Plugin, in projectBooked, to *toPlace) error {
	m := pl.Manifest()
	failed := func(err error) error {
		why := "the file placed for " + m.Tool + " could not be built: " + err.Error()
		return &maskedError{err: err, text: saidSentence(why, o.say)}
	}
	if m.Build == nil || !slices.Contains(m.Provides, plugin.OpBuild) {
		way := o.wayTo(nil, "gragas upgrade")
		return &apply.NotReadyError{Hint: way.hint, Advice: way.advice,
			Reason: "the plugin of " + o.say(m.Tool) + " builds nothing, so the file placed for it cannot be written"}
	}
	inputs, err := listedInputs(o.tree, in.release, m, "the file placed for "+m.Tool+" cannot be built")
	if err != nil {
		return failed(err)
	}
	entries, err := completedEntries(ctx, o.plugins, o.at, in.book, in.pinned, m.Tool)
	if err != nil {
		return failed(err)
	}
	req, err := buildRequest(m.Tool, m, inputs, entries)
	if err != nil {
		return failed(err)
	}
	if req.Packages, err = buildPackages(in.book, m.Tool, in.units, entries); err != nil {
		return failed(err)
	}
	own, err := o.intoBuild(m, in, &req, to)
	if err != nil {
		return err
	}
	got, err := pl.Build(ctx, req)
	var refused *plugin.CallError
	switch {
	case own.path != "" && errors.As(err, &refused) && refused.Code == plugin.CodeRefused:
		return o.refused(own.path, own.path+" holds a setting that cannot be built into the placed file: "+refused.Error())
	case err != nil:
		return failed(err)
	}
	if err := judgeBuild(m, got); err != nil {
		return failed(err)
	}
	// a placed file the answer leaves out would be taken away, whatever the
	// answer says it does not do
	if left := unbuilt(m.Tool, to.files, got.Files); len(left) > 0 {
		return failed(&plugin.AnswerError{Path: "/files", Why: "the plugin " + m.Name + " builds no " + left[0].Name +
			", which the release places for the tool"})
	}
	to.files = slices.DeleteFunc(to.files, func(f project.PlaceFile) bool { return f.Tool == m.Tool })
	for _, f := range got.Files {
		if f.Role == plugin.RoleBuilt {
			to.files = append(to.files, project.PlaceFile{Tool: m.Tool, Name: f.Path, Data: []byte(f.Text), Own: own.path})
		}
	}
	noteUnacted(m.Tool, got, to)
	if err := o.noteBuilt(m, in, got.Lines, to); err != nil {
		return failed(err)
	}
	if err := o.noteUnread(m.Tool, m.Build.Own, in.held, to); err != nil {
		return failed(err)
	}
	return nil
}

// intoBuild gives req the file of the project's own that m reads, where the
// project has it, and counts it among to's inputs either way.
func (o ownSettings) intoBuild(m plugin.Tool, in projectBooked, req *plugin.BuildRequest, to *toPlace) (ownFile, error) {
	if m.Build.Own == nil {
		return ownFile{}, nil
	}
	f, there, err := o.read(m.Tool, *m.Build.Own, in.held)
	if err != nil {
		return ownFile{}, err
	}
	input := model.Input{Path: f.path}
	if !there {
		to.inputs = append(to.inputs, input)
		return ownFile{}, nil
	}
	input.Digest = apply.DigestBytes(f.data)
	req.Own = []plugin.File{{Path: f.path, Data: bytesOfFile(f.data)}}
	to.inputs = append(to.inputs, input)
	return f, nil
}

// unbuilt are the files of placed for tool that built holds no file to load at.
func unbuilt(tool string, placed []project.PlaceFile, built []plugin.BuiltFile) []project.PlaceFile {
	var left []project.PlaceFile
	for _, f := range placed {
		if f.Tool == tool && !slices.ContainsFunc(built, func(b plugin.BuiltFile) bool { return b.Role == plugin.RoleBuilt && b.Path == f.Name }) {
			left = append(left, f)
		}
	}
	return left
}

// noteNoBuild adds to to's notes that the lines of tool wait for its build,
// where its plugin is not approved: none is guessed and the wait is said.
func noteNoBuild(tool string, to *toPlace) {
	said := func(say func(string) string) string {
		return "the lines for " + say(tool) + "'s own config come with its first build, after the approval"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
}

// noteBuilt adds to to's notes the lines m's build answers for the project.
func (o ownSettings) noteBuilt(m plugin.Tool, in projectBooked, answered []plugin.AddLine, to *toPlace) error {
	if len(answered) == 0 {
		return nil
	}
	repo, err := o.tree.FS(o.root)
	if err != nil {
		return err
	}
	w := wired{repo: projectFolder(repo, o.folder), above: repositoryAbove(o.tree, o.root)}
	var named func(plugin.LocateNpm) (string, error)
	if m.Locate != nil && m.Locate.Npm != nil {
		named = releaseAt{tree: o.tree, root: o.root, held: &in.release}.packageName
	}
	lines, err := builtLines(m, answered, buildName(m.Locate, named), w)
	if err != nil {
		return err
	}
	noteLines(lines, to)
	return nil
}

// readsNoOwn says of a tool's plugin that no file of the project's own
// reaches it.
const readsNoOwn = "reads no file of the project's own here"

// noteUnread adds to to's notes each file the project keeps in the folder of
// tool that nothing reads: nothing of a project's is lost without a line. ownName
// is the one file of the project's own the tool's plugin reads, nil for none.
func (o ownSettings) noteUnread(tool string, ownName *string, held []model.LockFile, to *toPlace) error {
	repo, err := o.tree.FS(o.root)
	if err != nil {
		return err
	}
	kept, err := keptBelow(repo, o.folder)
	if err != nil {
		return err
	}
	own, why := "", readsNoOwn
	if ownName != nil {
		own = *ownName
		why = "reads " + own + " of the project's own, and no other file"
	}
	for _, at := range kept {
		switch {
		case !strings.HasPrefix(at, path.Join(".gragas", presetsDir, tool)+"/"), own != "" && at == path.Join(".gragas", presetsDir, tool, own),
			slices.ContainsFunc(held, func(h model.LockFile) bool { return model.SameName(h.Path, at) }),
			slices.ContainsFunc(to.files, func(f project.PlaceFile) bool { return model.SameName(f.Path(), at) }):
			continue
		}
		said := func(say func(string) string) string {
			return saidFolder(path.Join(o.folder, at), say) + " is not read: the plugin of " + say(tool) + " " + why
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	return nil
}

// noteUnacted adds to to's notes what got, the build answer of tool, holds that
// no command acts on yet: nothing of an answer is dropped in silence.
func noteUnacted(tool string, got plugin.BuildResponse, to *toPlace) {
	note := func(said func(say func(string) string) string) {
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	for _, f := range got.Files {
		if f.Role != plugin.RoleBuilt {
			note(func(say func(string) string) string {
				return fmt.Sprintf("%s shows %s, which is not written", say(tool), say(f.Path))
			})
		}
	}
	for _, q := range got.Requires {
		note(func(say func(string) string) string {
			return fmt.Sprintf("the file of %s needs the package %s, for %s", say(tool), say(q.Name), say(strings.Join(q.Rules, ", ")))
		})
	}
	for _, n := range got.NotDone {
		note(func(say func(string) string) string {
			where := ""
			if len(n.Folders) > 0 {
				where = " in " + say(strings.Join(n.Folders, ", "))
			}
			return fmt.Sprintf("%s can't do %s of %s%s: %s", say(tool), say(n.What), say(n.Rule), where, plugin.Shown(saidWords(n.Why, say)))
		})
	}
}

// completedEntries is the entries of tool's bindings, those that fill from
// places completed with the ones pinned names.
func completedEntries(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, tool string) ([]link.Entry, error) {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return nil, err
	}
	chain, err := presetChain(ctx, port.Ports{Plugins: installed}, at, book)
	if err != nil {
		return nil, err
	}
	all, placed := f.entries(chain, func(_ model.RuleID, bd model.Binding) bool {
		return isEntryOf(bd, tool)
	})
	if !placed {
		return all, nil
	}
	done, err := link.Complete(all, f.places, slices.Contains(book.Identity.HandWrittenPresets, tool), f.onTrial)
	if err != nil {
		return nil, fmt.Errorf("the entries of %s could not be completed: %w", tool, err)
	}
	return append(slices.DeleteFunc(all, func(e link.Entry) bool { return e.Binding.Fills != nil }), done.Entries...), nil
}

// listedInputs is the files the manifest's build.inputs names, as the release
// holds them: each held to the release's list and read once, so a plugin is
// given the bytes that were checked.
func listedInputs(tree port.Tree, held release.Fetched, m plugin.Tool, follows string) ([]plugin.File, error) {
	inputs := []plugin.File{}
	for _, name := range m.Build.Inputs {
		data, err := listedFile(tree, held, path.Join(presetsDir, m.Tool, name), follows)
		if err != nil {
			return nil, err
		}
		text := string(data)
		inputs = append(inputs, plugin.File{Path: name, Data: plugin.Bytes{Text: &text}})
	}
	return inputs, nil
}

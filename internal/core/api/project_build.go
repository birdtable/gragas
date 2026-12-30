package coreapi

// The files a project's placed tools read are the answers of their plugins'
// build: the one call, for what is placed and for whether what is there is
// still that.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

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
	// leftOut is what the pin's lines of skip leave out of the build.
	leftOut []plugin.RuleLeftOut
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
	of.leftOut = pinLeftOut(got.book, l.Folder, l.Pin.Skips, dateOf(ask.Today))
	return of, nil
}

// built is from with the files of each tool replaced by those its plugin's
// build answers for the project: a package each of units, the entries completed
// with the pin's places, and the project's own file where the tool's config
// can't take one in. With a plugin of the release not approved none is opened,
// and every file is left out as one the plan can't show.
func (o ownSettings) built(ctx context.Context, from toPlace, in projectBooked) (_ toPlace, err error) {
	tools := from.tools()
	if len(tools) == 0 {
		return from, nil
	}
	if o.release != nil && len(o.release.open) > 0 {
		for _, tool := range tools {
			from = o.release.leaveTool(from, o.folder, tool, in.held)
			noteNoBuild(tool, o.again, &from)
			o.ways.take(tool)
		}
		return from, o.noteNoRuleUnbuilt(tools, in, &from)
	}
	in.leftOut = o.withKept(in.book, in.leftOut)
	chosen, err := chosenPlugins(ctx, o.plugins, o.at, from.tested)
	if err != nil {
		return toPlace{}, o.unopened(err)
	}
	defer func() { err = errors.Join(err, closePresetPlugins(chosen)) }()
	from.files = slices.Clone(from.files)
	o.peersWaived = slices.ContainsFunc(tools, func(tool string) bool {
		pl, found := chosen[tool]
		return found && keepsPeersWaiver(pl.Manifest().Wiring)
	})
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

// keepsPeersWaiver says whether an install line of w holds npm's waiver of its
// peer check.
func keepsPeersWaiver(w *plugin.Wiring) bool {
	const waiver = "--legacy-peer-deps"
	return w != nil && (slices.Contains(w.Install, waiver) || slices.Contains(w.InstallPlugin, waiver))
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
	entries, out, err := completedWith(ctx, o.plugins, o.at, in.book, in.pinned, m)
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
	req.LeftOut = append(req.LeftOut, in.leftOut...)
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
	if err := judgeBuild(m, req.Packages, got); err != nil {
		return failed(err)
	}
	left := unbuilt(m.Tool, to.files, got.Files)
	none := len(left) > 0 && o.placesNone(m, in, req.Packages, got.Files, to)
	if !none {
		o.noteNoRule(m, in, req.Packages, to)
	}
	o.noteLeftOut(m, in, req.Packages, out, to)
	// a placed file the answer leaves out would be taken away, whatever the
	// answer says it does not do
	if !none && len(left) > 0 {
		return failed(&plugin.AnswerError{Path: "/files", Why: "the plugin " + m.Name + " builds no " + left[0].Name +
			", which the release places for the tool"})
	}
	to.replace(m.Tool, own.path, got.Files)
	if none {
		// its run lines would run over a file that is not there
		got.Lines = []plugin.AddLine{}
	}
	if err := o.servedIn(m.Tool, got.Lines); err != nil {
		return err
	}
	o.noteRequires(m, in.units, got, to)
	noteUnacted(m.Tool, got, to)
	if to.lines == nil {
		to.lines = map[string][]plugin.AddLine{}
	}
	to.lines[m.Tool] = got.Lines
	if to.ruled == nil {
		to.ruled = map[string]map[string][]string{}
	}
	to.ruled[m.Tool] = rulesByFolder(req.Packages)
	if err := o.noteBuilt(m, in, got.Lines, to); err != nil {
		return failed(err)
	}
	if err := o.noteUnread(m.Tool, m.Build.Own, in.held, to); err != nil {
		return failed(err)
	}
	return nil
}

// placesNone says whether no file is placed for m's tool, whose plugin answered
// built, and notes it in to and o where so. With nothing on, a plugin may answer
// no file to load. That nothing is on is counted from what gragas sent, never
// taken from the answer.
func (o ownSettings) placesNone(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, built []plugin.BuiltFile, to *toPlace) bool {
	if anyOn(withoutLeftOut(packages, in.leftOut)) ||
		slices.ContainsFunc(built, func(f plugin.BuiltFile) bool { return f.Role == plugin.RoleBuilt }) {
		return false
	}
	if to.off == nil {
		to.off = map[string]bool{}
	}
	to.off[m.Tool] = true
	if o.none != nil {
		o.none[m.Tool] = true
	}
	o.noteNoFile(m, in, packages, to)
	return true
}

// replace puts the files to load among built in the place of those of tool. own
// is the project's own file they are built from, "" for none.
func (to *toPlace) replace(tool, own string, built []plugin.BuiltFile) {
	to.files = slices.DeleteFunc(to.files, func(f project.PlaceFile) bool { return f.Tool == tool })
	for _, f := range built {
		if f.Role == plugin.RoleBuilt {
			to.files = append(to.files, project.PlaceFile{Tool: tool, Name: f.Path, Data: []byte(f.Text), Own: own})
		}
	}
}

// anyOn says whether an entry of packages is on.
func anyOn(packages []plugin.BuildPackage) bool {
	return slices.ContainsFunc(packages, func(p plugin.BuildPackage) bool {
		return slices.ContainsFunc(p.Entries, func(e plugin.BuildEntry) bool { return e.Off == nil || !*e.Off })
	})
}

// intoBuild gives req the file of the project's own that m reads, where the
// project has it, and counts it among to's inputs either way.
func (o ownSettings) intoBuild(m plugin.Tool, in projectBooked, req *plugin.BuildRequest, to *toPlace) (ownFile, error) {
	if m.Build.Own == nil || o.bare {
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

// completedEntries is the entries of m's tool a project's build is given: taken
// from the book as a release takes its own, at m's targets alone, and left as
// link.Released leaves them with the places pinned names.
func completedEntries(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, m plugin.Tool) ([]link.Entry, error) {
	left, _, err := completedWith(ctx, installed, at, book, pinned, m)
	return left, err
}

// dropped is why a binding of the book is in no entry: the chain withholds it,
// or it waits for a place.
type dropped struct {
	chain model.Chain
	waits []link.Unnamed
}

// completedWith is completedEntries, and what it left out.
func completedWith(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, m plugin.Tool) ([]link.Entry, dropped, error) {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return nil, dropped{}, err
	}
	told, chain, err := presetChain(ctx, port.Ports{Plugins: installed}, at, book)
	if err != nil {
		return nil, dropped{}, err
	}
	f.book = told
	left, done, err := f.released(chain, m)
	if err != nil {
		return nil, dropped{}, fmt.Errorf("the entries of %s could not be completed: %w", m.Tool, err)
	}
	return left, dropped{chain, done.Waits}, nil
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

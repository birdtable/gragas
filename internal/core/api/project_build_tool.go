package coreapi

// The build of one tool's files.

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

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
	entries, out, err := completedWith(ctx, o.plugins, o.at, in, m)
	if err != nil {
		return failed(err)
	}
	req, err := buildRequest(m.Tool, m, inputs, entries)
	if err != nil {
		return failed(err)
	}
	unsaid, err := o.underPin(m.Tool, in, entries, &req, to)
	if err != nil {
		return failed(err)
	}
	req.Packages = namedEndings(m, in.book.Rules, in.tracks, req.Packages)
	noteOneConfig(m, in.parted, req.Packages, to)
	checked, err := o.placeCheckers(ctx, m, in, entries, req.Packages)
	if err != nil {
		return err
	}
	own, err := o.intoBuild(m, in, &req, to)
	if err != nil {
		return err
	}
	got, err := o.askBuild(ctx, pl, req)
	if err != nil {
		return o.buildFailed(own.path, err, failed)
	}
	if err := o.reachedFrom(checked, m.Tool, got.Files); err != nil {
		return err
	}
	left := unbuilt(m.Tool, to.files, got.Files)
	// with nothing left out there can still be none to place, see placesFiles
	none := to.placesFiles(m.Tool, len(left)) && o.placesNone(m, in, req, got.Files, to)
	if !none {
		o.noteNoRule(m, in, req.Packages, to)
	}
	o.noteLeftOut(m, in, req.Packages, out, to)
	o.noteClashes(m.Tool, clashes(in.book, m.Tool, in.units, entries), to)
	// a placed file the answer leaves out would be taken away, whatever the
	// answer says it does not do
	if !none && len(left) > 0 {
		return failed(&plugin.AnswerError{Path: "/files", Why: "the plugin " + m.Name + " builds no " + left[0].Name +
			", which the release places for the tool"})
	}
	if none && !anyOn(withoutLeftOut(req.Packages, in.leftOut)) {
		// nothing is on at any level, so a second file would run no rule; a rule
		// at report alone keeps it
		got.Files = nil
	}
	to.replace(m.Tool, own.path, got.Files)
	if err := builtBeside(&got, none, func() error { return o.buildRoot(ctx, pl, in, req, own.path, to) }); err != nil {
		return failed(err)
	}
	if err := o.servedIn(m.Tool, got.Lines); err != nil {
		return err
	}
	o.noteRequires(m, in.units, got, to)
	noteUnacted(m.Tool, got, to)
	o.noteUnsaidLevels(m.Tool, req.Packages, unsaid, to)
	to.keepBuilt(m, got.Lines, rulesByFolder(req.Packages))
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
func (o ownSettings) placesNone(m plugin.Tool, in projectBooked, req plugin.BuildRequest, built []plugin.BuiltFile, to *toPlace) bool {
	packages := req.Packages
	if anyOn(withoutLeftOut(asDecided(packages, req.Level), in.leftOut)) ||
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

// replace puts the files of built in the place of those of tool: the ones to
// load, and apart from them the ones only shown. own is the project's own file
// they are built from, "" for none.
func (to *toPlace) replace(tool, own string, built []plugin.BuiltFile) {
	ofTool := func(f project.PlaceFile) bool { return f.Tool == tool }
	to.files, to.shown = slices.DeleteFunc(to.files, ofTool), slices.DeleteFunc(to.shown, ofTool)
	for _, f := range built {
		switch f.Role {
		case plugin.RoleBuilt:
			to.files = append(to.files, project.PlaceFile{Tool: tool, Name: f.Path, Data: []byte(f.Text), Own: own})
		case plugin.RoleShown:
			to.shown = append(to.shown, project.PlaceFile{Tool: tool, Name: f.Path, Data: []byte(f.Text)})
		}
	}
}

// anyOn says whether an entry of packages is on.
func anyOn(packages []plugin.BuildPackage) bool {
	return slices.ContainsFunc(packages, func(p plugin.BuildPackage) bool {
		return slices.ContainsFunc(p.Entries, func(e plugin.BuildEntry) bool { return e.Off == nil || !*e.Off })
	})
}

// placesFiles says whether tool has a file to place: one of left that the build
// did not write, or one the release lists none of.
func (to *toPlace) placesFiles(tool string, left int) bool {
	return left > 0 || to.unshipped[tool]
}

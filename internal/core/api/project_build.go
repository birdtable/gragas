package coreapi

// The files a project's placed tools read are the answers of their plugins'
// build: the one call, for what is placed and for whether what is there is
// still that.

import (
	"context"
	"errors"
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
	// levels are the pin's lines of level, judged on day.
	levels []model.PinLevel
	day    string
	// changes are the pin's lines of change.
	changes []project.Changed
	// waits are the rules that wait, as the lock the build is for has them.
	waits []model.LockWait
	// packages are the pins of the project's packages, which what is compared
	// with the build reads their level lines from.
	packages []project.PackagePin
	// checkers says where the checker code of an entry stands.
	checkers checkerSite
	// modules reads the project's module, for a place filled as imports
	modules func(string) (string, error)
}

// bookedAt is what the build of the project at l is made from: of, which holds
// the places its pin names and the files its lock holds, filled from the release
// got and the project's packages.
func bookedAt(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, got pinnedRelease, of projectBooked) (projectBooked, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return projectBooked{}, projectNotReady(err)
	}
	units, _, nested, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(got.book.Vocabulary))
	if err != nil {
		return projectBooked{}, projectNotReady(err)
	}
	book, err := withOwnRules(ctx, p, l, ask, got.book)
	if err != nil {
		return projectBooked{}, err
	}
	of.release, of.book, of.units = got.held, got.book, units
	l.Packages, of.packages = nested.Pins, nested.Pins
	of.checkers = checkerSiteOf(l, got, nil)
	of.leftOut = pinLeftOut(book, l.Folder, l.Pin.Take, l.Pin.Skips, dateOf(ask.Today))
	of.levels, of.day = l.Levels(), dateOf(ask.Today)
	if of.changes, err = changesOf(l.PinPath, l.Pin, book.Rules, of.day); err != nil {
		return projectBooked{}, projectNotReady(err)
	}
	if of.waits == nil && l.Records.Lock != nil {
		of.waits = refilled(l.Records.Lock.Waits, of.book, of.pinned)
	}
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
	in.leftOut, in.modules = o.withKept(in.book, in.leftOut), o.modules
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

// keepBuilt keeps the lines the build of tool gave and the rules each folder's
// file holds.
func (to *toPlace) keepBuilt(tool string, lines []plugin.AddLine, ruled map[string][]string) {
	if to.lines == nil {
		to.lines = map[string][]plugin.AddLine{}
	}
	to.lines[tool] = lines
	if to.ruled == nil {
		to.ruled = map[string]map[string][]string{}
	}
	to.ruled[tool] = ruled
}

// buildFailed is the end of a build that gave err. A refusal is said of the
// project's own file at, where it has one, and everything else by failed.
func (o ownSettings) buildFailed(at string, err error, failed func(error) error) error {
	var refused *plugin.CallError
	if at != "" && errors.As(err, &refused) && refused.Code == plugin.CodeRefused {
		return o.refused(at, at+" holds a setting that cannot be built into the placed file: "+refused.Error())
	}
	return failed(err)
}

// askBuild is pl's build of req, asked in the folders its tool counts from, its
// answer judged as asked and turned back.
func (o ownSettings) askBuild(ctx context.Context, pl port.Plugin, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	m := pl.Manifest()
	f, err := o.frameFor(m.Tool)
	if err != nil {
		return plugin.BuildResponse{}, err
	}
	asked, not := f.ask(req)
	got, err := pl.Build(ctx, asked)
	if err != nil {
		return got, err
	}
	if err := judgeBuild(m, asked.Packages, got); err != nil {
		return got, err
	}
	got = f.answer(got)
	got.NotDone = append(slices.Clip(got.NotDone), not...)
	return got, nil
}

// heldPackages are tool's packages as a build is handed them, each rule that
// waits at the value in force, with what is shown beside.
func heldPackages(in projectBooked, tool string, entries []link.Entry) ([]plugin.BuildPackage, []plugin.RuleChange, error) {
	packages, err := buildPackages(in.book, tool, in.units, entries)
	if err != nil {
		return nil, nil, err
	}
	return heldBack(in.waits, ownBound(ownRules(in.book), entries), leftOutWhole(in.leftOut), trialRules(in.book), tool, packages)
}

// underPin puts on req, the build of tool, its packages as the pin's lines say
// them: of level, of skip and of change. It returns the lines of level that are
// still to be said.
func (o ownSettings) underPin(tool string, in projectBooked, entries []link.Entry, req *plugin.BuildRequest, to *toPlace) ([]project.Levelled, error) {
	var unsaid []project.Levelled
	var err error
	if req.Packages, req.Shown, err = heldPackages(in, tool, entries); err != nil {
		return nil, err
	}
	req.Packages, req.Level, unsaid = levelled(in.book, o.folder, project.WaitingLevels(in.levels, in.waits, in.day), in.day, req.Packages)
	req.LeftOut = append(req.LeftOut, in.leftOut...)
	return unsaid, o.changeBuild(tool, in, req, to)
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
	if err := o.reachedFrom(in.checkers, m.Tool, checked, got.Files); err != nil {
		return err
	}
	left := unbuilt(m.Tool, to.files, got.Files)
	none := len(left) > 0 && o.placesNone(m, in, req, got.Files, to)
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
	to.keepBuilt(m.Tool, got.Lines, rulesByFolder(req.Packages))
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

// withOwnRules is rulebook with the project's own rules in it, less the rules
// they replace, as check reads the two: what is built holds them.
func withOwnRules(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, rulebook model.Book) (model.Book, error) {
	l, err := project.OpenOwn(p.Tree, l)
	if err != nil {
		return model.Book{}, projectNotReady(maskedRefusal(p.Owned, ask.NamesFile, err))
	}
	if l.Own == "" {
		return rulebook, nil
	}
	own, err := ownRulesBook(ctx, p, l, ask.NamesFile, rulebook)
	if err != nil {
		return model.Book{}, MaskRefusal(p.Owned, ask.NamesFile, err)
	}
	book, _ := withOwn(rulebook, own)
	return book, nil
}

// trialRules are the ids of the rules of book that are on trial.
func trialRules(book model.Book) map[model.RuleID]bool {
	out := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		if r.Status == model.Trial {
			out[r.ID] = true
		}
	}
	return out
}

// ownRules are the ids of the project's own rules in book.
func ownRules(book model.Book) map[model.RuleID]bool {
	out := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		if r.Own {
			out[r.ID] = true
		}
	}
	return out
}

package coreapi

// The plan of init's project form: the files it would write and what they
// change, made from what was read of them before.

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectInitInputs reads the files init would write, for the plan's input
// set: the digest of each, the empty digest for one that is not there.
func projectInitInputs(tree port.Tree, root model.Root) ([]model.Input, error) {
	var out []model.Input
	for _, name := range projectInitFiles() {
		b, err := tree.Read(root, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, model.Input{Path: name})
		case err != nil:
			return nil, fmt.Errorf("%s could not be read: %w", name, err)
		default:
			out = append(out, model.Input{Path: name, Digest: apply.DigestBytes(b)})
		}
	}
	return out, nil
}

// digestIn is the digest file had when inputs were read, empty when it was not
// there.
func digestIn(inputs []model.Input, file string) model.Digest {
	i := slices.IndexFunc(inputs, func(in model.Input) bool { return in.Path == file })
	if i < 0 {
		return ""
	}
	return inputs[i].Digest
}

func projectSummary(f ProjectInit, file string) string {
	if file == projectPinPath {
		followed := []string{f.Rulebook + " " + f.Version}
		for _, m := range f.More {
			followed = append(followed, m.Rulebook+" "+m.Version)
		}
		return "the rulebook followed: " + strings.Join(followed, ", ")
	}
	if f.list.next == nil {
		return stateSaid(model.ProjectState{}, f.Source)
	}
	return stateSaid(*f.list.next, f.Source)
}

// projectOwn is the pin and the state file init writes, over what inputs read
// of them. A pin the form replaces is written only over the bytes read, one it
// keeps is written only to take a publisher, and a state file beside either
// stays as it is. Beside no pin, a state file that is there is written only with
// what the read of the withdrawn list made of it (readingList), and only over
// the bytes read; where that read leaves nothing to keep, or nothing new, it
// stays as it is.
func projectOwn(f ProjectInit, inputs []model.Input) ([]model.Target, error) {
	var own []model.Target
	if !f.kept || f.code.moves() {
		was := f.pinWas
		if f.replaced != nil {
			var err error
			if was, err = f.withoutGoing(was); err != nil {
				return nil, err
			}
		}
		pin, err := plannedPin(projectPinPath, was, f.pin())
		if err != nil {
			return nil, err
		}
		own = []model.Target{{Path: projectPinPath, Data: pin}}
	}
	if len(own) > 0 && (f.replaced != nil || f.kept || f.moved != nil) {
		own[0].Before = digestIn(inputs, projectPinPath)
	}
	there := digestIn(inputs, projectStatePath)
	if there != "" && (f.kept || f.replaced != nil || f.moved != nil || f.list.next == nil) {
		return own, nil
	}
	var held model.ProjectState
	if f.list.next != nil {
		held = *f.list.next
	}
	held.Format = project.StateFormat
	state, err := project.RenderState(held)
	if err != nil {
		return nil, fmt.Errorf("init: the state file: %w", err)
	}
	if there == apply.DigestBytes(state) {
		return own, nil
	}
	return append(own, model.Target{Path: projectStatePath, Data: state, Before: there}), nil
}

// keptLine says what becomes of a pin that stays, and which files of own are
// made beside it.
func (f ProjectInit) keptLine(own []model.Target) string {
	made := lockPath()
	if slices.ContainsFunc(own, func(t model.Target) bool { return t.Path == projectStatePath }) {
		made = projectStatePath + " and " + made
	}
	stays := "stays as it is"
	if f.code.moves() {
		stays = "gains only the publishers this yes takes"
	}
	return projectPinPath + " says so already and " + stays + ": it has no lock, and this makes " + made + " beside it"
}

// movedLines is what the plan says of a move of the parts over the lock was,
// none where the form moves none.
func (f ProjectInit) movedLines(was model.LockRecord) []string {
	if f.moved == nil {
		return nil
	}
	lines := []string{"its parts were " + strings.Join(f.moved.Parts(), ", ")}
	if stay := without(f.tags(), model.DeclaredTags(f.Parts, nil)); len(stay) > 0 {
		lines = append(lines, "its other tags stay: "+strings.Join(stay, ", "))
	}
	if len(f.gone) > 0 {
		lines = append(lines, "the new parts no longer have "+strings.Join(ShownPieces(f.gone, f.gone), ", ")+": their hook and CI lines, and their files below .gragas/presets, are yours to take out")
	}
	if len(was.Written) > 0 {
		lines = append(lines, "init writes no file for a harness: those the lock lists stay as the old parts made them")
	}
	return lines
}

// goneTools are the tools with a rule in force under the parts the form moves
// from and none under its new ones, none where the form moves no parts.
func (f ProjectInit) goneTools(book model.Book) []string {
	if f.moved == nil {
		return nil
	}
	now := usedTools(book, f.scopes(book, f.tags()))
	return slices.DeleteFunc(usedTools(book, f.scopes(book, f.moved.Tags)), func(tool string) bool { return slices.Contains(now, tool) })
}

// pinChange is the change of the pin file, with what it said before where the
// form replaces it or moves its parts.
func (f ProjectInit) pinChange(c model.Change) model.Change {
	switch {
	case f.replaced != nil:
		var gone []string
		for i, e := range f.replaced.Entries() {
			if f.replacedWhy[i] != "" {
				gone = append(gone, e.Rulebook+" "+e.Version)
			}
		}
		c.Before = "the rulebook followed: " + strings.Join(gone, ", ")
	case f.moved != nil:
		c.Before, c.After = "the parts followed: "+strings.Join(f.moved.Parts(), ", "), "the parts followed: "+strings.Join(f.Parts, ", ")
	}
	return c
}

// vouched is what a plan says stands behind the fingerprint hash it takes for
// release version of rulebook: the release's tag where it states that one, and
// else the person, whose yes to the plan is then all there is.
func vouched(got release.Fetched, rulebook, version, hash string) string {
	if got.Filled && got.Tag == (model.TagInfo{}) {
		return "its tag was not asked in this run"
	}
	if stated, err := release.TagStates(got.Tag, rulebook, version); err == nil && stated == hash {
		return "which its tag states"
	}
	return "which its tag does not state: it rests on your word"
}

// projectPlan is the files, those the release places first and the lock last,
// and the plan for the release got. The lock holds the plugins of was, those of
// the release and of the harnesses; these, the rules that wait, the files written through them and the
// package's place stay, but for a package the form names and takes, whose place
// is the one written.
func projectPlan(f ProjectInit, read pinnedRelease, each []releasePlugged, own []model.Target, placed project.Placing, was model.LockRecord) ([]model.Target, model.Plan, error) {
	got := read.held
	var plugins []string
	for _, e := range got.List.Files {
		if strings.HasPrefix(e.Path, "plugins/") && strings.HasSuffix(e.Path, ".wasm") {
			plugins = append(plugins, e.Path+" "+digest.Prefix+e.Digest)
		}
	}
	lock := model.LockRecord{Gragas: f.row, Waits: was.Waits, Asked: was.Asked, Tools: slices.Concat([]model.LockFile{}, placed.Tools), Written: was.Written}
	releases := releasesOf(read)
	lock.Rulebooks = append(lock.Rulebooks, f.lockBooks(was, releases, each != nil)...)
	lock = lockRows(lock, each, was.First().Plugins)
	targets := slices.Concat(placed.Targets, own)
	pl := model.Plan{Delta: model.Delta{Changes: slices.Clone(placed.Changes)}}
	pl.Delta.Changes = append(pl.Delta.Changes, f.ownChanges(own)...)
	pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + lockPath(), Field: "content", After: "the release resolved, and the digest of each of its files"})
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		return nil, model.Plan{}, fmt.Errorf("init: the lock: %w", err)
	}
	targets = append(targets, model.Target{Path: lockPath(), Data: data})
	var follows []string
	for i, v := range f.each() {
		held := releases[i].held
		follows = append(follows, fmt.Sprintf("the project follows %s %s, %s and held to %s, %s", v.Rulebook, v.Version, v.readFrom(held), v.ContentHash, vouched(held, v.Rulebook, v.Version, v.ContentHash)))
	}
	pl.Sections = []model.Section{{Title: "what changes", Lines: append(follows, "its parts are "+strings.Join(f.Parts, ", "))}}
	for i, v := range f.each() {
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, v.takenLines(releases[i].held)...)
	}
	pl.Sections[0].Lines = append(pl.Sections[0].Lines, f.rowLines...)
	for _, row := range f.bookRows {
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, saidSentence(row, f.say))
	}
	if f.replaced != nil {
		f.sayReplacing(&pl.Sections[0])
	}
	pl.Sections[0].Lines = append(pl.Sections[0].Lines, f.movedLines(was)...)
	if f.kept {
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, f.bookMoves...)
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, f.keptLine(own))
	}
	if f.replaced != nil {
		going := f.going()
		pl.Sections = append(pl.Sections, droppedSections(&going, f.say)...)
	}
	pl.Sections = append(pl.Sections, placedSection(placed, f.say)...)
	pl.Sections = append(pl.Sections, f.code.sections()...)
	if len(plugins) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "plugins the release carries", Lines: plugins})
	}
	warnings := slices.Clone(f.list.rows)
	for i, v := range f.each() {
		if m := releases[i].held.Moved; m != nil {
			warnings = append(warnings, movedTagSaid(v.Version, m))
		}
	}
	if len(warnings) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "warning", Lines: warnings})
	}
	if rows := slices.DeleteFunc([]string{ToolsFromRules(f.Wiring), WithoutAdapter(f.Wiring), WithoutHook(f.Wiring)}, func(r string) bool { return r == "" }); len(rows) > 0 {
		pl.Sections = append(pl.Sections, model.Section{Title: "wiring", Lines: rows})
	}
	return targets, pl, nil
}

// lockBooks are the lock's rows of the rulebooks, each with its release's
// files.
func (f ProjectInit) lockBooks(was model.LockRecord, releases []pinnedRelease, several bool) []model.LockRulebook {
	var rows []model.LockRulebook
	for i, v := range f.each() {
		held := releases[i].held
		var files []model.LockFile
		for _, e := range held.List.Files {
			files = append(files, model.LockFile{Path: e.Path, Digest: digest.Prefix + e.Digest})
		}
		row := model.LockRulebook{
			Release: v.Rulebook, Version: v.Version, Commit: heldCommit(was, v.Rulebook, v.Version, v.ContentHash, held.Commit), Fingerprint: v.ContentHash,
			Files: files, Plugins: []model.LockPlugin{},
		}
		if !several {
			row.Package, row.Plugins = f.taken.over(was.First().Package), append(row.Plugins, was.First().Plugins...)
		} else {
			row.Package = f.packageOf(was, v.Rulebook)
		}
		rows = append(rows, row)
	}
	return rows
}

// ownChanges are the changes to the pin and the state file.
func (f ProjectInit) ownChanges(own []model.Target) []model.Change {
	var out []model.Change
	for _, t := range own {
		c := model.Change{Entity: "file:" + t.Path, Field: "content", After: projectSummary(f, t.Path)}
		switch {
		case t.Path == projectPinPath:
			c = f.pinChange(c)
		case t.Before != "":
			c.Before = stateSaid(f.list.held, f.Source)
		}
		out = append(out, c)
	}
	return out
}

// sayReplacing adds to section the lines of the pin init writes over.
func (f ProjectInit) sayReplacing(section *model.Section) {
	// the true lines are raw, so the plan is one plan under every list;
	// the pin's line has a drawn form too, said before its source is cut
	at := len(section.Lines)
	raw := f.replacing(nil)
	section.Lines = append(section.Lines, raw...)
	if f.say == nil {
		return
	}
	shown := make([]string, at+len(raw))
	for i, line := range f.replacing(f.say) {
		if i == 0 || line != raw[i] {
			shown[at+i] = line
		}
	}
	section.Shown = &model.Section{Lines: shown}
}

package coreapi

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
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
	"github.com/birdtable/gragas/internal/port"
)

// UnlockedPin is the pin of the project at root when init sets the project up
// from it: one of a release, in a project with no lock. built says the release
// was made with gragas release, so the pin stays and init makes the lock it
// lacks; otherwise the release holds no rulebook.json or its tag states no
// fingerprint (holdsSource), and init replaces the pin. It is nil for a pin that is not
// init's to touch: one beside a lock, in order or not, one that is refused, and
// one that names a folder of the repository. Beside a lock of another form it is
// a refusal, and beside one the disk does not give an error (otherLockForm). The
// release is fetched into the cache and held to the fingerprint its tag states,
// and to f.ContentHash, first: a tree that is not the
// one meant is a refusal (RefusalOf), and one that cannot be read is an error.
// f.Rulebook, "" for the pin's, is the one to follow in place of a pin that goes:
// another is refused, as that is a switch. f.ContentHash, "" for none, is of the
// release of f.Version: with another version than the pin's it says nothing of it.
// goes says of each entry of the pin whether init replaces it, and is empty
// where old is nil; f.More are the further rulebooks typed.
func UnlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, built bool, goes []bool, err error) {
	old, why, err := unlockedPin(ctx, p, root, f)
	for _, w := range why {
		goes = append(goes, w != "")
	}
	return old, old != nil && !anyGoes(why), goes, err
}

// anyGoes says whether a release of the pin's is one init replaces.
func anyGoes(why []string) bool {
	return slices.ContainsFunc(why, func(w string) bool { return w != "" })
}

// unlockedPin is UnlockedPin with why each entry of the pin is one init
// replaces, as holdsSource says it, "" for a built release.
func unlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, why []string, err error) {
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		if err := otherLockForm(p, root); err != nil {
			return nil, nil, err
		}
		return nil, nil, lockWithNoPin(p, root)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return nil, nil, nil
	}
	// the command's entries stand beside the pin's in its order
	cmds := f.each()
	entries := pin.Entries()
	why = make([]string, len(entries))
	for i, e := range entries {
		var of ProjectInit
		if i < len(cmds) {
			of = cmds[i]
		}
		if why[i], err = of.judged(ctx, p, f, e); err != nil {
			return nil, nil, err
		}
	}
	if !anyGoes(why) {
		return &pin, why, nil
	}
	for i, e := range entries {
		if i < len(cmds) && cmds[i].Rulebook != "" && cmds[i].Rulebook != e.Rulebook {
			return nil, nil, &release.Refusal{
				Msg:  fmt.Sprintf("%s names the rulebook %s, and the command gives %s: moving to another rulebook is a switch, and init makes none", projectPinPath, e.Rulebook, cmds[i].Rulebook),
				Hint: "leave --rulebook out", Advice: true,
			}
		}
	}
	return &pin, why, nil
}

// judged is holdsSource of the pin's entry e, where of is the command's entry
// beside it and whole the command's form.
func (of ProjectInit) judged(ctx context.Context, p port.Ports, whole ProjectInit, e model.PinEntry) (string, error) {
	pin := model.Pin{Rulebook: e.Rulebook, Source: e.Source, Version: e.Version}
	typed := of.ContentHash
	if of.Version != "" && of.Version != e.Version {
		typed = ""
	}
	// the named package is of the release the command names, so it can stand for
	// the pin's release only where they are one
	read := readPinned
	if (of.Version == "" || of.Version == e.Version) && (of.Source == "" || of.Source == e.Source) {
		read = func(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
			return whole.Installed.read(ctx, p, rs, pin, false)
		}
	}
	why, err := holdsSource(ctx, p, whole.Releases, pin, typed, read)
	if err != nil {
		return "", planRefusal(err, sourceOf(pin, typed, contentHashFlag), "")
	}
	return why, nil
}

// sourceOf is the release pin names, held to hash, which field gives: "" holds
// it to the fingerprint its tag states alone.
func sourceOf(pin model.Pin, hash, field string) pinned {
	return pinned{role: "project", rulebook: pin.Rulebook, version: pin.Version, source: pin.Source, hash: hash, field: field}
}

// pinReader reads one pinned release, as readPinned does.
type pinReader func(context.Context, port.Ports, Releases, pinned) (pinnedRelease, error)

// notMade is said of a release whose tag states no fingerprint, after its name.
const notMade = "was not made with gragas release"

// holdsSource is why the release pin names is not one a project is set up on,
// as it follows the release's name: it holds no rulebook.json
// (release.NoTable), or has a tag that states no fingerprint, so it is the
// rulebook's source (notMade). It is
// "" for a built release. A release holds the source's own files, so only the tag's message
// tells the two apart (release.TagStates); a versions folder has no tag and is
// no source. typed, the tree's hash given by a person who has it from the owner,
// stands for a fingerprint the tag does not state. A release that is refused,
// its tag's message included, or that cannot be read is an error. read reads it.
func holdsSource(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, typed string, read pinReader) (string, error) {
	rs.Fetch = true
	want := sourceOf(pin, typed, contentHashFlag)
	got, err := read(ctx, p, rs, want)
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && ref.Cause == release.FileMissing {
		return release.NoTable, nil
	}
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && typed == "" {
		return notMade, nil
	}
	tag := got.held.Tag
	var tableErr error // a source's rows carry no digest: its silent tag is said first
	if bad, ok := errors.AsType[*release.Refused](err); ok && bad.Cause == release.CheckerBad {
		tableErr, err = err, nil
	}
	if err != nil {
		return "", err
	}
	if tag.Folder {
		return "", tableErr
	}
	if _, err := release.TagStates(tag, pin.Rulebook, pin.Version); err != nil {
		want.say = rs.Say
		return "", want.unread(err, rs.Again)
	}
	return "", tableErr
}

// overPin is the form f over the pin of the project at root that has no lock:
// one init replaces, or one of a built release, which it keeps; and f when there
// is none. The pinned release again, in place of a pin that goes, is not ready,
// as it is no built release.
func (f ProjectInit) overPin(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	old, why, err := unlockedPin(ctx, p, root, f)
	if err != nil {
		return f, err
	}
	if old == nil {
		if f.Moves {
			if f, err = f.movingParts(p, root); err != nil {
				return f, err
			}
		}
		f.wasLock = heldLock(p.Tree, root)
		f.lockCommit = heldCommit(f.wasLock, f.Rulebook, f.Version, f.ContentHash, "")
		return f, nil
	}
	if !anyGoes(why) {
		if f, err = f.keeping(*old); err != nil {
			return f, err
		}
		f.bookMoves, err = movedBooks(p, root, *old)
		return f, err
	}
	if err := f.replaces(*old, why); err != nil {
		return f, err
	}
	f.replaced, f.replacedWhy = old, why
	return f, nil
}

// replaces is nil where the form may replace old, of which why says which
// entries go: it names each rulebook of old, says of one that stays what old
// says, and moves each that goes.
func (f ProjectInit) replaces(old model.Pin, why []string) error {
	cmds, entries := f.each(), old.Entries()
	if len(cmds) < len(entries) {
		return &apply.NotReadyError{
			Reason: projectPinPath + " lists the rulebooks " + rulebookNames(entries) + ", and the command names " + f.named(),
			Hint:   "name each of them with --rulebook, --from and --version, in the pin's order", Advice: true,
		}
	}
	for i, e := range entries {
		v := cmds[i]
		if why[i] == "" {
			var other []string
			if v.Source != e.Source {
				other = append(other, "--from")
			}
			if v.Version != e.Version {
				other = append(other, "--version")
			}
			if len(other) > 0 {
				return &apply.NotReadyError{
					Reason: fmt.Sprintf("release %s of %s is built, and init keeps that entry as %s says it: the command says something else with %s", e.Version, e.Rulebook, projectPinPath, strings.Join(other, ", ")),
					Hint:   "give what " + projectPinPath + " says of " + e.Rulebook, Advice: true,
				}
			}
			continue
		}
		if e.Version != v.Version || e.Source != v.Source {
			continue
		}
		if why[i] == release.NoTable {
			return &apply.NotReadyError{
				Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already", v.Version, v.Rulebook, why[i], projectPinPath),
				Hint:   "gragas init --version <a newer release>",
			}
		}
		return &apply.NotReadyError{
			Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already: %s", v.Version, v.Rulebook, why[i], projectPinPath, release.MadeFirst),
			Hint:   "gragas init --version <a built release>, once the maintainer of " + v.Rulebook + " has made one",
		}
	}
	return nil
}

// keeping is the form f over pin, of a built release: the pin stays as it is,
// and only the files beside it are made. An answer that says something else than
// the pin is refused by the flag that gives it, and none of them is said, as a
// source can hold a secret.
func (f ProjectInit) keeping(pin model.Pin) (ProjectInit, error) {
	other := f.otherThan(pin)
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("%s has no lock beside it, and init makes the lock of what that pin says: the command says something else with %s", projectPinPath, flags),
			Hint: "leave " + flags + " out", Advice: true,
		}
	}
	f.kept, f.keeps = true, pin
	return f, nil
}

// held reports whether the project has every file of targets already, as
// heldAlready says it. A pin the form replaces says something else, and one it
// keeps lacks its lock, so nothing is held.
func (f ProjectInit) held(inputs []model.Input, targets []model.Target) (bool, error) {
	if f.replaced != nil || f.kept || f.moved != nil {
		return false, nil
	}
	return heldAlready(inputs, targets)
}

// movedBooks says which rulebooks of a pin of several stand at another version
// than the history at root last records for them: a person moves one by writing
// its version in the pin and taking the lock away, and the plan of init names
// it. None for a pin of one, or for a project with no history.
func movedBooks(p port.Ports, root model.Root, pin model.Pin) ([]string, error) {
	if len(pin.More) == 0 {
		return nil, nil
	}
	entries, _, err := format.ReadHistory(p.Tree, p.Schema, root, path.Dir(format.ProjectHistoryFile))
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %w", format.ProjectHistoryFile, err)
	}
	last := map[string]string{}
	for _, e := range entries {
		if at, ok := strings.CutPrefix(e.Entity, "release:"); ok {
			name, version, _ := strings.Cut(at, "@")
			last[name] = version
		}
	}
	var lines []string
	for _, e := range pin.Entries() {
		if was := last[e.Rulebook]; was != "" && was != e.Version {
			lines = append(lines, fmt.Sprintf("the rulebook %s moves from %s, which %s last records, to %s", e.Rulebook, was, format.ProjectHistoryFile, e.Version))
		}
	}
	return lines, nil
}

// replacedLines says which pin goes, and what of it stays.
func replacedLines(old *model.Pin, say func(string) string) []string {
	was := fmt.Sprintf("the pin it replaces: %s %s from %s, its parts %s", old.Rulebook, old.Version, shownSource(old.Source, say), strings.Join(old.Parts(), ", "))
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was}
	return lines
}

// shownSource is source as a line says it, through say where there is one.
func shownSource(source string, say func(string) string) string {
	if say != nil {
		source = say(source)
	}
	return release.Shown(source)
}

// replacing are the lines of a plan that replaces a pin: the pin and why, and
// over several rulebooks each entry that goes, comes and stays.
func (f ProjectInit) replacing(say func(string) string) []string {
	old, why := f.replaced, f.replacedWhy
	if len(old.More) == 0 && len(f.More) == 0 {
		return append(replacedLines(old, say), replacedReason(old.Version, why[0]))
	}
	was := "the pin it replaces: its parts " + strings.Join(old.Parts(), ", ")
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was}
	entries, cmds := old.Entries(), f.each()
	comes := func(v ProjectInit) string {
		return fmt.Sprintf("the entry that comes: %s %s from %s", v.Rulebook, v.Version, shownSource(v.Source, say))
	}
	for i, v := range cmds {
		switch {
		case i >= len(entries):
			lines = append(lines, comes(v))
		case why[i] == "":
			lines = append(lines, "the entry that stays: "+entries[i].Rulebook+" "+entries[i].Version)
		default:
			e := entries[i]
			lines = append(lines, fmt.Sprintf("the entry it replaces: %s %s from %s", e.Rulebook, e.Version, shownSource(e.Source, say)),
				replacedReason(e.Version+" of "+e.Rulebook, why[i]), comes(v))
		}
	}
	return lines
}

// droppedTitle says of the lines it heads that the new pin lacks them. They are
// not carried over, since the new release may not have the rules they name.
const droppedTitle = "The lines of the old pin that go: who still wants one writes it into the new pin"

// mostDropped is how many of those lines are named.
const mostDropped = 20

// droppedLines names the change, level, skip and take lines of a replaced pin, each by
// its word and what it names; init writes no such line. Nil for a pin with none.
func droppedLines(old *model.Pin, say func(string) string) []string {
	var lines []string
	add := func(word, names string) {
		if say != nil {
			names = say(names)
		}
		lines = append(lines, word+" "+release.Shown(names))
	}
	subject := func(name string) string { return model.SubjectDimension + ":" + name }
	for _, c := range old.Changes {
		add("change", c.Rule)
	}
	for _, l := range old.Levels {
		add("level", l.For)
	}
	for _, s := range old.Skips {
		switch {
		case s.Rule != "":
			add("skip", s.Rule)
		case s.Tag != "":
			add("skip", s.Tag)
		default:
			add("skip", subject(s.Subject))
		}
	}
	for _, t := range old.Take {
		if t.Rule != "" {
			add("take", t.Rule)
		} else {
			add("take", subject(t.Subject))
		}
	}
	if more := len(lines) - mostDropped; more > 0 {
		lines = append(lines[:mostDropped], fmt.Sprintf("and %d more", more))
	}
	return lines
}

// droppedSections is the section of a plan that names those lines, none where
// the pin has none.
func droppedSections(old *model.Pin, say func(string) string) []model.Section {
	lines := droppedLines(old, say)
	if lines == nil {
		return nil
	}
	return []model.Section{{Title: droppedTitle, Lines: droppedLines(old, nil), Shown: &model.Section{Title: droppedTitle, Lines: lines}}}
}

// droppedNamed is the dropped lines sections name, as the screen says them.
func droppedNamed(sections []model.Section) []string {
	for _, s := range sections {
		if s.Title == droppedTitle && s.Shown != nil {
			return s.Shown.Lines
		}
	}
	return nil
}

// replacedReason says why the pin of version goes: why, as holdsSource says it.
func replacedReason(version, why string) string {
	if why == notMade {
		why += ", so no project is set up on it"
	}
	return "release " + version + " " + why
}

// goes says whether a line of skip, level or change that names name is one of
// a rulebook whose entry goes. A bare rule id is the first rulebook's and
// book:id a later one's. A line that names a tag or a subject is the whole
// project's, and goes only where every entry does.
func (f ProjectInit) goes(name string) bool {
	entries := f.replaced.Entries()
	before, _, colon := strings.Cut(name, ":")
	if !colon {
		return name != "" && f.replacedWhy[0] != ""
	}
	for i := 1; i < len(entries); i++ {
		if entries[i].Rulebook == before {
			return f.replacedWhy[i] != ""
		}
	}
	return f.allGo()
}

func (f ProjectInit) allGo() bool {
	return !slices.Contains(f.replacedWhy, "")
}

// levelGoes is goes of a line of level, by what it is for: rule:<id> is its
// rule's, book:<name> is that rulebook's, and all, new and subject:<name> are
// the whole project's.
func (f ProjectInit) levelGoes(k model.PinLevel) bool {
	if name, ok := strings.CutPrefix(k.For, model.LevelForBook); ok {
		i := slices.IndexFunc(f.replaced.Entries(), func(e model.PinEntry) bool { return e.Rulebook == name })
		return i >= 0 && f.replacedWhy[i] != ""
	}
	if id, ok := strings.CutPrefix(k.For, model.LevelForRule); ok {
		return f.goes(id)
	}
	return f.allGo()
}

// skipGoes is goes of a line of skip.
func (f ProjectInit) skipGoes(s model.Skip) bool {
	if s.Rule != "" {
		return f.goes(s.Rule)
	}
	return f.allGo()
}

// linesGone says of each line of change, level and skip of the replaced pin
// whether it goes, in the pin's order. The file, the plan and the pin init
// builds with are all made from this.
func (f ProjectInit) linesGone() (change, level, skip []bool) {
	for _, c := range f.replaced.Changes {
		change = append(change, f.goes(c.Rule))
	}
	for _, l := range f.replaced.Levels {
		level = append(level, f.levelGoes(l))
	}
	for _, s := range f.replaced.Skips {
		skip = append(skip, f.skipGoes(s))
	}
	return change, level, skip
}

// linesThat is a pin that holds the lines of change, level and skip of the
// replaced pin that go, or with gone false those that stay.
func (f ProjectInit) linesThat(gone bool) model.Pin {
	change, level, skip := f.linesGone()
	return model.Pin{
		Changes: pickLines(f.replaced.Changes, change, gone),
		Levels:  pickLines(f.replaced.Levels, level, gone),
		Skips:   pickLines(f.replaced.Skips, skip, gone),
	}
}

func pickLines[T any](lines []T, goes []bool, gone bool) []T {
	var out []T
	for i, l := range lines {
		if goes[i] == gone {
			out = append(out, l)
		}
	}
	return out
}

// going is a pin that holds the lines of the replaced pin that go, the take of
// a later rulebook naming it.
func (f ProjectInit) going() model.Pin {
	out := f.linesThat(true)
	old := f.replaced
	for i, e := range old.Entries() {
		if f.replacedWhy[i] == "" {
			continue
		}
		for _, t := range e.Take {
			if i > 0 && t.Rule != "" {
				t.Rule = e.Rulebook + ":" + t.Rule
			}
			out.Take = append(out.Take, t)
		}
	}
	return out
}

// withoutGoing is the pin's file was without its lines of skip, level and
// change that go: a write of the whole pin leaves those three as they stand.
func (f ProjectInit) withoutGoing(was []byte) ([]byte, error) {
	change, level, skip := f.linesGone()
	lists := []struct {
		name string
		at   []bool
	}{{"change", change}, {"level", level}, {"skip", skip}}
	// the text was read as a pin already, and RewritePin judges what comes of it
	judge := func([]byte) error { return nil }
	var err error
	for _, l := range lists {
		if len(l.at) > 0 && !slices.Contains(l.at, false) {
			if was, err = pinedit.Unset(was, "", l.name, judge); err != nil {
				return nil, fmt.Errorf("take %s out of %s: %w", l.name, projectPinPath, err)
			}
			continue
		}
		for i, goes := range slices.Backward(l.at) {
			if !goes {
				continue
			}
			if was, err = pinedit.Remove(was, "/"+l.name, i, judge); err != nil {
				return nil, fmt.Errorf("take a line of %s out of %s: %w", l.name, projectPinPath, err)
			}
		}
	}
	return was, nil
}

// lockWithNoPin refuses a lock that stands where the pin is gone, naming the
// file to bring back: a pin init made anew could name another release than the
// lock's.
func lockWithNoPin(p port.Ports, root model.Root) error {
	if _, err := p.Tree.Stat(root, projectPinPath); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return &release.Refusal{
		Msg:  fmt.Sprintf("%s is there and %s is gone", projectLockPath, projectPinPath),
		Hint: "bring back " + projectPinPath + ", from the last commit that holds it", Advice: true,
	}
}

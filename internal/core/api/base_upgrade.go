package coreapi

// gragas plan and gragas upgrade in a rulebook's folder (S64): moving the
// base a rulebook names to a newer release. Only the direct base is fetched,
// its release and the new one, each held to its fingerprint; a yes writes
// base.version, base.fingerprint and a history line, whose field is
// base-version, and nothing else.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
	"github.com/birdtable/gragas/internal/port"
)

// BaseUpgradeKind is the history line of a moved base.
const BaseUpgradeKind = "upgrade"

// The titles of the sections of a base's plan.
const (
	baseMoveRules   = "rules of the base"
	baseMoveOwn     = "your lines on them"
	baseMoveOpen    = "to take out before the move"
	baseMoveNotices = "read before a yes"
)

// BaseUpgradeAsk is what a move of a rulebook's base is asked.
type BaseUpgradeAsk struct {
	Root model.Root
	// Version is the release given, "" for the newest the source lists and
	// does not withdraw, and ContentHash the fingerprint the person gave for
	// it, "" for none.
	Version, ContentHash string
	// Look is gragas plan: nothing is applied, so no fingerprint is asked.
	Look bool
	// Typed is how the command is typed where the folder needs the subject
	// said, else empty.
	Typed string
	// NamesFile and State are the names list and the state file kept beside
	// the rulebook, "" for none.
	NamesFile, State string
	Releases         Releases
}

// baseReading is one reading of a rulebook for a move of its base.
type baseReading struct {
	file, history string
	name          string
	was           []byte
	next          []byte
	from, to      string
	hash          string
	sections      []model.Section
	open          []string
}

// BaseUpgrade is the change that moves the base of the rulebook at
// ask.Root. A rulebook with no base, and one whose base is the newest its
// source lists, is ErrNothingToUpgrade.
func BaseUpgrade(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua BaseUpgradeAsk) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	names, _, err := readBookNames(p.Owned, ua.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	first, err := readBaseMove(ctx, p, ua, names)
	if r, stopped, err := upgradeEnding(err); stopped || err != nil {
		return nil, r, err
	}
	// the release the plan is of is the one the yes takes, so a newer one
	// listed meanwhile does not move under it
	ua.Version = first.to
	cur := first
	var ch *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file, first.history},
		Plan: func(ctx context.Context) (model.Plan, error) {
			made, err := readBaseMove(ctx, p, ua, names)
			if err != nil {
				return model.Plan{}, upgradePlanError(err)
			}
			cur = made
			if ch.applying && len(made.open) > 0 {
				way := wayOn{hint: "edit " + made.file + ", then run " + ua.typed() + " again", advice: true}
				return model.Plan{}, &apply.RefusedError{Reason: "the base cannot move while a line of the rulebook does not fit the new release", Hint: way.hint, Advice: way.advice}
			}
			return made.plan(ask.Command, who, p.Clock.Now().Unix()), nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			return []model.Target{{Path: cur.file, Before: model.Digest(digest.Prefixed(cur.was)), Data: cur.next}}, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			e := format.Entry{
				Kind: BaseUpgradeKind, Entity: "rulebook:" + cur.name,
				After: model.Lifecycle{Status: model.Active},
				Changed: []model.FieldChange{
					{Field: "base-version", Before: model.Digest(digest.Prefixed([]byte(cur.from))), After: model.Digest(digest.Prefixed([]byte(cur.to)))},
				},
			}
			return format.YesRecord(p.Tree, p.Schema, ua.Root, cur.history, e)(y)
		},
	}
	ch = NewChange(p, ua.Root, spec)
	ch.unanswered = func() (string, wayOn) {
		if len(cur.open) == 0 {
			return "", wayOn{}
		}
		return "the base cannot move while these lines stand", advise("change each line as it is said there, or take it out of " + cur.file + ", then run " + ua.typed() + " again")
	}
	// no --apply: a plan vouches for no fingerprint, and upgrade says it
	ch.nextLine = func() string { return ua.typed() + " --to " + cur.to }
	return ch, nil, nil
}

func (r baseReading) plan(command, who string, at int64) model.Plan {
	entity := "rulebook:" + r.name
	return model.Plan{
		Command: command,
		Delta: model.Delta{Changes: []model.Change{
			{Entity: entity, Field: "base.version", Before: r.from, After: r.to},
			{Entity: entity, Field: "base.fingerprint", After: r.hash},
		}},
		Sections: r.sections,
		Yes:      &model.Yes{Who: who, At: at, Command: command},
	}
}

func readBaseMove(ctx context.Context, p port.Ports, ua BaseUpgradeAsk, names *format.Names) (baseReading, error) {
	var none baseReading
	say := func(text string) string { return upgradeWord(names, text) }
	row, err := readBaseRow(p, ua.Root, say)
	if err != nil {
		return none, err
	}
	at, file, data, lines := row.at, row.file, row.data, row.lines
	pin, _ := basePin(model.Book{Identity: model.RulebookIdentity{Base: row.base}}, say)
	source := pin.want().Source

	rs := ua.Releases
	rs.Fetch, rs.Again = true, ua.typed()
	ua.Releases = rs
	old, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return none, baseMoveUnread(ctx, err, pin, "set "+pin.field+" to the fingerprint of release "+pin.version+" of the base")
	}

	list, err := baseMoveList(ctx, p, ua, source)
	if err != nil {
		return none, err
	}
	to, err := baseTarget(ctx, p, ua.Version, pin, list, say)
	if err != nil {
		return none, err
	}

	next, got, err := readNewBase(ctx, p, pin, to, ua, say)
	if err != nil {
		return none, err
	}

	move := project.PlanBaseMove(file, lines, old.whole.Unshown().Rules, got.whole.Unshown().Rules, to, say)
	clashes, err := ownClashes(p, ua.Root, at, got.whole.Unshown().Rules, to, say)
	if err != nil {
		return none, err
	}
	move.Open = append(move.Open, clashes...)
	held, err := linesHeldToBase(ctx, baseLocked{plugins: p.Plugins, root: ua.Root, file: file, lines: lines, name: pin.rulebook, base: got.whole.Unshown()})
	if err != nil {
		// a line that already keeps the move from being made may be one that
		// can't be judged: it is judged once that is gone
		if len(move.Open) == 0 {
			again := ua.typed()
			if ua.Look {
				again = ua.planTyped()
			}
			return none, refusedUpgrade(advise("mend what the error names, then run "+again+" again"), "the lines of %s could not be held to release %s of the base: %s", file, say(to), say(err.Error()))
		}
		move.Open = append(move.Open, "the locks and required fields of release "+say(to)+" of the base were not judged: "+say(err.Error())+": the next run judges them")
	}
	for _, f := range held {
		move.Open = append(move.Open, say(lineOf(f.File, f.Line)+": "+f.Msg))
	}
	sections := baseMoveSections(move, layerMoves(old.whole.Unshown().Identity.Bases, got.whole.Unshown().Identity.Bases, say), list, []string{to, pin.version}, say)

	out := baseReading{file: file, history: path.Join(at.dir, format.HistoryFile), name: row.name,
		was: data, from: pin.version, to: to, hash: next.hash, sections: sections, open: move.Open}
	out.next, err = movedBase(p, file, data, to, next.hash)
	if err != nil {
		return none, refusedUpgrade(advise("write the new release into "+file+" by hand"), "%s could not be edited: %v", file, err)
	}
	return out, nil
}

// FindBaseBook is the folder a move of a rulebook's base is made from: here,
// where a rulebook that can name a base is found as a move finds it, else the
// nearest folder above that holds a rulebook.json, up to the repository's root.
// The bool is false where there is none; a rulebook of the old form names no
// base.
func FindBaseBook(tree port.Tree, here model.Root) (model.Root, bool, error) {
	at, err := findBook(tree, here)
	switch {
	case err == nil:
		return here, at.tables, nil
	case errors.Is(err, ErrOldForm):
		return here, false, nil
	case !errors.Is(err, format.ErrNoBook):
		return here, false, err
	}
	book, err := tree.Locate(string(here), format.RulebookFile)
	if errors.Is(err, fs.ErrNotExist) {
		return here, false, nil
	} else if err != nil {
		return here, false, fmt.Errorf("locate %s: %w", format.RulebookFile, err)
	}
	top, err := tree.Locate(string(here), ".git")
	if errors.Is(err, fs.ErrNotExist) {
		return book, true, nil
	} else if err != nil {
		return here, false, fmt.Errorf("locate .git: %w", err)
	}
	if book != top && !strings.HasPrefix(string(book), string(top)+"/") {
		return here, false, nil
	}
	return book, true, nil
}

func (ua BaseUpgradeAsk) typed() string {
	if ua.Typed == "" {
		return "gragas upgrade"
	}
	return ua.Typed
}

// planTyped is how plan is typed where typed is how upgrade is.
func (ua BaseUpgradeAsk) planTyped() string {
	return strings.Replace(ua.typed(), "upgrade", "plan", 1)
}

// baseRow is what a move reads of rulebook.json: name is the rulebook's own,
// base the base it names.
type baseRow struct {
	at    bookAt
	file  string
	data  []byte
	name  string
	base  *model.Base
	lines project.BaseLines
}

// readBaseRow is the base row of the rulebook at root and its lines on it; a
// rulebook with no base has nothing to upgrade.
func readBaseRow(p port.Ports, root model.Root, say func(string) string) (baseRow, error) {
	var none baseRow
	at, err := findBook(p.Tree, root)
	if err != nil || !at.tables {
		return none, notReadyUpgrade(toType("gragas validate"), "the rulebook here could not be read")
	}
	file := path.Join(at.dir, format.RulebookFile)
	data, err := p.Tree.ReadWithin(root, file, contract.MaxDocument, port.SoleName)
	if err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s could not be read: %v", file, err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s is not JSON", file)
	}
	name, named, err := namedBase(p.FileNames, file, data)
	if err != nil {
		return none, notReadyUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	if named == nil {
		return none, &upToDate{said: func(func(string) string) string {
			return "this rulebook names no base: nothing to upgrade"
		}}
	}
	lines, err := project.ParseBaseLines(p.FileNames, file, data)
	if err != nil {
		return none, refusedUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	return baseRow{at: at, file: file, data: data, name: name, base: named, lines: lines}, nil
}

// baseTarget is the release a move goes to: given, else the newest the base's
// source lists that is not withdrawn. One that is not after pin's ends the run.
func baseTarget(ctx context.Context, p port.Ports, given string, pin pinned, list release.Withdrawn, say func(string) string) (string, error) {
	source := pin.want().Source
	to := given
	if to == "" {
		versions, _, err := p.Medium.Versions(ctx, source)
		if err != nil {
			return "", notReadyUpgrade(advise("run again once the source can be reached"), "the releases of the base %s could not be listed: %v", say(pin.rulebook), err)
		}
		to = model.Newest(slices.DeleteFunc(versions, func(v string) bool {
			_, out := release.Listed(list, v)
			return out
		}))
		if to == "" || model.CompareVersions(to, pin.version) <= 0 {
			return "", &upToDate{said: func(func(string) string) string {
				msg := "the base " + say(pin.rulebook) + " is at release " + say(pin.version) + ", and its source lists none newer that is not withdrawn: nothing to upgrade"
				if e, out := release.Listed(list, pin.version); out {
					msg += "; release " + say(pin.version) + " is withdrawn, " + release.Shown(say(e.Reason))
				}
				return msg
			}}
		}
	}
	switch {
	case !versionText(to):
		return "", refusedUpgrade(advise("give a release as --to 1.2.0"), "%s is not a release", say(to))
	case to == pin.version:
		return "", &upToDate{said: func(func(string) string) string {
			return "the base is at release " + say(to) + " already: nothing to upgrade"
		}}
	case model.CompareVersions(to, pin.version) < 0:
		return "", refusedUpgrade(advise("give a release after "+pin.version), "release %s is older than %s, the release the rulebook stands on", say(to), say(pin.version))
	}

	return to, nil
}

// readNewBase is release to of pin's base, held to the fingerprint given. With
// none given, plan reads it under the fingerprint it has, and upgrade is refused
// with that fingerprint.
func readNewBase(ctx context.Context, p port.Ports, pin pinned, to string, ua BaseUpgradeAsk, say func(string) string) (pinned, pinnedRelease, error) {
	next := pin
	next.version, next.hash = to, ua.ContentHash
	rs := ua.Releases
	if next.hash == "" {
		want := next.want()
		want.NeedHash = false
		fetched, err := release.Fetch(ctx, port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, rs.Cache, want, nil)
		if err != nil {
			return next, pinnedRelease{}, baseMoveUnread(ctx, next.unread(err, rs.Again), next, readAgain(next.version))
		}
		if !ua.Look {
			return next, pinnedRelease{}, refusedUpgrade(toType(ua.typed()+" --to "+to+" --content-hash "+fetched.Hash),
				"release %s of the base %s has %s: give it with --content-hash once you know it is the release meant; %s shows what it brings", say(to), say(pin.rulebook), fetched.Hash, ua.planTyped())
		}
		next.hash = fetched.Hash
	}
	got, err := readPinned(ctx, p, rs, next)
	if err != nil {
		return next, got, baseMoveUnread(ctx, err, next, "give --content-hash the fingerprint the base's maintainer gives for release "+to)
	}
	return next, got, nil
}

// ownClashes are the rulebook's own rules under an id that a rule of release to
// of the base, rules, has or had: the release over it would be refused.
func ownClashes(p port.Ports, root model.Root, at bookAt, rules []model.Rule, to string, say func(string) string) ([]string, error) {
	paths, err := format.BookFiles(p.Tree, root, at.dir)
	if err != nil {
		return nil, notReadyUpgrade(toType("gragas validate"), "the rulebook's files could not be listed: %v", err)
	}
	files, err := bookData(p.Tree, root, at.dir, paths)
	if err != nil {
		return nil, notReadyUpgrade(toType("gragas validate"), "the rulebook's files could not be read: %v", err)
	}
	own, err := baseOwnLines(files)
	if err != nil {
		return nil, refusedUpgrade(toType("gragas validate"), "%s", say(err.Error()))
	}
	var out []string
	for _, r := range own {
		if ownOverBase([]model.Rule{r}, rules) != nil {
			out = append(out, "own rule "+say(string(r.ID))+": release "+say(to)+" of the base has a rule under that id: give the rulebook's own rule another id")
		}
	}
	return out, nil
}

// baseMoveSections are the plan's sections of move: first what is withdrawn of
// versions, then the rules and layers, the rulebook's lines and those to take out.
func baseMoveSections(move project.BaseMove, layers []string, list release.Withdrawn, versions []string, say func(string) string) []model.Section {
	var notices []string
	for _, v := range versions {
		if e, out := release.Listed(list, v); out {
			notices = append(notices, "release "+say(v)+" is withdrawn on "+say(e.Date)+": "+release.Shown(say(e.Reason)))
		}
	}
	var out []model.Section
	for _, s := range []model.Section{
		{Title: baseMoveNotices, Lines: notices},
		{Title: baseMoveRules, Lines: baseMoveLines(move.Rules, layers)},
		{Title: baseMoveOwn, Lines: move.Own},
		{Title: baseMoveOpen, Lines: move.Open},
	} {
		if s.Title == baseMoveRules || len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// baseMoveUnread is release pin names not read, as a move ends on it: refused
// where the release is refused, not ready otherwise. fingerprint is the way out
// where the fingerprint is what is wrong or missing, and only there is it said.
func baseMoveUnread(ctx context.Context, err error, pin pinned, fingerprint string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	hint := readAgain(pin.version)
	r, refused := errors.AsType[*release.Refused](err)
	if refused {
		switch r.Cause {
		case release.HashEmpty, release.HashForm, release.HashMismatch:
			hint = fingerprint
		default:
			hint = wayOut(err, pin, "pin another release of "+pin.rulebook+", or ask its maintainer")
		}
	}
	if RefusedRelease(err) {
		return refusedOver(err, advise(hint), "%s", err.Error())
	}
	return notReadyUpgrade(advise(hint), "%s", err.Error())
}

// readAgain is the way on where only a later read of release version helps.
func readAgain(version string) string {
	return "run again once release " + version + " of the base can be read"
}

// baseMoveList is the withdrawn list of the base's source, read live and held to
// what the state file last kept of it. It writes nothing.
func baseMoveList(ctx context.Context, p port.Ports, ua BaseUpgradeAsk, source string) (release.Withdrawn, error) {
	var held model.ProjectState
	if ua.State != "" {
		var err error
		if held, _, err = heldState(p.Tree, ua.Root, ua.State); err != nil {
			return release.Withdrawn{}, err
		}
	}
	read, err := release.ReadWithdrawn(ctx, p.Medium, source, held.List(source))
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return release.Withdrawn{}, refusedOver(refused, advise("ask the base's maintainer to mend "+release.WithdrawnPath), "the withdrawn list of the base is refused: %s", refused.Msg)
	}
	if err != nil || read.Cached {
		return release.Withdrawn{}, notReadyUpgrade(advise("run again once the source can be reached"), "what the base's source withdraws today could not be read")
	}
	return read.List, nil
}

// layerMoves are the layers below the base that another release of it stands
// on, by the rows each release holds.
func layerMoves(old, now []model.Base, say func(string) string) []string {
	var out []string
	at := func(rows []model.Base, name string) (string, bool) {
		i := slices.IndexFunc(rows, func(b model.Base) bool { return b.Name == name })
		if i < 0 {
			return "", false
		}
		return rows[i].Version, true
	}
	for _, b := range now {
		was, ok := at(old, b.Name)
		switch {
		case !ok:
			out = append(out, "layer "+say(b.Name)+": added at "+say(b.Version))
		case was != b.Version:
			out = append(out, "layer "+say(b.Name)+": "+say(was)+" to "+say(b.Version))
		}
	}
	for _, b := range old {
		if _, ok := at(now, b.Name); !ok {
			out = append(out, "layer "+say(b.Name)+": gone")
		}
	}
	return out
}

func baseMoveLines(rules, layers []string) []string {
	out := append(slices.Clone(layers), rules...)
	if len(out) == 0 {
		return []string{"no rule changes"}
	}
	return out
}

// movedBase is data, the rulebook.json at file, with the base at version and
// hash, every other byte as it was.
func movedBase(p port.Ports, file string, data []byte, version, hash string) ([]byte, error) {
	judge := func(text []byte) error {
		if _, err := project.ParseBaseLines(p.FileNames, file, text); err != nil {
			return fmt.Errorf("read the lines on the base: %w", err)
		}
		return nil
	}
	out := data
	for _, m := range []struct{ name, value string }{{"version", version}, {"fingerprint", hash}} {
		value, err := json.Marshal(m.value)
		if err != nil {
			return nil, fmt.Errorf("write base.%s: %w", m.name, err)
		}
		if out, err = pinedit.Set(out, "/base", m.name, value, judge); err != nil {
			return nil, fmt.Errorf("write base.%s: %w", m.name, err)
		}
	}
	if !strings.Contains(string(out), hash) {
		return nil, errors.New("the new fingerprint did not reach the file")
	}
	return out, nil
}

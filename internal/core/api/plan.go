package coreapi

// gragas plan: what a new version, or an edit of the pin, would change. It is
// the plan upgrade or preset builds, with the rules that differ under their
// headings first, and it is never applied.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// planHeld is what the headings of a plan take of one reading of a project: the
// project, the books of the release it leaves and of the one it goes to, and its
// own lines that count.
type planHeld struct {
	l        project.Loaded
	was, now model.Book
	own      []project.PlanOwn
}

// planSide is one side of a plan: the book of a release, and the project with
// the pin that takes from it.
type planSide struct {
	book model.Book
	l    project.Loaded
}

// planSideOf is the side of l with pin for its own.
func planSideOf(book model.Book, l project.Loaded, pin model.Pin) planSide {
	l.Pin = pin
	return planSide{book, l.WithPackages(l.Packages)}
}

// planner makes the headings of a plan from each reading it is given.
type planner struct {
	p    port.Ports
	ask  ProjectAsk
	mask func(string) string
	date string

	delta    model.Delta
	sections []model.Section
	// unproven are the rules whose examples the plan puts in.
	unproven []string
	// unread is why the last reading could not be told, nil where it was.
	unread error
	// to is the release a move goes to, "" for an edit.
	to string
}

// ProjectPlan is what a new version, or an edit of the pin, would change. The
// version is the one ua names, or the one the pin names beside the lock's.
// Without either, or where the lock holds it already, the pin's file is held
// against the pin committed at HEAD, on the release the lock names. A move is
// refused and not ready as Upgrade is, and an edit as PresetProject is; an edit
// with no committed pin to compare with is not ready.
func ProjectPlan(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua UpgradeAsk) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, ua.Project.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	l, err := loadPin(p, ua.Project.NamesFile, ua.Start, ua.PinFile)
	if err != nil {
		return presetRefused(presetStop(projectNotReady(err)))
	}
	rec, err := projectRecords(p, ua.Project.NamesFile, l, ua.Project.Files)
	if err != nil {
		return presetRefused(presetStop(projectNotReady(err)))
	}
	pl := &planner{p: p, ask: ua.Project, mask: mask, date: p.Clock.Now().UTC().Format(time.DateOnly)}
	atLock := entryAtLock(l, rec, ua.Rulebook)
	if ua.Version != "" || !atLock {
		ua.seen = func(all upgradingAll) { pl.moved(ctx, all) }
		ch, refused, err := Upgrade(ctx, p, ask, ua)
		if !atLock || !errors.Is(err, ErrNothingToUpgrade) {
			return pl.headed(ch), refused, err
		}
	}
	return pl.edit(ctx, ask, ua, l)
}

// entryAtLock says that the rulebook named stands at the version its row of the
// lock holds, and every one the pin lists where name is "". A name the pin does
// not list is at no version, so that the move answers it.
func entryAtLock(l project.Loaded, rec project.Records, name string) bool {
	l.Records = rec
	found := false
	for i, e := range l.Pin.Entries() {
		if name != "" && e.Rulebook != name {
			continue
		}
		found = true
		v := l.Of(i)
		at, _, locked := lockedAt(v.Records.Lock)
		if !locked || v.Pin.Version == "" || v.Pin.Version != at {
			return false
		}
	}
	return found
}

// edit is the plan of an edit of the pin of l.
func (pl *planner) edit(ctx context.Context, ask model.ChangeAsk, ua UpgradeAsk, l project.Loaded) (*Change, *model.Refusal, error) {
	committed, err := pl.committed(ctx, l.Root, l.PinPath)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if err != nil {
		return presetRefused(presetStop(&model.PresetStop{Word: model.NotReady, Why: "there is no committed pin to compare with: " + Reason(err),
			Next: "commit " + saidBy("/", l.PinPath, pl.mask) + ", or name a release with gragas plan --to", Advice: true, Cause: err}))
	}
	compared := func(say func(string) string) string {
		return "the pin's file as it is, with the pin committed at HEAD, on release " + say(l.Pin.Version)
	}
	at := PlacesAsk{Start: ua.Start, PinFile: ua.PinFile, Project: ua.Project}
	at.seen = func(r projectPlaces) {
		pl.add(ctx, "", planSideOf(r.book, r.l, committed), planSideOf(r.book, r.l, r.l.Pin), r.weaker.own.keep.own, compared)
	}
	ch, refused, err := projectPlacing(ctx, pl.p, ask, at)
	if ch != nil {
		ch.unchanged = func() string { return "nothing would change. Compared: " + compared(pl.mask) }
	}
	return pl.headed(ch), refused, err
}

// headed is ch, nil for none, with what pl made of its last reading before what
// its plan says.
func (pl *planner) headed(ch *Change) *Change {
	if ch == nil {
		return nil
	}
	built := ch.spec.Plan
	ch.spec.Plan = func(ctx context.Context) (model.Plan, error) {
		// a reading that finds nothing to do adds none, and the last one's are not its own
		pl.clear()
		out, err := built(ctx)
		if err == nil {
			err = pl.unread
		}
		if err != nil {
			return out, err
		}
		out.Delta.Changes = slices.Concat(out.Delta.Changes, pl.delta.Changes)
		out.Sections = slices.Concat(pl.sections, out.Sections, pl.next())
		return out, nil
	}
	ch.movesTo = func() string { return pl.to }
	return ch
}

// MovesTo is the release a plan of gragas plan moves the project to, "" for a
// plan of an edit of the pin and for any other change.
func (c *Change) MovesTo() string {
	if c.movesTo == nil {
		return ""
	}
	return c.movesTo()
}

// clear takes away what pl made of the reading before.
func (pl *planner) clear() {
	pl.delta, pl.sections, pl.unproven, pl.unread = model.Delta{}, nil, nil, nil
}

// moved makes the headings of each project a move takes along.
func (pl *planner) moved(ctx context.Context, all upgradingAll) {
	pl.clear()
	pl.to = all.each[0].in.To
	for _, u := range all.each {
		dir := ""
		if all.nests(u) {
			dir = u.folder
		}
		before, how := u.held.l.Pin, "the pin committed at HEAD before, and the pin's file as it is after"
		if committed, err := pl.committed(ctx, u.root, u.held.l.PinPath); err == nil {
			before = committed
		} else {
			how = "the pin's file as it is, since there is no committed pin to compare with"
		}
		pl.add(ctx, dir, planSideOf(u.held.was, u.held.l, before), planSideOf(u.held.now, u.held.l, u.held.l.Pin), u.held.own, func(say func(string) string) string {
			return "release " + say(u.in.From) + " with release " + say(u.in.To) + ", by " + how
		})
	}
}

// add adds what differs between was and now for the project in dir, "" for the
// one the plan is run in, after a line on what is compared.
func (pl *planner) add(ctx context.Context, dir string, was, now planSide, own []project.PlanOwn, compared project.Said) {
	before, err := pl.stand(was)
	after, errNow := pl.stand(now)
	if err = errors.Join(err, errNow); err != nil {
		pl.unread = fmt.Errorf("tell how the rules stand: %w", err)
		return
	}
	diff := release.Diff(rulesAlone(was.book.Rules), rulesAlone(now.book.Rules), nil).Rules
	for _, d := range diff {
		// a rule with a new id is one rule, not one dropped and one added
		if stood, ok := before[d.Was]; ok && d.Was != "" {
			delete(before, d.Was)
			before[d.ID] = stood
		}
	}
	in := project.PlanInput{Was: before, Now: after, Own: own, Say: pl.mask,
		Settings: settingsBetween(diff, was.book.Rules, now.book.Rules), Scopes: scopesBetween(diff, was.book.Rules, now.book.Rules)}
	byTags, err := pl.applies(ctx, &in, was, now, diff)
	if err != nil {
		pl.unread = fmt.Errorf("tell which rules apply: %w", err)
		return
	}
	pinLines, pinned := pinDiffers(was.l.Pin, now.l.Pin)
	delta, headings := project.RulePlan(in)
	delta.Changes = slices.Concat(pinned, delta.Changes)
	sections := slices.Concat(inBothForms(pl.mask, func(say func(string) string) []model.Section {
		said := func(lines ...project.Said) []string {
			var out []string
			for _, line := range lines {
				out = append(out, line(say))
			}
			return out
		}
		out := []model.Section{{Title: "Compared", Lines: said(append([]project.Said{compared}, byTags...)...)}}
		if len(pinLines) > 0 {
			out = append(out, model.Section{Title: "The pin", Lines: said(pinLines...)})
		}
		return out
	}), headings)
	if dir != "" {
		sections = sectionsIn(dir, sections, pl.mask)
		for i := range delta.Changes {
			delta.Changes[i].Entity += " in " + dir
		}
	}
	pl.unproven = append(pl.unproven, newExamples(was.l.Pin, now.l.Pin)...)
	pl.delta.Changes = append(pl.delta.Changes, delta.Changes...)
	pl.sections = append(pl.sections, sections...)
}

// newExamples are the rules a line of now gives examples that was does not:
// new ones, or ones in other files.
func newExamples(was, now model.Pin) []string {
	var out []string
	for _, k := range now.Changes {
		if k.Examples != nil && !slices.ContainsFunc(was.Changes, func(o model.PinChange) bool {
			return o.Rule == k.Rule && o.Examples != nil && *o.Examples == *k.Examples
		}) {
			out = append(out, k.Rule)
		}
	}
	return out
}

// next is what the plan ends on: the command that proves the examples it puts
// in, none where it puts in none.
func (pl *planner) next() []model.Section {
	if len(pl.unproven) == 0 {
		return nil
	}
	rules := slices.Compact(slices.Sorted(slices.Values(pl.unproven)))
	return inBothForms(pl.mask, func(say func(string) string) []model.Section {
		said := make([]string, len(rules))
		for i, r := range rules {
			said[i] = say(r)
		}
		return []model.Section{{Title: "Not proven yet", Lines: []string{
			"gragas verify proves this project's examples of " + strings.Join(said, ", ") + ": run it once this is applied"}}}
	})
}

// stand is how each rule of s stands to its pin, in the true words.
func (pl *planner) stand(s planSide) (map[model.RuleID]model.RuleStanding, error) {
	skips := project.LineSkips(project.TakeOf(s.l.Pin, s.book.Rules), s.l.Pin.Skips, s.book.Rules)
	from := holdsFrom{date: pl.date, mask: asIs}
	differences, err := pinDifferences(s.l, s.book, from)
	if err != nil {
		return nil, err
	}
	return project.Standings(s.book.Rules, s.l.Pin.Parts(), project.TakeOf(s.l.Pin, s.book.Rules),
		func(id model.RuleID) bool { return leftOutForGood(skips, id) },
		differences), nil
}

// committed is the pin at pinPath as HEAD has it.
func (pl *planner) committed(ctx context.Context, root model.Root, pinPath string) (model.Pin, error) {
	if pl.ask.OpenHistory == nil {
		return model.Pin{}, errors.New("this build reads no git history")
	}
	h, err := pl.ask.OpenHistory()
	if err != nil {
		return model.Pin{}, fmt.Errorf("open the git history: %w", err)
	}
	commit, err := h.Base(ctx, root, "HEAD", "HEAD")
	if err != nil {
		return model.Pin{}, fmt.Errorf("find HEAD: %w", err)
	}
	data, err := h.Blob(ctx, root, commit, pinPath)
	if err != nil {
		return model.Pin{}, fmt.Errorf("read the pin at HEAD: %w", err)
	}
	pin, err := project.ParsePin(pl.p.FileNames, pinPath, data)
	if err != nil {
		return model.Pin{}, fmt.Errorf("read the pin at HEAD: %w", err)
	}
	return pin, nil
}

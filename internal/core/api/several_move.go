package coreapi

// An upgrade or a switch of one rulebook of a pin that lists several (spec S39,
// S40). The rulebook that moves is read, chosen and held as the one rulebook of
// a project is (Loaded.Of), and the others at their lock; what the files are
// made from is the releases joined, and what names that rulebook, its entry of
// the pin and its row of the lock.

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// rulebookFlag is the flag a person names the rulebook that moves by.
const rulebookFlag = "--rulebook"

// severalMove is a move of one rulebook of several: the project as it stands,
// with the whole lock, and the entry that moves.
type severalMove struct {
	whole project.Loaded
	at    int
	// froms and tos are the releases of the entries, each at its lock, and in
	// tos the moved one's is the target.
	froms, tos []pinnedRelease
}

// movingEntry is the place in the pin of the rulebook a command moves: the one
// name gives, which over a pin of one may be left out. A stop names the pin's
// rulebooks.
func movingEntry(l project.Loaded, name string, said sayer) (int, error) {
	entries := l.Pin.Entries()
	names := rulebookNames(entries)
	switch {
	case name == "" && len(entries) == 1:
		return 0, nil
	case name == "":
		return 0, refusedUpgrade(advise("name the one that moves with "+rulebookFlag), "%s lists the rulebooks %s: one of them moves at a time, and the command names none", l.PinPath, names)
	}
	at := slices.IndexFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == name })
	if at < 0 {
		return 0, refusedUpgrade(advise("name one that it lists with "+rulebookFlag), "%s does not list the rulebook %s: it lists %s", l.PinPath, said.say(ShownWord(name)), names)
	}
	return at, nil
}

// left is the name the pin gives the entry that moves, before it moves.
func (s *severalMove) left() string { return s.whole.Pin.Entries()[s.at].Rulebook }

// view is the project as one of the entry that moves alone.
func (s *severalMove) view() project.Loaded { return s.whole.Of(s.at) }

// names are the rulebooks of the pin.
func (s *severalMove) names() []string {
	var names []string
	for _, e := range s.whole.Pin.Entries() {
		names = append(names, e.Rulebook)
	}
	return names
}

// locked is the release of the project's view v as its lock holds it, read by
// read, and a stop where the lock holds none of that rulebook.
func (s *severalMove) locked(ctx context.Context, r upgradeRead, v project.Loaded) (pinnedRelease, error) {
	lock := v.Records.Lock
	if len(lock.LockedBooks()) == 0 || lock.First().Release != v.Pin.Rulebook {
		return pinnedRelease{}, refusedUpgrade(toType(statusLine), "%s holds no release of %s, which %s lists: a move needs every rulebook locked", r.lockFile, v.Pin.Rulebook, v.PinPath)
	}
	r.l, r.lock = v, lock
	return r.locked(ctx)
}

// join is the releases left and arrived at, each joined: from is the moved
// entry's release at its lock and to its target, and every other entry's is at
// its lock for both.
func (s *severalMove) join(ctx context.Context, r upgradeRead, from, to pinnedRelease) (pinnedRelease, pinnedRelease, error) {
	for j := range s.whole.Pin.Entries() {
		if j == s.at {
			s.froms, s.tos = append(s.froms, from), append(s.tos, to)
			continue
		}
		got, err := s.locked(ctx, r, s.whole.Of(j))
		if err != nil {
			return from, to, err
		}
		s.froms, s.tos = append(s.froms, got), append(s.tos, got)
	}
	names := s.names()
	was, err := s.joined(r, names, s.froms, from)
	if err != nil {
		return from, to, err
	}
	// the target is named as the moved entry's once it moves
	names = slices.Clone(names)
	names[s.at] = to.pin.rulebook
	now, err := s.joined(r, names, s.tos, to)
	return was, now, err
}

// joined is releases under names as one, named by the moved entry's release
// moved. Two that do not agree are a stop.
func (s *severalMove) joined(r upgradeRead, names []string, releases []pinnedRelease, moved pinnedRelease) (pinnedRelease, error) {
	out, err := joinedRelease(r.p.Tree, names, releases)
	if err != nil {
		return pinnedRelease{}, notReadyUpgrade(advise("move to a release that agrees with the other rulebooks of "+s.whole.PinPath), "%s", r.said.say(err.Error()))
	}
	out.pin, out.source = moved.pin, moved.source
	return out, nil
}

// whole is the project the files are made for: the pin as it stands, and the
// lock whole with the moved rulebook's package at place.
func (s *severalMove) project(lock *model.LockRecord, release, place string) (project.Loaded, *model.LockRecord) {
	l := s.whole
	of := *lock
	of.Rulebooks = slices.Clone(of.Rulebooks)
	if i := s.row(of); i >= 0 {
		of.Rulebooks[i].Package = place
		if release != "" {
			// a switch: the row is the target's from here
			of.Rulebooks[i].Release = release
		}
	}
	l.Records.Lock = &of
	return l, &of
}

// row is the place in lock of the moved entry's release, -1 for none.
func (s *severalMove) row(lock model.LockRecord) int {
	if s.at == 0 {
		return min(0, len(lock.Rulebooks)-1)
	}
	name := s.whole.Pin.Entries()[s.at].Rulebook
	return slices.IndexFunc(lock.Rulebooks, func(r model.LockRulebook) bool { return r.Release == name })
}

// withRow is the whole lock with the moved entry's row as next has it, and what
// next says of the whole project.
func (s *severalMove) withRow(next model.LockRecord) model.LockRecord {
	was := *s.whole.Records.Lock
	row := next.First()
	at := s.row(was)
	next.Rulebooks = slices.Clone(was.Rulebooks)
	next.Rulebooks[at] = row
	return next
}

// pinWith is pin with the entry at naming the rulebook, the source, the version
// and the publishers e gives.
func pinWith(pin model.Pin, at int, e model.PinEntry) model.Pin {
	if at == 0 {
		pin.Rulebook, pin.Source, pin.Version, pin.Publishers = e.Rulebook, e.Source, e.Version, e.Publishers
		return pin
	}
	pin.More = slices.Clone(pin.More)
	m := &pin.More[at-1]
	m.Rulebook, m.Source, m.Version, m.Publishers = e.Rulebook, e.Source, e.Version, e.Publishers
	return pin
}

// packagePins are the pins of l's packages, whose level lines name rules and
// rulebooks too, as a build reads them under book.
func packagePins(ctx context.Context, r upgradeRead, l project.Loaded, book model.Book) ([]project.PackagePin, error) {
	repo, err := r.p.Tree.FS(l.Root)
	if err != nil {
		return nil, projectNotReady(err)
	}
	_, _, nested, err := projectUnits(ctx, r.p, repo, l, r.ask, project.ImplicationsOf(book.Vocabulary))
	if err != nil {
		return nil, projectNotReady(err)
	}
	return nested.Pins, nil
}

// leftBookStop refuses a switch from the rulebook left to came while a line of
// level in a pin of l is for the one left, which would then name no rulebook.
func leftBookStop(r upgradeRead, l project.Loaded, left, came string) error {
	pins := []project.PackagePin{{Path: l.PinPath, Pin: l.Pin}}
	for _, p := range append(pins, l.Packages...) {
		for _, k := range p.Pin.Levels {
			if k.For == model.LevelForBook+left {
				return refusedUpgrade(advise("take the line out, run "+r.command()+" again, and write it for "+model.LevelForBook+came+" if you want it for the rulebook that arrives"),
					"%s line %d: the level is for %s, and the switch leaves that rulebook", p.Path, k.Line, k.For)
			}
		}
	}
	return nil
}

// rankedSwitchStop refuses a switch of one of several rulebooks to came while
// the pin it would write ranks the one left, in prefer or in the over of a
// line. It gives the pin with the order the command gave, nil where it gave
// none.
func rankedSwitchStop(r upgradeRead, came string) (*commandAnswers, error) {
	s := r.several
	left := s.whole.Pin.Entries()[s.at].Rulebook
	pin := pinWith(s.whole.Pin, s.at, r.moved())
	var answered *commandAnswers
	if b := r.ask.Books; b != nil && len(b.Prefer) > 0 {
		var err error
		if pin, err = preferred(pin, b.Prefer); err != nil {
			return nil, err
		}
		// no line is answered here: the order alone is given again
		answered = &commandAnswers{pin: pin, over: pin.Changes}
	}
	if came == left {
		return answered, nil
	}
	if slices.Contains(pin.Prefer, left) {
		return nil, refusedUpgrade(advise("take "+left+" out of prefer, or give the order again with --prefer, and run "+r.command()+" again"),
			"%s: prefer names %s, and the switch leaves that rulebook", s.whole.PinPath, left)
	}
	for _, k := range pin.Changes {
		if slices.ContainsFunc(k.Over, func(o model.PinOver) bool { return o.Book == left }) {
			return nil, refusedUpgrade(advise("take the line out, run "+r.command()+" again, and answer it again for the rulebooks the pin lists then"),
				"%s line %d: the line's over names %s, and the switch leaves that rulebook", s.whole.PinPath, k.Line, left)
		}
	}
	return answered, nil
}

// readPackages reads the packages' pins of the project of several.
func (s *severalMove) readPackages(ctx context.Context, r upgradeRead, book model.Book) (err error) {
	s.whole.Packages, err = packagePins(ctx, r, s.whole, book)
	return err
}

// namingLines are the lines of the pins of l that name a rule, after giving the
// id each skip and line of change of the project's pin is
// re-keyed to.
func namingLines(l project.Loaded, after map[string]string) []project.NamingLine {
	lines := project.NamingLines(l.PinPath, l.Pin, l.Packages)
	for i := range lines {
		if lines[i].What != "level" && lines[i].File == l.PinPath {
			lines[i].After = after[lines[i].Name]
		}
	}
	return lines
}

// takeStop refuses a move after which a line of take, of the pin of the
// rulebook moved as view has it or of a package's, would take no more a rule
// that it takes now, as where a base goes back and the line names the rule by
// the id the later base gave it.
func takeStop(ctx context.Context, r upgradeRead, view project.Loaded, at int, got upgradeGot) error {
	moved := view.Pin.Rulebook
	packages, err := packagePins(ctx, r, r.l, got.to.book())
	if err != nil {
		return err
	}
	old, now := ofBook(got.from.book().Rules, moved), ofBook(got.to.book().Rules, moved)
	same := sameAcross(got.from, got.to)
	follow := project.FollowSame(project.FollowUpgrade(moved, old, now, same), old, now, same)
	line, rule, instead, untaken := project.Untaken(old, now, follow, moved, project.TakeLines(view.PinPath, view.Pin.Take, packages, moved, at == 0))
	if !untaken {
		return nil
	}
	way := "take the line out, run " + r.command() + " again, and write it again for the rules you mean"
	if instead != "" {
		way = "name " + r.said.say(line.Book+instead) + " in the line, and run " + r.command() + " again"
	}
	return refusedUpgrade(advise(way), "%s line %d: the take of %s takes %s, and after the move of %s it would take that rule no more",
		line.File, line.Line, r.said.say(line.Book+line.Name), project.SaidRules([]project.BookRule{rule}), moved)
}

// reboundStop refuses a move after which a line of a pin would name other rules
// than it names now.
func reboundStop(r upgradeRead, moved string, lines []project.NamingLine, from, to pinnedRelease, follow project.Follow) error {
	line, before, now, rebound := project.Rebound(from.book().Rules, to.book().Rules, follow, sameAcross(from, to), lines)
	if !rebound {
		return nil
	}
	rules := func(of []project.BookRule) string {
		if len(of) == 0 {
			return "no rule"
		}
		return project.SaidRules(of)
	}
	name := r.said.say(line.Name)
	return refusedUpgrade(advise("take the line out, run "+r.command()+" again, and write it again for the rules you mean"),
		"%s line %d: the %s of %s names %s, and after the move of %s it would name %s: a move never changes what a line names", line.File, line.Line, line.What, name, rules(before), moved, rules(now))
}

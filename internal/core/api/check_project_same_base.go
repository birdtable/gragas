package coreapi

// What check reads of the merge base by the pairs of the pin (spec S28). A line
// or a record there is read by the merge base's own pairs, so that a pair taken
// out with its line hides nothing. A pair the merge base had not does not move
// what that base holds onto a rule it already held, so what it brings is said.

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pairedID is the number pairs give id, or id.
func pairedID(pairs []model.PinPair, id string) string {
	for _, pair := range pairs {
		if pair.Old == id {
			id = pair.New
		}
	}
	return id
}

// idsAtBase reads an id written at the merge base, whose pin had the pairs
// then: as current has it, and the ids of kept as they are.
func idsAtBase(then []model.PinPair, current func(string) string, kept map[string]bool) func(string) string {
	return func(id string) string {
		if kept[id] {
			return id
		}
		return current(pairedID(then, id))
	}
}

// pairsAtBase are the pairs of the project's pin at the merge base, none where
// that pin is not read.
func pairsAtBase(ctx context.Context, l project.Loaded, ask ProjectAsk, names port.FileNames) []model.PinPair {
	c := placedCheck{l: l, ask: ask}
	pin, err := c.pinAtBase(ctx, names)
	if err != nil {
		return nil
	}
	return pin.Same
}

// recordIDs reads the merge base's record. brought are the rules that a pair new
// since the merge base gives an old number's records to, though the merge base
// held the rule already: the old number stays as it is there.
func (c *placedCheck) recordIDs(ctx context.Context) (current func(string) string, brought []string) {
	then, err := c.pinAtBase(ctx, c.ports.FileNames)
	kept := map[string]bool{}
	for _, pair := range c.l.Pin.Same {
		if !slices.Contains(then.Same, pair) && (err != nil || c.heldAtBase(ctx, then, pair)) {
			kept[pair.Old] = true
			brought = append(brought, pair.New)
		}
	}
	return idsAtBase(then.Same, project.CurrentIDs(c.in.book.Rules), kept), brought
}

// heldAtBase is whether the merge base, whose pin is then, held the new rule of
// pair in the project or in a package of it: its release had the rule, no own
// rule there took its place, and a pin there followed it. Each line there is
// asked of the rule without the pair's old number among its former ones. What is
// not read there counts as held.
func (c *placedCheck) heldAtBase(ctx context.Context, then model.Pin, pair model.PinPair) bool {
	h, base, why := mergeBase(ctx, c.l, c.ask)
	if why != "" {
		return true
	}
	book, of, err := c.ruleAtBase(ctx, pair)
	if err != nil {
		return true
	}
	own, err := c.ownAtBase(ctx, h, base, then)
	if err != nil {
		return true
	}
	of = slices.DeleteFunc(of, func(r model.Rule) bool {
		_, replaced := withOwn(model.Book{Rules: []model.Rule{r}}, own)
		return len(replaced) > 0
	})
	if len(of) == 0 {
		return false
	}
	units, err := c.unitsAtBase(ctx, h, base, then, book)
	if err != nil {
		return true
	}
	followed := followedBy(units)
	// A package may hold a rule that the project as a whole is exempt from, as
	// it need not have what its parts and kinds imply, so exempt counts as held.
	return slices.ContainsFunc(of, func(r model.Rule) bool {
		return followed(r) || slices.ContainsFunc(units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.Exempt })
	})
}

// ruleAtBase is the release the merge base held, and the rule pair.New as it
// has it, none where it lacks it. In both the rule is without pair.Old among its
// former numbers. Where the lock did not move, or the merge base's is not read,
// the release is today's.
func (c *placedCheck) ruleAtBase(ctx context.Context, pair model.PinPair) (model.Book, []model.Rule, error) {
	book := c.in.book
	i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return string(r.ID) == pair.New })
	if i < 0 {
		return book, nil, nil
	}
	now := book.Rules[i]
	data, why, _, linked := fileAtBase(ctx, c.l, path.Join(c.l.Folder, project.LockPath), c.ask)
	// a lock that holds no release is a lock too
	lock := c.l.Records.Lock
	if why == "" && linked == "" && data != nil && (lock.ReleaseVersion() != "" || lock.NoRelease()) {
		was, err := project.ReadLockRecord(project.LockPath, data)
		if err == nil && lockMoved(was, *lock) {
			at, err := c.atBase(ctx, c.ports.FileNames, was)
			if err != nil {
				return model.Book{}, nil, err
			}
			from, err := heldAtLock(ctx, c.ports, at, c.ask)
			if err != nil {
				return model.Book{}, nil, err
			}
			book = from.book()
		}
	}
	book.Rules = slices.Clone(book.Rules)
	var of []model.Rule
	for i, r := range book.Rules {
		if r.ID != now.ID && (string(r.ID) == pair.Old || !slices.Contains(now.Aliases, r.ID)) {
			continue
		}
		book.Rules[i].Aliases = slices.DeleteFunc(slices.Clone(r.Aliases), func(a model.RuleID) bool { return string(a) == pair.Old })
		of = append(of, book.Rules[i])
	}
	return book, of, nil
}

// ownAtBase are the own rules of the merge base, none where its pin then names
// no folder of them: read from its commit, and each rule one replaces named by
// the pairs of then.
func (c *placedCheck) ownAtBase(ctx context.Context, h port.History, base string, then model.Pin) (model.Book, error) {
	if then.Own == "" {
		return model.Book{}, nil
	}
	at, err := newRevTree(ctx, c.ports.Tree, h, c.l.Root, base, false)
	if err != nil {
		return model.Book{}, err
	}
	p := c.ports
	p.Tree = newRevFolders(at)
	l, err := project.OpenOwn(p.Tree, project.Loaded{Root: c.l.Root, Folder: c.l.Folder, PinPath: c.l.PinPath, Pin: then})
	if err != nil {
		return model.Book{}, fmt.Errorf("own rules at the merge base: %w", err)
	}
	own, err := loadOwnBook(ctx, p, l, c.ask.NamesFile)
	if err != nil {
		return model.Book{}, err
	}
	for _, r := range own.Rules {
		if r.Replaces != nil {
			r.Replaces.Rule = model.RuleID(pairedID(then.Same, string(r.Replaces.Rule)))
		}
	}
	return own, nil
}

// unitsAtBase is the project as the merge base had it, under the lines of take
// and skip of its pin and of its packages' pins there. The packages are not
// units of their own.
func (c *placedCheck) unitsAtBase(ctx context.Context, h port.History, base string, then model.Pin, book model.Book) ([]unit, error) {
	packages, err := packagePinsAt(ctx, c.ports, h, c.l, base)
	if err != nil {
		return nil, err
	}
	whole := project.Loaded{Pin: then}.WithPackages(packages).Pin
	take, skips := slices.Clone(project.TakeOf(whole, book.Rules)), slices.Clone(whole.Skips)
	for i := range take {
		take[i].Rule = pairedID(then.Same, take[i].Rule)
	}
	for i := range skips {
		skips[i].Rule = pairedID(then.Same, skips[i].Rule)
	}
	scope := project.ScopeFrom(then.Tags).Implying(project.ImplicationsOf(book.Vocabulary))
	return []unit{{scope: scope.Under(c.l.Folder, take, skips, dateOf(c.ask.Today))}}, nil
}

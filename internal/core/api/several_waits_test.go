package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// limitedBook binds the book's rules 2 and 3 to a limit of the stand-in tool.
func limitedBook(b *model.Book) {
	b.Rules = slices.Clone(b.Rules)
	for _, i := range []int{2, 3} {
		b.Rules[i].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "max-" + string(b.Rules[i].ID), Value: int64(10), Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
	}
}

// ownKey binds the rule that the second rulebook has of its own to a key only
// it sets.
func ownKey(b *model.Book) {
	b.Rules[1].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "max-own", Value: int64(10), Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
}

// boundSeveral is a project of the two rulebooks with a placed tool's file, so
// that a move reads settings and writes the rows that wait.
func boundSeveral(t *testing.T, more ...func(int, map[string]string)) severalProject {
	t.Helper()
	var trees []map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, _ map[string]string) map[string]string {
		book := followedBook(t)
		if i == 1 {
			book = secondBook(t)
		}
		limitedBook(&book)
		if i == 1 {
			ownKey(&book)
		}
		tree, _ := parentRelease(bookText(t, book))
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
		for _, dress := range more {
			dress(i, tree)
		}
		trees = append(trees, tree)
		return tree
	})
	f.Parts = []string{"base", "std"}
	f.ContentHash = porttest.TreeSum(trees[0])
	w.SeedAnnotatedRelease(bookFrom, "v0.9.0", "fixture-parent", trees[0])
	for _, tree := range trees {
		approvesShipped(w, tree)
	}
	hosted(w, root)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	w.SeedRepo(root, porttest.Repo{})
	w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	return severalProject{w: w, root: root}
}

// boundRelease is releases with the stand-in plugin shipped as before.
func (s severalProject) boundRelease(t *testing.T, from, version string, book model.Book, edits ...func(map[string]string)) {
	t.Helper()
	book.Identity.Version = version
	tree, _ := parentRelease(bookText(t, book))
	for _, edit := range edits {
		edit(tree)
	}
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	tree["presets/standin/standin.conf"] = placedText
	s.w.SeedAnnotatedRelease(from, "v"+version, book.Identity.Name, tree)
}

func (s severalProject) lock(t *testing.T) model.LockRecord {
	t.Helper()
	l, err := project.ReadLockRecord(".gragas/lock.json", []byte(s.files(t)[1]))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// checked is what check says of the lock against a merge base that has was,
// the pin and the lock: the findings on the lock, and all that was not checked.
func (s severalProject) checked(t *testing.T, was [2]string) ([]model.GateFinding, []model.NotChecked) {
	t.Helper()
	got := s.checkedAll(t, was)
	return ofKind(got, model.GateLockChanged), got.NotChecked
}

// checkedAll is what check says, against the merge base that holds was.
func (s severalProject) checkedAll(t *testing.T, was [2]string) model.ProjectCheck {
	t.Helper()
	now := s.files(t)
	s.w.SeedRepo(s.root, porttest.Repo{Index: map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1]},
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": was[0], ".gragas/lock.json": was[1]}}}})
	a := severalAsk(s.w)
	a.Files.Manifest = ".gragas/manifest.json"
	a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	a.BaseRef = "origin/main"
	got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// waitsChecked holds check to no finding on the lock and the rows held, as a
// move wrote them.
func (s severalProject) waitsChecked(t *testing.T, was [2]string) {
	t.Helper()
	found, unchecked := s.checked(t, was)
	if len(found) > 0 || slices.ContainsFunc(unchecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "rows of the rules that wait") }) {
		t.Errorf("check finds %+v; not checked: %+v", found, unchecked)
	}
}

// TestASharedRuleThatSplitsIsNotNew: the rulebook that stays, or whose rule
// got other words, keeps a rule in force where a move makes two of a shared
// one, or drops it from the first: no row holds its unchanged value back, and
// check takes the lock. Risk: a must rule of a rulebook that did not move falls
// to report.
func TestASharedRuleThatSplitsIsNotNew(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		moves string
		edit  func(*model.Book)
	}{
		"the first splits it":  {"fixture-parent", func(b *model.Book) { b.Rules[2].Statement += " Split." }},
		"the first drops it":   {"fixture-parent", withoutRule(2)},
		"the second splits it": {"second", func(b *model.Book) { b.Rules[2].Statement += " Split." }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			next, from := followedBook(t), bookFrom
			if c.moves == "second" {
				next, from = secondBook(t), secondFrom
			}
			limitedBook(&next)
			if c.moves == "second" {
				ownKey(&next)
			}
			c.edit(&next)
			s.boundRelease(t, from, "1.1.0", next)
			was := s.files(t)
			plan := s.moved(t, c.moves)
			if waits := s.lock(t).Waits; len(waits) > 0 {
				t.Errorf("the lock holds back %+v: %s", waits, plan)
			}
			s.waitsChecked(t, was)
		})
	}
}

// TestCheckTakesARowASwitchKeptUnderANewID: the merge base has a row of a
// shared rule its pin leaves out, and a switch keeps it under the id the rule
// has then. It is the base's row and no finding, and one with a later day is.
// Risk: a switch leaves a lock that check refuses.
func TestCheckTakesARowASwitchKeptUnderANewID(t *testing.T) {
	t.Parallel()
	ofStd := func(b *model.Book) {
		b.Rules = slices.Clone(b.Rules)
		b.Rules[2].Scope = &model.RuleScope{Parts: []string{"std"}}
	}
	third := followedBook(t)
	third.Identity.Name = "third"
	limitedBook(&third)
	ofStd(&third)
	third.Rules[2].Statement += " Third."
	mapped := mappedToThird(third)
	s := boundSeveral(t, func(i int, tree map[string]string) {
		book := followedBook(t)
		if i == 1 {
			book = secondBook(t)
		}
		limitedBook(&book)
		if i == 1 {
			ownKey(&book)
		}
		ofStd(&book)
		fresh, _ := parentRelease(bookText(t, book))
		tree[format.RulebookFile] = fresh[format.RulebookFile]
		mapped(1-i, tree)
	})
	s.follows(t, "tag")
	lock := withRow(t, s.lock(t), "nothing")
	s.writeLock(t, lock)
	was := s.files(t)
	ch, r := s.switched(t, "fixture-parent", third, func(tree map[string]string) {
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
	})
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("switch ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	kept := s.lock(t)
	if len(kept.Waits) != 1 || kept.Waits[0].Rule != "second:"+followedBook(t).Rules[2].ID {
		t.Fatalf("the lock holds back %+v", kept.Waits)
	}
	s.waitsChecked(t, was)
	kept.Waits[0].Since = "2026-12-09"
	s.writeLock(t, kept)
	if found, unchecked := s.checked(t, was); len(found) != 1 {
		t.Errorf("a row with a later day: %+v; not checked: %+v", found, unchecked)
	}
}

// TestCheckTakesTheRowsAMoveWrote: the lock an upgrade of the second rulebook
// wrote gives no finding, nor does the first switched over a shared rule's
// row; a row written by hand beside such an upgrade is one. Risk: every upgrade
// of a later rulebook is red, or a rule is turned off by hand beside one.
func TestCheckTakesTheRowsAMoveWrote(t *testing.T) {
	t.Parallel()
	stricter := func(t *testing.T) (severalProject, [2]string) {
		t.Helper()
		s := boundSeveral(t)
		next := secondBook(t)
		limitedBook(&next)
		ownKey(&next)
		next.Rules[1].Bindings[0].Value = int64(9)
		s.boundRelease(t, secondFrom, "1.1.0", next)
		was := s.files(t)
		s.moved(t, "second")
		if waits := s.lock(t).Waits; len(waits) != 1 || !strings.HasPrefix(string(waits[0].Rule), "second:") {
			t.Fatalf("the lock holds back %+v", waits)
		}
		return s, was
	}
	t.Run("an upgrade of the second", func(t *testing.T) {
		t.Parallel()
		s, was := stricter(t)
		s.waitsChecked(t, was)
	})
	for name, alike := range map[string]bool{"the first switched over a shared row": false, "switched to a rulebook that has the waiting rule alike": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			third := followedBook(t)
			third.Identity.Name = "third"
			limitedBook(&third)
			if !alike {
				third.Rules[2].Statement += " Third."
			}
			mapped := mappedToThird(third)
			s := boundSeveral(t, func(i int, tree map[string]string) { mapped(1-i, tree) })
			rule := followedBook(t).Rules[2]
			lock := s.lock(t)
			lock.Waits = []model.LockWait{{Rule: rule.ID, Tool: "standin", Target: model.TargetSource, Key: "max-" + string(rule.ID),
				Waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(10)}, Held: &model.LockSetting{Severity: model.SeverityOff}, Since: "2026-01-01"}}
			data, err := project.WriteLockRecord(lock)
			if err != nil {
				t.Fatal(err)
			}
			s.holds(t, "", nil, map[string]string{".gragas/lock.json": string(data)})
			was := s.files(t)
			ch, r := s.switched(t, "fixture-parent", third, func(tree map[string]string) {
				shipsPlugin(t, tree, "standin", places, mergesOwn()...)
				tree["presets/standin/standin.conf"] = placedText
			})
			if r != nil {
				t.Fatalf("refused: %s", said(r))
			}
			if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("switch ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
			}
			if waits := s.lock(t).Waits; len(waits) != map[bool]int{false: 1}[alike] || !alike && waits[0].Rule != "second:"+rule.ID {
				t.Fatalf("the lock holds back %+v", waits)
			}
			s.waitsChecked(t, was)
		})
	}
	t.Run("a row by hand beside it", func(t *testing.T) {
		t.Parallel()
		s, was := stricter(t)
		lock := s.lock(t)
		rule := followedBook(t).Rules[2]
		lock.Waits = append(lock.Waits, model.LockWait{Rule: rule.ID, Tool: "standin", Target: model.TargetSource, Key: "max-" + string(rule.ID),
			Waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(10)}, Held: &model.LockSetting{Severity: model.SeverityOff}, Since: "2026-01-01"})
		data, err := project.WriteLockRecord(lock)
		if err != nil {
			t.Fatal(err)
		}
		s.holds(t, "", nil, map[string]string{".gragas/lock.json": string(data)})
		if found, unchecked := s.checked(t, was); !slices.ContainsFunc(found, func(f model.GateFinding) bool { return strings.Contains(string(f.Rule)+f.Msg, string(rule.ID)) }) {
			t.Errorf("findings %+v, want one of %s; not checked: %+v", found, rule.ID, unchecked)
		}
	})
}

// handRow is a row of the rule that no run wrote: it holds the rule off.
func handRow(rule model.RuleID) model.LockWait {
	_, bare, later := rule.Booked()
	if !later {
		bare = rule
	}
	return model.LockWait{Rule: rule, Tool: "standin", Target: model.TargetSource, Key: "max-" + string(bare),
		Waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(10)}, Held: &model.LockSetting{Severity: model.SeverityOff}, Since: "2026-01-01"}
}

// writeLock commits l as the project's lock.
func (s severalProject) writeLock(t *testing.T, l model.LockRecord) {
	t.Helper()
	data, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	s.holds(t, "", nil, map[string]string{".gragas/lock.json": string(data)})
}

// foundOn says whether a finding of the lock is about the rule.
func foundOn(found []model.GateFinding, rule model.RuleID) bool {
	return slices.ContainsFunc(found, func(f model.GateFinding) bool { return strings.Contains(string(f.Rule)+f.Msg, string(rule)) })
}

// TestARuleThatBecomesOneWithARuleInForceWaitsNoMore: the second rulebook
// drops a shared rule, has it again with other words, which waits, and then has
// the first's words again: the two are one rule, which the first rulebook holds
// in force, so no row is left and a row by hand is a finding. Risk: a must rule
// of a rulebook that did not move falls to report.
func TestARuleThatBecomesOneWithARuleInForceWaitsNoMore(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	rule := followedBook(t).Rules[2].ID
	to := func(version string, edit func(*model.Book)) [2]string {
		t.Helper()
		next := secondBook(t)
		limitedBook(&next)
		ownKey(&next)
		edit(&next)
		s.boundRelease(t, secondFrom, version, next)
		was := s.files(t)
		s.moved(t, "second")
		return was
	}
	to("1.1.0", withoutRule(2))
	to("1.2.0", func(b *model.Book) { b.Rules[2].Statement += " Other." })
	if waits := s.lock(t).Waits; len(waits) != 1 || waits[0].Rule != "second:"+rule {
		t.Fatalf("the lock holds back %+v", waits)
	}
	was := to("1.3.0", func(*model.Book) {})
	if waits := s.lock(t).Waits; len(waits) > 0 {
		t.Errorf("the lock holds back %+v", waits)
	}
	s.waitsChecked(t, was)
	lock := s.lock(t)
	lock.Waits = []model.LockWait{handRow(rule)}
	s.writeLock(t, lock)
	if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
		t.Errorf("findings %+v, want one of %s; not checked: %+v", found, rule, unchecked)
	}
}

// TestAnUnmovedRulebooksRowsNeedNoReleaseOfTheBase: where a release of the
// merge base is not on the machine, a row by hand of a rulebook that did not
// move is still a finding, and a shared rule's row that a split wrote under
// the rulebook's name is not. Risk: an upgrade of one rulebook lets a rule of
// another be turned off by hand.
func TestAnUnmovedRulebooksRowsNeedNoReleaseOfTheBase(t *testing.T) {
	t.Parallel()
	rule := followedBook(t).Rules[2].ID
	for name, c := range map[string]struct {
		moved int // the rulebook whose base release is on no machine
		now   model.RuleID
		base  []model.LockWait
		found bool
	}{
		"a row by hand of the first":  {moved: 1, now: rule, found: true},
		"a row by hand of the second": {moved: 0, now: "second:" + rule, found: true},
		"a row a split wrote anew":    {moved: 0, now: "second:" + rule, base: []model.LockWait{handRow(rule)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			// the second's words part its rule from the first's
			next := secondBook(t)
			limitedBook(&next)
			ownKey(&next)
			next.Rules[2].Statement += " Other."
			s.boundRelease(t, secondFrom, "1.1.0", next)
			s.moved(t, "second")
			base := s.lock(t)
			base.Rulebooks = slices.Clone(base.Rulebooks)
			base.Rulebooks[c.moved].Version = "0.8.0"
			for i := range base.Rulebooks {
				base.Rulebooks[i].Provenance = nil
			}
			base.Waits = c.base
			atBase, err := project.WriteLockRecord(base)
			if err != nil {
				t.Fatal(err)
			}
			lock := s.lock(t)
			lock.Waits = []model.LockWait{handRow(c.now)}
			s.writeLock(t, lock)
			found, unchecked := s.checked(t, [2]string{s.files(t)[0], string(atBase)})
			if got := foundOn(found, rule); got != c.found {
				t.Errorf("findings %+v, want one of %s: %t; not checked: %+v", found, rule, c.found, unchecked)
			}
		})
	}
}

// atTen is a binding of the stand-in tool that limits key.
func atTen(key string) model.Binding {
	return model.Binding{Tool: "standin", Target: model.TargetSource, Key: key, Value: int64(10), Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}
}

// movedTo releases version of the rulebook at place of the pin, as edit makes
// its book of the fixture's, and moves it. The pin and the lock of before are
// answered.
func (s severalProject) movedTo(t *testing.T, place int, version string, edit func(*model.Book)) [2]string {
	t.Helper()
	book, from, name := followedBook(t), bookFrom, "fixture-parent"
	if place == 1 {
		book, from, name = secondBook(t), secondFrom, "second"
	}
	limitedBook(&book)
	if place == 1 {
		ownKey(&book)
	}
	edit(&book)
	s.boundRelease(t, from, version, book)
	was := s.files(t)
	s.moved(t, name)
	return was
}

// heldOrRefused holds the lock to check: no finding as the move wrote it, and
// one once the value the row at i holds in force is taken out by hand.
func (s severalProject) heldOrRefused(t *testing.T, was [2]string, i int) {
	t.Helper()
	s.waitsChecked(t, was)
	lock := s.lock(t)
	rule := lock.Waits[i].Rule
	lock.Waits[i].Held = nil
	s.writeLock(t, lock)
	if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
		t.Errorf("findings %+v, want one of %s; not checked: %+v", found, rule, unchecked)
	}
}

// TestARuleInForceKeepsItsLevelWhereAWaitingRuleBecomesIt: the second's rule
// that waits as new and binds one key more becomes the first's rule in force:
// the key more stays off, and the rule is not one that waits. Risk: a must rule
// in force falls to report by a row that holds nothing.
func TestARuleInForceKeepsItsLevelWhereAWaitingRuleBecomesIt(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	rule := followedBook(t).Rules[2].ID
	wider := func(b *model.Book) {
		b.Rules[2].Statement += " Other."
		b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("more-"+string(rule)))
	}
	s.movedTo(t, 1, "1.1.0", withoutRule(2))
	s.movedTo(t, 1, "1.2.0", wider)
	if waits := s.lock(t).Waits; len(waits) != 2 || waits[0].Held != nil || waits[1].Held != nil {
		t.Fatalf("the lock holds back %+v", waits)
	}
	was := s.movedTo(t, 0, "1.1.0", wider)
	waits := s.lock(t).Waits
	if len(waits) != 1 || waits[0].Rule != rule || waits[0].Key != "more-"+string(rule) || waits[0].Held == nil || waits[0].Held.Severity != model.SeverityOff {
		t.Fatalf("the lock holds back %+v", waits)
	}
	s.heldOrRefused(t, was, 0)
}

// TestTheValueInForceHoldsWhereTwoRowsMeet: of two rules that become one, one
// waits as new and one holds 10 in force: the one row left holds 10, whichever
// rulebook's row it was. Risk: the lock's order drops the value in force and
// the rule falls to report.
func TestTheValueInForceHoldsWhereTwoRowsMeet(t *testing.T) {
	t.Parallel()
	rule := followedBook(t).Rules[2].ID
	nine := func(b *model.Book) {
		b.Rules[2].Bindings = slices.Clone(b.Rules[2].Bindings)
		b.Rules[2].Bindings[0].Value = int64(9)
	}
	apart := func(b *model.Book) {
		nine(b)
		b.Rules[2].Statement += " Other."
	}
	for name, inForce := range map[string]int{"the first's in force": 0, "the second's in force": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			other := 1 - inForce
			s.movedTo(t, other, "1.1.0", withoutRule(2))
			s.movedTo(t, inForce, "1.1.0", nine)
			s.movedTo(t, other, "1.2.0", apart)
			if waits := s.lock(t).Waits; len(waits) != 2 || (waits[0].Held == nil) == (waits[1].Held == nil) {
				t.Fatalf("the lock holds back %+v", waits)
			}
			was := s.movedTo(t, other, "1.3.0", nine)
			waits := s.lock(t).Waits
			if len(waits) != 1 || waits[0].Rule != rule || waits[0].Held == nil || !project.SameValue(waits[0].Held.Value, int64(10)) {
				t.Fatalf("the lock holds back %+v", waits)
			}
			s.heldOrRefused(t, was, 0)
		})
	}
}

// withoutSecondAtBase is the pin and the lock was, its lock naming a release of
// the second rulebook that is on no machine.
func withoutSecondAtBase(t *testing.T, was [2]string) [2]string {
	t.Helper()
	l, err := project.ReadLockRecord(".gragas/lock.json", []byte(was[1]))
	if err != nil {
		t.Fatal(err)
	}
	l.Rulebooks[1].Version = "0.8.0"
	for i := range l.Rulebooks {
		l.Rulebooks[i].Provenance = nil
	}
	data, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	return [2]string{was[0], string(data)}
}

// takenAsWritten holds check to no finding on the rows an upgrade wrote, and
// to the line that says they were not held to the merge base.
func (s severalProject) takenAsWritten(t *testing.T, was [2]string) {
	t.Helper()
	found, unchecked := s.checked(t, was)
	if len(found) > 0 || !slices.ContainsFunc(unchecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "rows of the rules that wait") }) {
		t.Errorf("check finds %+v; not checked: %+v", found, unchecked)
	}
}

// TestARowThatFollowsAMovedPlaceNeedsNoReleaseOfTheBase: a branch moves a place
// and upgrades the second, whose release of the merge base is on no machine:
// the first's row holds the place as it lies now. Risk: check is red on what
// upgrade wrote, and its advice takes what waits into force.
func TestARowThatFollowsAMovedPlaceNeedsNoReleaseOfTheBase(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	s.w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		return book, ok
	})
	at := func(glob string) {
		var pin map[string]any
		if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
			t.Fatal(err)
		}
		entries, _ := pin["rulebooks"].([]any)
		first, _ := entries[0].(map[string]any)
		first["places"] = map[string]any{"views": []any{glob}}
		s.holds(t, "rulebooks", entries, nil)
	}
	placed := func(n int64) func(*model.Book) {
		return func(b *model.Book) {
			x := atTen("where")
			x.Value, x.Options, x.Fills = nil, map[string]any{"n": n, "in": nil}, map[string]any{"/in": "views"}
			b.Rules[1].Bindings = []model.Binding{x}
		}
	}
	at("a/**")
	s.movedTo(t, 0, "1.1.0", placed(1))
	lock := s.lock(t)
	lock.Waits = nil
	s.writeLock(t, lock)
	s.movedTo(t, 0, "1.2.0", placed(2))
	was := s.files(t)
	at("b/**")
	s.movedTo(t, 1, "1.1.0", func(b *model.Book) { b.Rules[2].Statement += " Other." })
	if waits := s.lock(t).Waits; len(waits) != 1 || waits[0].Held == nil || len(waits[0].Held.Filled) == 0 {
		t.Fatalf("the lock holds back %+v", waits)
	}
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
}

// TestARowOfAJoinedMemberNeedsNoReleaseOfTheBase: the two rulebooks' rules
// bind one key whose lists join, and the second adds a member: the upgrade
// writes a row for the first's rule too. Risk: check is red on what upgrade
// wrote, and its advice takes the new member into force.
func TestARowOfAJoinedMemberNeedsNoReleaseOfTheBase(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	joins(s.w, s.root).Facts.MembersAdd = []plugin.MembersAdd{{Key: "join", Options: []string{"rules"}}}
	joined := func(place int, version string, members ...string) {
		t.Helper()
		book, from, name := followedBook(t), bookFrom, "fixture-parent"
		if place == 1 {
			book, from, name = secondBook(t), secondFrom, "second"
		}
		limitedBook(&book)
		if place == 1 {
			ownKey(&book)
		}
		if place == 0 {
			book.Rules = slices.Clone(book.Rules)
			book.Rules[1].Scope = &model.RuleScope{Parts: []string{"std"}}
		}
		x := atTen("join")
		list := map[string]any{}
		for _, m := range members {
			list[m] = int64(1)
		}
		x.Value, x.Options = nil, map[string]any{"rules": list}
		book.Rules[1].Bindings = append(slices.Clone(book.Rules[1].Bindings), x)
		book.Identity.Version = version
		tree, _ := parentRelease(bookText(t, book))
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
		s.w.SeedAnnotatedRelease(from, "v"+version, name, tree)
		s.moved(t, name)
	}
	joined(0, "1.1.0", "a")
	joined(1, "1.1.0", "b")
	lock := s.lock(t)
	lock.Waits = nil
	s.writeLock(t, lock)
	was := s.files(t)
	joined(1, "1.2.0", "b", "c")
	rule := followedBook(t).Rules[1].ID
	if waits := s.lock(t).Waits; !slices.ContainsFunc(waits, func(w model.LockWait) bool { return w.Rule == rule && w.Held != nil }) {
		t.Fatalf("the lock holds back %+v", waits)
	}
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
	// and with the second's rule skipped, what the row holds is today's list
	s.skips(t, "second:"+string(rule))
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
	// and with the first's, by any of the pin's lines, whose row then has no
	// setting today
	s.skips(t, string(rule))
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
	s.holds(t, "skip", []any{}, nil)
	s.takes(t, rule)
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
	s.takes(t, "")
	s.holds(t, "tags", []any{"part:base"}, nil)
	s.takenAsWritten(t, withoutSecondAtBase(t, was))
}

// waitsAsNew makes the second's rule at i one of its own that waits as new.
func (s severalProject) waitsAsNew(t *testing.T, i int) {
	t.Helper()
	s.movedTo(t, 1, "1.1.0", withoutRule(i))
	s.movedTo(t, 1, "1.2.0", otherWords(i))
}

func otherWords(i int) func(*model.Book) {
	return func(b *model.Book) {
		b.Rules = slices.Clone(b.Rules)
		b.Rules[i].Statement += " Other."
	}
}

// TestARuleTheProjectDoesNotFollowIsNotOneInForce: the first's rule is left out
// by the take of its entry, or by a scope the project has not, and the second's
// that waits as new becomes it: the rule still waits, and check takes the lock.
// Risk: a rule that was never built goes in force with no person's yes.
func TestARuleTheProjectDoesNotFollowIsNotOneInForce(t *testing.T) {
	t.Parallel()
	rule := followedBook(t).Rules[2].ID
	waitsStill := func(t *testing.T, s severalProject, was [2]string) {
		t.Helper()
		waits := s.lock(t).Waits
		if len(waits) != 1 || waits[0].Rule != rule || waits[0].Held != nil {
			t.Fatalf("the lock holds back %+v", waits)
		}
		s.waitsChecked(t, was)
	}
	t.Run("left out by take", func(t *testing.T) {
		t.Parallel()
		s := boundSeveral(t)
		s.waitsAsNew(t, 2)
		// a row an earlier move wrote of the first's rule, which take leaves
		lock := s.lock(t)
		row := lock.Waits[0]
		row.Rule, row.Held = rule, &model.LockSetting{Severity: model.SeverityError, Value: int64(9)}
		lock.Waits = append([]model.LockWait{row}, lock.Waits...)
		s.writeLock(t, lock)
		s.takesNot(t, rule)
		was := s.movedTo(t, 1, "1.3.0", func(*model.Book) {})
		waitsStill(t, s, was)
	})
	t.Run("left out by its scope", func(t *testing.T) {
		t.Parallel()
		s := boundSeveral(t)
		s.movedTo(t, 0, "1.1.0", func(b *model.Book) {
			b.Rules = slices.Clone(b.Rules)
			b.Rules[2].Scope = &model.RuleScope{Parts: []string{"never"}}
		})
		s.waitsAsNew(t, 2)
		was := s.movedTo(t, 0, "1.2.0", otherWords(2))
		waitsStill(t, s, was)
	})
	// secondLeaves gives the second's entry a take of each of its rules but
	// the one under the id of the first's
	secondLeaves := func(t *testing.T, s severalProject) {
		t.Helper()
		var pin map[string]any
		if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
			t.Fatal(err)
		}
		entries, _ := pin["rulebooks"].([]any)
		second, _ := entries[1].(map[string]any)
		var take []any
		for _, r := range secondBook(t).Rules {
			if r.ID != rule {
				take = append(take, map[string]any{"rule": string(r.ID)})
			}
		}
		second["take"] = take
		s.holds(t, "rulebooks", entries, nil)
	}
	// offIsFound writes off by hand into the row of the rule's key, which
	// check must find
	offIsFound := func(t *testing.T, s severalProject, was [2]string, key string) {
		t.Helper()
		lock := s.lock(t)
		at := slices.IndexFunc(lock.Waits, func(w model.LockWait) bool { return w.Rule == rule && w.Key == key })
		if at < 0 {
			t.Fatalf("no row of %s %s: %+v", rule, key, lock.Waits)
		}
		lock.Waits = slices.Clone(lock.Waits)
		lock.Waits[at].Held = &model.LockSetting{Severity: model.SeverityOff}
		s.writeLock(t, lock)
		if found, unchecked := s.checked(t, was); len(found) == 0 {
			t.Errorf("off by hand is no finding; not checked: %+v", unchecked)
		}
	}
	t.Run("left out by the second, then the first has it", func(t *testing.T) {
		t.Parallel()
		s := boundSeveral(t)
		s.movedTo(t, 0, "1.1.0", withoutRule(2))
		secondLeaves(t, s)
		was := s.movedTo(t, 0, "1.2.0", func(*model.Book) {})
		s.waitsChecked(t, was)
		book := followedBook(t)
		limitedBook(&book)
		offIsFound(t, s, was, book.Rules[2].Bindings[0].Key)
	})
	t.Run("left out by the second, shared with the first's in force", func(t *testing.T) {
		t.Parallel()
		s := boundSeveral(t)
		secondLeaves(t, s)
		more := func(b *model.Book) {
			b.Rules = slices.Clone(b.Rules)
			b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("more"))
		}
		s.movedTo(t, 1, "1.1.0", more)
		was := s.movedTo(t, 0, "1.1.0", more)
		if waits := s.lock(t).Waits; !slices.ContainsFunc(waits, func(w model.LockWait) bool {
			return w.Rule == rule && w.Key == "more" && w.Held.Severity == model.SeverityOff
		}) {
			t.Fatalf("the lock holds back %+v", waits)
		}
		s.waitsChecked(t, was)
	})
}

// TestCheckTakesARaiseAndAnUpgradeOfOneBranch: at the merge base two rules have
// one setting in force two ways, one of them by a row. A branch raises it and
// upgrades the rules into one, another rule still waiting: check finds nothing,
// and it finds a row put back that holds the raised value. Risk: check is red
// on what gragas wrote and no line of it helps.
func TestCheckTakesARaiseAndAnUpgradeOfOneBranch(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	rule := followedBook(t).Rules[2].ID
	nine := func(b *model.Book, i int) {
		b.Rules = slices.Clone(b.Rules)
		b.Rules[i].Bindings = slices.Clone(b.Rules[i].Bindings)
		b.Rules[i].Bindings[0].Value = int64(9)
	}
	// the second's own key waits stricter throughout
	s.movedTo(t, 1, "1.1.0", func(b *model.Book) { nine(b, 1); withoutRule(2)(b) })
	s.movedTo(t, 0, "1.1.0", func(b *model.Book) { nine(b, 2) })
	s.movedTo(t, 1, "1.2.0", func(b *model.Book) { nine(b, 1); nine(b, 2); otherWords(2)(b) })
	lock := s.lock(t)
	// the second's rule is in force at 9, as what init brings is
	lock.Waits = slices.DeleteFunc(lock.Waits, func(w model.LockWait) bool { return w.Held == nil })
	s.writeLock(t, lock)
	was := s.files(t)
	at := slices.IndexFunc(lock.Waits, func(w model.LockWait) bool { return w.Rule == rule })
	if at < 0 || len(lock.Waits) < 2 {
		t.Fatalf("the lock holds back %+v", lock.Waits)
	}
	raised := lock.Waits[at]
	s.raised(t, rule)
	s.movedTo(t, 1, "1.3.0", func(b *model.Book) { nine(b, 1); nine(b, 2) })
	lock = s.lock(t)
	if len(lock.Waits) == 0 || slices.ContainsFunc(lock.Waits, func(w model.LockWait) bool { return w.Rule == rule }) {
		t.Fatalf("the lock holds back %+v", lock.Waits)
	}
	if found, unchecked := s.checked(t, was); len(found) > 0 {
		t.Errorf("check finds %+v; not checked: %+v", found, unchecked)
	}
	lock.Waits = append([]model.LockWait{raised}, lock.Waits...)
	s.writeLock(t, lock)
	if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
		t.Errorf("findings %+v, want one of %s; not checked: %+v", found, rule, unchecked)
	}
}

// TestAKeyOfARuleThatWaitsAsNewWaitsAsNew: a release binds one key more to a
// rule that waits as new: the rule still waits, and check takes the lock. Risk:
// the key's row holds it at off, and the rule goes to its own level with no yes.
func TestAKeyOfARuleThatWaitsAsNewWaitsAsNew(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	s.waitsAsNew(t, 2)
	was := s.movedTo(t, 1, "1.3.0", func(b *model.Book) {
		otherWords(2)(b)
		b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("more"))
	})
	waits := s.lock(t).Waits
	if len(waits) != 2 || waits[0].Held != nil || waits[1].Held != nil {
		t.Fatalf("the lock holds back %+v", waits)
	}
	s.waitsChecked(t, was)
}

// TestARowOfARuleLeftOutAfterTheMoveIsHeldAsThePinFollowedIt: one branch
// upgrades and then leaves a rule out by the take of its entry, or by a skip
// that ends. The row the upgrade wrote of it is no finding, and an off written
// by hand over a value in force is one. A rule that waited as new at the merge
// base is none either. Risk: check is red on what gragas wrote, or the rule
// stays off with no yes once it is back.
func TestARowOfARuleLeftOutAfterTheMoveIsHeldAsThePinFollowedIt(t *testing.T) {
	t.Parallel()
	rule := followedBook(t).Rules[2].ID
	moved := func(t *testing.T) (severalProject, [2]string) {
		t.Helper()
		s := boundSeveral(t)
		was := s.movedTo(t, 0, "1.1.0", func(b *model.Book) {
			b.Rules = slices.Clone(b.Rules)
			b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("alone"))
		})
		if len(s.lock(t).Waits) != 1 {
			t.Fatalf("the lock holds back %+v", s.lock(t).Waits)
		}
		return s, was
	}
	leaves := map[string]func(*testing.T, severalProject){
		"take": func(t *testing.T, s severalProject) {
			t.Helper()
			s.takesNot(t, rule)
		},
		"skip": func(t *testing.T, s severalProject) {
			t.Helper()
			s.holds(t, "skip", []any{map[string]any{"rule": string(rule), "reason": "not now", "owner": "kim", "until": "2099-01-01"}}, nil)
		},
	}
	for name, leave := range leaves {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, was := moved(t)
			leave(t, s)
			s.waitsChecked(t, was)
			_, none := s.checked(t, [2]string{"{", was[1]})
			if !slices.ContainsFunc(none, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "of those the pin leaves out") }) {
				t.Errorf("a pin of the merge base that can't be read is not said: %+v", none)
			}
			lock := s.lock(t)
			row := lock.Waits[0]
			book := followedBook(t)
			limitedBook(&book)
			row.Key, row.Held = book.Rules[2].Bindings[0].Key, &model.LockSetting{Severity: model.SeverityOff}
			lock.Waits = append(lock.Waits, row)
			s.writeLock(t, lock)
			found, unchecked := s.checked(t, was)
			if len(found) != 1 || !strings.Contains(found[0].Msg, "than the release of the merge base has") {
				t.Errorf("check finds %+v; not checked: %+v", found, unchecked)
			}
		})
	}
	t.Run("new at the base", func(t *testing.T) {
		t.Parallel()
		s := boundSeveral(t)
		s.movedTo(t, 0, "1.1.0", withoutRule(2))
		s.movedTo(t, 0, "1.2.0", otherWords(2))
		was := s.movedTo(t, 1, "1.1.0", func(*model.Book) {})
		if !slices.ContainsFunc(s.lock(t).Waits, func(w model.LockWait) bool { return w.Rule == rule && w.Held == nil }) {
			t.Fatalf("the lock holds back %+v", s.lock(t).Waits)
		}
		s.takesNot(t, rule)
		s.waitsChecked(t, was)
	})
	t.Run("followed, the base's pin unread", func(t *testing.T) {
		t.Parallel()
		s, was := moved(t)
		lock := s.lock(t)
		row := lock.Waits[0]
		book := followedBook(t)
		limitedBook(&book)
		row.Key, row.Held = book.Rules[2].Bindings[0].Key, &model.LockSetting{Severity: model.SeverityOff}
		lock.Waits = []model.LockWait{row}
		s.writeLock(t, lock)
		if found, unchecked := s.checked(t, [2]string{"{", was[1]}); len(found) != 1 {
			t.Errorf("check finds %+v; not checked: %+v", found, unchecked)
		}
	})
}

// TestAKeyMoreOfARaisedRuleIsOffToCheckToo: the merge base has a rule that waits
// as new; the branch raises it and upgrades to a release that binds it one key
// more, which waits at off: check finds nothing. Risk: check is red on what
// gragas wrote and no line of it helps.
func TestAKeyMoreOfARaisedRuleIsOffToCheckToo(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	s.waitsAsNew(t, 2)
	was := s.files(t)
	s.raised(t, s.lock(t).Waits[0].Rule)
	s.movedTo(t, 1, "1.3.0", func(b *model.Book) {
		otherWords(2)(b)
		b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("more"))
	})
	waits := s.lock(t).Waits
	if len(waits) != 1 || waits[0].Held == nil || waits[0].Held.Severity != model.SeverityOff {
		t.Fatalf("the lock holds back %+v", waits)
	}
	s.waitsChecked(t, was)
}

// raised raises rule in the project and applies it.
func (s severalProject) raised(t *testing.T, rule model.RuleID) {
	t.Helper()
	ask := severalAsk(s.w)
	ask.Files.Manifest = ".gragas/manifest.json"
	ask.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	ch, refused, err := coreapi.Raise(t.Context(), s.w.Ports(), model.ChangeAsk{Command: "gragas raise " + string(rule), Applies: "gragas raise " + string(rule) + " --apply", Who: testWho, Run: "raised-" + strings.NewReplacer(":", "-", ".", "-").Replace(string(rule))},
		coreapi.LedgerAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Project: ask}, string(rule))
	if refused != nil || err != nil {
		t.Fatalf("raise: %+v, %v", refused, err)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("raise ended %+v (%v)", done, done.Refusal)
	}
}

// TestARowOfARuleIsRightOnlyWhereAnUpgradeCouldWriteIt: every way the merge
// base's pin and today's follow a rule or leave it out, by each row of it the
// lock may have after an upgrade. A rule neither pin follows has no row a run
// writes. Risk: a row by hand under a rule left out, and the rule is back with
// no yes, off or as new.
func TestARowOfARuleIsRightOnlyWhereAnUpgradeCouldWriteIt(t *testing.T) {
	t.Parallel()
	pins := []string{"follows", "take", "skip", "tag"}
	rows := []string{"none", "nothing", "off", "the old value"}
	for _, then := range pins {
		for _, now := range pins {
			t.Run(then+" then "+now, func(t *testing.T) {
				t.Parallel()
				s, was := underPins(t, then)
				s.follows(t, now)
				lock := s.lock(t)
				for _, row := range rows {
					want := 0
					switch {
					case row == "none" || row == "the old value" && (now == "follows" || then == "follows"):
					default:
						want = 1
					}
					s.writeLock(t, withRow(t, lock, row))
					if found, unchecked := s.checked(t, was); len(found) != want {
						t.Errorf("a row that holds %s: %d findings, want %d: %+v; not checked: %+v", row, len(found), want, found, unchecked)
					}
				}
			})
		}
	}
	t.Run("a row the merge base has just so", func(t *testing.T) {
		t.Parallel()
		s, was := underPins(t, "skip")
		lock := s.lock(t)
		base, err := project.ReadLockRecord(".gragas/lock.json", []byte(was[1]))
		if err != nil {
			t.Fatal(err)
		}
		base.Waits = withRow(t, base, "off").Waits
		s.writeLock(t, base)
		was[1] = s.files(t)[1]
		kept := withRow(t, lock, "off")
		s.writeLock(t, kept)
		s.waitsChecked(t, was)
		kept.Waits[len(kept.Waits)-1].Since = "2026-12-09"
		s.writeLock(t, kept)
		if found, unchecked := s.checked(t, was); len(found) != 1 {
			t.Errorf("a row with a later day: %+v; not checked: %+v", found, unchecked)
		}
	})
	t.Run("a subject the release gives", func(t *testing.T) {
		t.Parallel()
		rule := followedBook(t).Rules[2].ID
		s := boundSeveral(t)
		s.movedTo(t, 0, "1.1.0", otherWords(2))
		s.takes(t, rule, map[string]any{"subject": "wraps"})
		book := followedBook(t)
		limitedBook(&book)
		otherWords(2)(&book)
		book.Rules[3].Bindings = append(slices.Clone(book.Rules[3].Bindings), atTen("alone"))
		s.boundRelease(t, bookFrom, "1.2.0", book, underSubject(t, rule, "wraps"))
		was := s.files(t)
		s.moved(t, "fixture-parent")
		s.follows(t, "skip")
		s.writeLock(t, withRow(t, s.lock(t), "nothing"))
		s.waitsChecked(t, was)
	})
}

// underPins is a project of the two rulebooks that moved the first while its
// pin followed the rule of the part std as then says, and the pin and the lock
// from before the move.
func underPins(t *testing.T, then string) (severalProject, [2]string) {
	t.Helper()
	s := boundSeveral(t)
	ofStd := func(b *model.Book) {
		otherWords(2)(b)
		b.Rules[2].Scope = &model.RuleScope{Parts: []string{"std"}}
	}
	s.follows(t, "follows")
	s.movedTo(t, 0, "1.1.0", ofStd)
	s.follows(t, then)
	was := s.movedTo(t, 0, "1.2.0", func(b *model.Book) {
		ofStd(b)
		b.Rules[3].Bindings = append(slices.Clone(b.Rules[3].Bindings), atTen("alone"))
	})
	return s, was
}

// follows has the pin follow the first rulebook's third rule, or leave it out by
// its take, by a skip that ends or by the tag of its part.
func (s severalProject) follows(t *testing.T, how string) {
	t.Helper()
	rule := followedBook(t).Rules[2].ID
	tags, skip, not := []any{"part:base", "part:std"}, []any{}, model.RuleID("")
	switch how {
	case "take":
		not = rule
	case "skip":
		skip = append(skip, map[string]any{"rule": string(rule), "reason": "not now", "owner": "kim", "until": "2099-01-01"})
	case "tag":
		tags = []any{"part:base"}
	}
	s.holds(t, "tags", tags, nil)
	s.holds(t, "skip", skip, nil)
	s.takes(t, not)
}

// withRow is lock with no row of the first rulebook's third rule, and then the
// one that holds says, if any.
func withRow(t *testing.T, lock model.LockRecord, holds string) model.LockRecord {
	t.Helper()
	rule := followedBook(t).Rules[2].ID
	lock.Waits = slices.DeleteFunc(slices.Clone(lock.Waits), func(w model.LockWait) bool { return w.Rule == rule })
	row := model.LockWait{
		Rule: rule, Tool: "standin", Target: model.TargetSource, Key: "max-" + string(rule), Since: "2026-12-08",
		Waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(10)},
	}
	switch holds {
	case "none":
		return lock
	case "off":
		row.Held = &model.LockSetting{Severity: model.SeverityOff}
	case "the old value":
		old := row.Waiting
		row.Held = &old
	}
	lock.Waits = append(lock.Waits, row)
	return lock
}

// underSubject puts rule of a release under the subject, as its book file
// writes a tag: a book written from the model holds none.
func underSubject(t *testing.T, rule model.RuleID, subject string) func(map[string]string) {
	t.Helper()
	return func(tree map[string]string) {
		var file map[string]any
		if err := json.Unmarshal([]byte(tree["rulebook.json"]), &file); err != nil {
			t.Fatal(err)
		}
		for _, r := range file["book"].(map[string]any)["Rules"].([]any) {
			if one, ok := r.(map[string]any); ok && one["id"] == string(rule) {
				one["tags"] = []any{map[string]any{"dimension": "subject", "tag": "subject." + subject}}
			}
		}
		out, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		tree["rulebook.json"] = string(out)
	}
}

// takesNot leaves rule of the first rulebook out by the take of its entry.
func (s severalProject) takesNot(t *testing.T, rule model.RuleID) {
	t.Helper()
	s.takes(t, rule)
}

// takes has the take of the first rulebook's entry name every rule of it but
// not, and hold each line of also.
func (s severalProject) takes(t *testing.T, not model.RuleID, also ...any) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	entries, _ := pin["rulebooks"].([]any)
	first, _ := entries[0].(map[string]any)
	var take []any
	for _, r := range followedBook(t).Rules {
		if r.ID != not {
			take = append(take, map[string]any{"rule": string(r.ID)})
		}
	}
	take = append(take, also...)
	first["take"] = take
	s.holds(t, "rulebooks", entries, nil)
}

// TestARowIsTheRulesAndNotItsBareID: a switch of the first rulebook brings
// another rule under the bare id of one the second keeps as second:<id>. A row
// the merge base has stands for the second's rule and not for the one that
// arrived, so the base's row kept by hand under the bare id is a finding, and
// the row the switch wrote is none. Risk: a new rule waits with no yes under
// an old rule's row, or check says to take out a row gragas wrote.
func TestARowIsTheRulesAndNotItsBareID(t *testing.T) {
	t.Parallel()
	off := &model.LockSetting{Severity: model.SeverityOff}
	rule := followedBook(t).Rules[2].ID
	for name, c := range map[string]struct {
		held            *model.LockSetting
		hand, skip, tag bool
	}{
		"skipped, the switch's rows":       {held: off, skip: true},
		"followed, the base's row by hand": {held: off, hand: true},
		"skipped, off by hand":             {held: off, hand: true, skip: true},
		"skipped, nothing by hand":         {hand: true, skip: true},
		"left out by a tag, off":           {held: off, tag: true},
		"left out by a tag, nothing":       {tag: true},
		"left out by a tag, off by hand":   {held: off, hand: true, tag: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			third := followedBook(t)
			third.Identity.Name = "third"
			limitedBook(&third)
			third.Rules[2].Statement += " Third."
			mapped := mappedToThird(third)
			s := boundSeveral(t, func(i int, tree map[string]string) { mapped(1-i, tree) })
			row := handRow(rule)
			row.Held = c.held
			lock := s.lock(t)
			lock.Waits = []model.LockWait{row}
			s.writeLock(t, lock)
			if c.tag {
				s.holds(t, "tags", []any{"part:base"}, nil)
			}
			was := s.files(t)
			ch, r := s.switched(t, "fixture-parent", third, func(tree map[string]string) {
				shipsPlugin(t, tree, "standin", places, mergesOwn()...)
				tree["presets/standin/standin.conf"] = placedText
			})
			if r != nil {
				t.Fatalf("refused: %s", said(r))
			}
			if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("switch ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
			}
			if c.skip {
				s.skipsUntilLater(t, rule)
			}
			if c.hand {
				lock = s.lock(t)
				lock.Waits = append([]model.LockWait{row}, lock.Waits...)
				s.writeLock(t, lock)
			}
			found, _ := s.checked(t, was)
			base := s.files(t)
			s.holds(t, "skip", []any{}, nil)
			after, _ := s.checked(t, base)
			found = append(found, after...)
			byBareID := slices.ContainsFunc(found, func(f model.GateFinding) bool { return strings.Contains(f.Msg, " has "+string(rule)+" ") })
			if byBareID != c.hand || !c.hand && len(found) > 0 {
				t.Errorf("a row by hand %t, check finds %+v", c.hand, found)
			}
		})
	}
}

// TestARuleSplitOffASharedOneIsReadAsItself: an upgrade of the first rulebook
// splits a rule both shared, and the second's, followed all along, stands as
// second:<id>. A skip or take that leaves the first's out under the bare id
// leaves the second's as it was, so a row of it by hand is a finding. Risk: a
// rule in force goes back to one that waits as new, with no finding.
func TestARuleSplitOffASharedOneIsReadAsItself(t *testing.T) {
	t.Parallel()
	off := &model.LockSetting{Severity: model.SeverityOff}
	rule := followedBook(t).Rules[2].ID
	for name, c := range map[string]struct {
		held         *model.LockSetting
		hand, skip   bool
		before, take bool // a take without the rule, before the move or after
	}{
		"skipped, no row":           {skip: true},
		"followed, nothing by hand": {hand: true},
		"followed, off by hand":     {held: off, hand: true},
		"skipped, nothing by hand":  {hand: true, skip: true},
		"skipped, off by hand":      {held: off, hand: true, skip: true},
		"taken not after, no row":   {take: true},
		"taken not after, nothing":  {hand: true, take: true},
		"taken not before, no row":  {before: true},
		"taken not before, nothing": {hand: true, before: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			if c.before {
				s.takesNot(t, rule)
			}
			was := s.movedTo(t, 0, "1.1.0", otherWords(2))
			if c.take {
				s.takesNot(t, rule)
			}
			if c.skip {
				s.skipsUntilLater(t, rule)
			}
			if c.hand {
				row := handRow("second:" + rule)
				row.Held = c.held
				lock := s.lock(t)
				lock.Waits = append(lock.Waits, row)
				s.writeLock(t, lock)
			}
			found, _ := s.checked(t, was)
			base := s.files(t)
			s.holds(t, "skip", []any{}, nil)
			after, _ := s.checked(t, base)
			if found = append(found, after...); c.hand != (len(found) > 0) {
				t.Errorf("a row by hand %t, check finds %+v", c.hand, found)
			}
		})
	}
}

// skipsUntilLater has a line of skip leave rule out.
func (s severalProject) skipsUntilLater(t *testing.T, rule model.RuleID) {
	t.Helper()
	s.holds(t, "skip", []any{map[string]any{"rule": string(rule), "reason": "not now", "owner": "kim", "until": "2099-01-01"}}, nil)
}

package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const boundKey = "max-" + "std.errors.4"

func boundRows(t *testing.T, s severalProject, what string) (second model.LockWait, there bool) {
	t.Helper()
	for _, w := range s.lock(t).Waits {
		if !strings.HasSuffix(string(w.Rule), "std.errors.4") {
			continue
		}
		if w.Rule == "second:std.errors.4" && w.Held != nil && w.Held.Value != nil {
			second, there = w, true
		}
	}
	return second, there
}

// TestARaiseAfterASkipSaysTheValueThatHolds: a branch moves both rulebooks and then skips the stricter of two rules: what
// a raise of the other says it takes into force has to be what is built.
func TestARaiseAfterASkipSaysTheValueThatHolds(t *testing.T) {
	t.Parallel()
	for name, skip := range map[string]bool{"control, nothing skipped": false, "the stricter skipped": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			s.movedTo(t, 1, "1.2.0", settingBoundAt(int64(12)))
			if skip {
				s.skips(t, "std.errors.4")
			}
			if _, there := boundRows(t, s, "before the raise"); !there {
				t.Fatal("no row of the second's rule holds a value")
			}
			ask := severalAsk(s.w)
			ask.Files.Manifest = ".gragas/manifest.json"
			ask.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			ch, refused, err := coreapi.Raise(t.Context(), s.w.Ports(), model.ChangeAsk{Command: "gragas raise", Applies: "gragas raise --apply", Who: testWho, Run: "probe"},
				coreapi.LedgerAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Project: ask}, "second:std.errors.4")
			if refused != nil || err != nil {
				t.Fatalf("raise: %+v, %v", refused, err)
			}
			done := ch.Apply(t.Context(), "")
			if done.Word != model.Done {
				t.Fatalf("raise ended %+v", done)
			}
			var said string
			for _, section := range done.Plan.Sections {
				for _, line := range section.Lines {
					if strings.HasPrefix(line, "second:std.errors.4") {
						said = line
					}
				}
			}
			// the next move's row holds what was in force after the raise
			s.movedTo(t, 1, "1.3.0", settingBoundAt(int64(1)))
			next, there := boundRows(t, s, "after the raise and a move")
			if !there {
				t.Fatal("no row says what was in force")
			}
			want := "3"
			if skip {
				want = "12"
			}
			if got := fmt.Sprint(next.Held.Value); got != want {
				t.Fatalf("in force after the raise: %s, want %s; the case is set up wrong", got, want)
			}
			if !strings.Contains(said, "to error "+want) {
				t.Errorf("raise says %q, and %s is in force after it", said, want)
			}
		})
	}
}

// TestARuleLeftOutAtAnotherTargetKeepsTheRows: the rule left out sets the key at another target: the entry is the same.
func TestARuleLeftOutAtAnotherTargetKeepsTheRows(t *testing.T) {
	t.Parallel()
	for name, target := range map[string]model.TargetType{"control, the same target": "", "another target": "test"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			was := s.movedTo(t, 0, "1.1.0", func(b *model.Book) {
				settingBoundAt(int64(3))(b)
				if target != "" {
					b.Rules[3].Bindings[0].Target = target
				}
			})
			s.skips(t, "std.errors.4")
			if _, there := boundRows(t, s, name); !there {
				t.Fatal("no row of the second's rule holds a value")
			}
			s.waitsChecked(t, was)
		})
	}
}

// TestALineOfARankedSettingTakenOutKeepsTheRows: a line is written before a move and taken out after it, on a ranked setting.
func TestALineOfARankedSettingTakenOutKeepsTheRows(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]bool{"control, the line stays": false, "the line taken out": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			was := s.files(t)
			s.holds(t, "change", []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": boundKey, "value": 8, "reason": "ours",
				"over": []any{map[string]any{"book": "fixture-parent", "value": 8}, map[string]any{"book": "second", "value": 5}}}}, nil)
			s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(8)))
			if out {
				s.unholds(t, "change")
			}
			if _, there := boundRows(t, s, name); !there {
				t.Fatal("no row of the second's rule holds a value")
			}
			s.waitsChecked(t, was)
			if !out {
				return
			}
			// the value the row waited for is no more, so no raise says it
			ask := severalAsk(s.w)
			ask.Files.Manifest = ".gragas/manifest.json"
			ask.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			_, refused, err := coreapi.Raise(t.Context(), s.w.Ports(), model.ChangeAsk{Command: "gragas raise", Applies: "gragas raise --apply", Who: testWho, Run: "out"},
				coreapi.LedgerAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Project: ask}, "second:std.errors.4")
			if refused == nil || err != nil || !strings.Contains(refused.Observed(), "waits to be raised") {
				t.Errorf("a raise where nothing waits: %+v, %v", refused, err)
			}
		})
	}
}

// TestOfTwoRulebooksAWaitingValueIsWorkedOutToday: with several rulebooks the
// value a row of the lock waits for decides nothing, so one that is not
// today's is no finding, and check says today's; what the row holds stays held
// to the merge base. Risk: check is red on a lock no command mends, or a row
// written by hand holds a value off.
func TestOfTwoRulebooksAWaitingValueIsWorkedOutToday(t *testing.T) {
	t.Parallel()
	lineAt := func(value int) []any {
		return []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": boundKey, "value": value, "reason": "ours",
			"over": []any{map[string]any{"book": "fixture-parent", "value": 8}, map[string]any{"book": "second", "value": 5}}}}
	}
	movedUnderALine := func(t *testing.T) (severalProject, [2]string) {
		t.Helper()
		s := apartAt(t)
		s.holds(t, "change", lineAt(7), nil)
		return s, s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(8)))
	}
	for name, c := range map[string]struct {
		set func(*testing.T) (severalProject, [2]string)
		// says is what check's row of the rule that waits holds, gone what it does not
		says, gone string
	}{
		"a line at a value no rulebook gives, taken out": {set: func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s, was := movedUnderALine(t)
			s.unholds(t, "change")
			return s, was
		}, gone: "7 waits"},
		"a line at a value no rulebook gives, turned to another": {set: func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s, was := movedUnderALine(t)
			s.holds(t, "change", lineAt(6), nil)
			return s, was
		}, says: "6 waits", gone: "7 waits"},
		"joined options, one rule skipped before the move and one after": {set: func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := boundSeveral(t)
			joins(s.w, s.root).Facts.MembersAdd = []plugin.MembersAdd{{Key: "join", Options: []string{"rules"}}}
			// joined moves the rulebook at place to a release whose rules bind the members, by their index
			joined := func(place int, version string, members map[int]string) {
				t.Helper()
				book, from, name := followedBook(t), bookFrom, "fixture-parent"
				if place == 1 {
					book, from, name = secondBook(t), secondFrom, "second"
				}
				limitedBook(&book)
				if place == 1 {
					ownKey(&book)
				}
				for i, m := range members {
					x := atTen("join")
					x.Value, x.Options = nil, map[string]any{"rules": map[string]any{m: int64(1)}}
					book.Rules[i].Bindings = append(slices.Clone(book.Rules[i].Bindings), x)
				}
				book.Identity.Version = version
				tree, _ := parentRelease(bookText(t, book))
				shipsPlugin(t, tree, "standin", places, mergesOwn()...)
				tree["presets/standin/standin.conf"] = placedText
				s.w.SeedAnnotatedRelease(from, "v"+version, name, tree)
				s.moved(t, name)
			}
			joined(0, "1.1.0", map[int]string{1: "a"})
			joined(1, "1.1.0", map[int]string{1: "b"})
			lock := s.lock(t)
			lock.Waits = nil
			s.writeLock(t, lock)
			second := "second:" + string(followedBook(t).Rules[1].ID)
			s.skips(t, second)
			was := s.files(t)
			joined(1, "1.2.0", map[int]string{1: "b", 3: "c"})
			s.skips(t, second, "second:std.errors.4")
			return s, was
		}},
		"held, waiting and today's all one value": {set: func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			was := s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			s.holds(t, "change", []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": boundKey, "value": 5, "reason": "ours",
				"over": []any{map[string]any{"book": "fixture-parent", "value": 3}, map[string]any{"book": "second", "value": 5}}}}, nil)
			lock := s.lock(t)
			for i := range lock.Waits {
				if lock.Waits[i].Waiting.Value != nil {
					lock.Waits[i].Waiting.Value = int64(5)
				}
			}
			s.writeLock(t, lock)
			return s, was
		}, gone: "5 waits"},
		"the waiting value written by hand": {set: func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			was := s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			lock := s.lock(t)
			for i := range lock.Waits {
				if lock.Waits[i].Waiting.Value != nil {
					lock.Waits[i].Waiting.Value = int64(7)
				}
			}
			s.writeLock(t, lock)
			return s, was
		}, says: "3 waits", gone: "7 waits"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, was := c.set(t)
			i := slices.IndexFunc(s.lock(t).Waits, func(w model.LockWait) bool {
				return w.Held != nil && (w.Waiting.Value != nil || w.Waiting.Options != nil)
			})
			if i < 0 {
				t.Fatalf("no row holds a value back: %+v", s.lock(t).Waits)
			}
			s.waitsChecked(t, was)
			said := strings.Join(s.checkedAll(t, was).Exempt, "\n")
			if !strings.Contains(said, c.says) || c.gone != "" && strings.Contains(said, c.gone) {
				t.Errorf("check says %q, want %q and not %q", said, c.says, c.gone)
			}
			lock := s.lock(t)
			rule := lock.Waits[i].Rule
			changed := *lock.Waits[i].Held
			if changed.Value != nil {
				changed.Value = int64(100)
			} else {
				changed.Options = map[string]any{"rules": map[string]any{"z": int64(1)}}
			}
			for by, held := range map[string]*model.LockSetting{"changed": &changed, "taken out": nil} {
				lock.Waits[i].Held = held
				s.writeLock(t, lock)
				if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
					t.Errorf("held %s by hand: findings %+v, want one of %s; not checked: %+v", by, found, rule, unchecked)
				}
			}
		})
	}
}

// heldByHand writes held as what the row of rule holds in force, where the row
// holds a setting.
func (s severalProject) heldByHand(t *testing.T, rule model.RuleID, held int64) {
	t.Helper()
	lock := s.lock(t)
	for i, w := range lock.Waits {
		if w.Rule == rule && w.Held != nil {
			lock.Waits[i].Held = &model.LockSetting{Severity: model.SeverityError, Value: held}
		}
	}
	s.writeLock(t, lock)
}

// TestARowByHandOfTodaysValueIsHeldToTheBase: nothing waits in a row that holds
// what the release gives today, and the lock keeps it for the next move. Risk:
// a value the merge base never had in force passes check, and comes into force
// by a later branch.
func TestARowByHandOfTodaysValueIsHeldToTheBase(t *testing.T) {
	t.Parallel()
	const rule = "second:std.errors.4"
	for name, c := range map[string]struct {
		held int64
		want bool
	}{"as upgrade wrote it": {5, false}, "a value of neither": {7, true}, "today's value": {12, true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			was := s.files(t)
			s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			s.movedTo(t, 1, "1.2.0", settingBoundAt(int64(12)))
			s.skips(t, "std.errors.4")
			s.heldByHand(t, rule, c.held)
			if found, _ := s.checked(t, was); foundOn(found, rule) != c.want {
				t.Errorf("a finding on the row is %v: %+v", !c.want, found)
			}
		})
	}
}

// TestARowByHandOfTodaysValueIsSeenWithoutTheBasesReleases: where a release of
// the merge base cannot be read, the rows of a rulebook that did not move are
// held to the base's lock, one in which nothing waits today too, and what they
// hold is compared with today's settings and not with what the lock says waits.
// Risk: a must rule is loosened by hand with no finding.
func TestARowByHandOfTodaysValueIsSeenWithoutTheBasesReleases(t *testing.T) {
	t.Parallel()
	const rule = "std.errors.4"
	for name, c := range map[string]struct {
		held    int64
		waiting model.LockSetting
		skipped bool
	}{
		"today's value": {held: 10, waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(11)}},
		"a looser value, with options in what waits": {held: 100, waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(100), Options: map[string]any{"x": int64(1)}}},
		// a later unskip must not bring the value into force
		"a looser value of a rule the pin then skips": {held: 100, waiting: model.LockSetting{Severity: model.SeverityError, Value: int64(100), Options: map[string]any{"x": int64(1)}}, skipped: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			was := s.files(t)
			s.movedTo(t, 1, "1.2.0", settingBoundAt(int64(12)))
			s.heldByHand(t, rule, c.held)
			lock := s.lock(t)
			for i, w := range lock.Waits {
				if w.Rule == rule {
					lock.Waits[i].Waiting = c.waiting
				}
			}
			s.writeLock(t, lock)
			if c.skipped {
				s.skips(t, rule)
			}
			if found, _ := s.checked(t, withoutSecondAtBase(t, was)); !foundOn(found, rule) {
				t.Errorf("no finding on the row: %+v; the lock holds back %+v", found, s.lock(t).Waits)
			}
		})
	}
}

// TestARuleTheBaseLeftOutHasNoSayAboutItsRow: the merge base's pin leaves a
// rule out, by any of its lines, and the branch takes it in and moves the
// rulebook. Risk: a row by hand holds the must rule back and passes check.
func TestARuleTheBaseLeftOutHasNoSayAboutItsRow(t *testing.T) {
	t.Parallel()
	for _, then := range []string{"follows", "skip", "take", "tag"} {
		t.Run(then, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			ofStd := func(b *model.Book) {
				otherWords(2)(b)
				b.Rules[2].Scope = &model.RuleScope{Parts: []string{"std"}}
			}
			s.follows(t, "follows")
			s.movedTo(t, 0, "1.1.0", ofStd)
			raisedAll(t, s)
			s.follows(t, then)
			was := s.files(t)
			s.follows(t, "follows")
			s.movedTo(t, 0, "1.2.0", func(b *model.Book) {
				ofStd(b)
				b.Rules[3].Bindings = append(slices.Clone(b.Rules[3].Bindings), atTen("alone"))
			})
			rule := followedBook(t).Rules[2].ID
			if found, _ := s.checked(t, was); len(found) > 0 {
				t.Errorf("as upgrade wrote it: %+v", found)
			}
			s.writeLock(t, withRow(t, s.lock(t), "nothing"))
			if found, unchecked := s.checked(t, was); !foundOn(found, rule) {
				t.Errorf("a row by hand that holds the must rule back passes: %+v", unchecked)
			}
		})
	}
}

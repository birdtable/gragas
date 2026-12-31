package coreapi_test

import (
	"encoding/json"
	"errors"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/port"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// repin writes the pin as edit leaves it, with the records as they stand.
func (s severalProject) repin(t *testing.T, edit func(pin map[string]any)) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(mustFile(t, s.w, s.root, ".gragas/pin.json")), &pin); err != nil {
		t.Fatal(err)
	}
	edit(pin)
	data, err := json.MarshalIndent(pin, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	files := gitDir()
	for _, p := range []string{".gragas/lock.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	files[".gragas/pin.json"] = string(data) + "\n"
	// seeding replaces the folder, so what the lock says is placed is carried over
	var lock struct{ Tools []model.LockFile }
	if err := json.Unmarshal([]byte(files[".gragas/lock.json"]), &lock); err != nil {
		t.Fatal(err)
	}
	for _, f := range lock.Tools {
		files[f.Path] = mustFile(t, s.w, s.root, f.Path)
	}
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, nil)
}

// rows are the lock's rows.
func (s severalProject) rows(t *testing.T) []model.LockRulebook {
	t.Helper()
	return lockRows(t, s.files(t)[1])
}

// setUpOne is a project set up on the first rulebook alone, with a release
// 1.1.0 of the second to take in.
func setUpOne(t *testing.T) severalProject {
	t.Helper()
	w, root, f := twoRulebooks(t)
	f.More, f.Parts = nil, []string{"base", "std"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	seededRepo(w, root, nil)
	w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	s := severalProject{w: w, root: root}
	s.releases(t, secondFrom, "1.1.0", secondBook(t))
	return s
}

// add lists the second rulebook in the pin.
func (s severalProject) add(t *testing.T) {
	t.Helper()
	s.addAt(t, "1.1.0")
}

// addAt lists the second rulebook in the pin at release version.
func (s severalProject) addAt(t *testing.T, version string) {
	t.Helper()
	s.repin(t, func(pin map[string]any) {
		pin["rulebooks"] = append(pin["rulebooks"].([]any), map[string]any{"name": "second", "source": secondFrom, "version": version})
	})
}

// TestAnUpgradeTakesInARulebookAddedToThePin: an entry added to the pin of a
// project set up on one rulebook is planned by upgrade, and at the yes the lock
// holds it, with the first rulebook's version and hash kept. Risk: no command
// takes a second rulebook into a project that is set up.
func TestAnUpgradeTakesInARulebookAddedToThePin(t *testing.T) {
	t.Parallel()
	s := setUpOne(t)
	was := s.rows(t)
	s.add(t)

	plan := s.moved(t, "")
	if !strings.Contains(plan, "second") {
		t.Errorf("the plan does not name the rulebook that comes: %s", plan)
	}
	now := s.rows(t)
	if len(now) != 2 || now[1].Release != "second" || now[1].Version != "1.1.0" ||
		now[0].Version != was[0].Version || now[0].Fingerprint != was[0].Fingerprint {
		t.Errorf("the lock's rows are %+v, were %+v", now, was)
	}
	if was[0].Source != "" || len(now) == 2 && (now[0].Source == "" || now[1].Source != secondFrom) {
		t.Errorf("a source is written in a lock of several rulebooks only: %+v, was %+v", now, was)
	}
}

// TestAnUpgradeTakesOutARulebookTakenFromThePin: an entry taken out of the pin,
// the first one too, is planned by upgrade, and at the yes the lock holds the
// one that stays as it did. Risk: check fails with upgrade-owed and no command
// gets the project out of it.
func TestAnUpgradeTakesOutARulebookTakenFromThePin(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		gone  string
		stays int
		at    int
	}{
		"the second": {"second", 0, 1},
		"the first":  {"fixture-parent", 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			was := s.rows(t)
			s.repin(t, func(pin map[string]any) {
				pin["rulebooks"] = slices.Delete(pin["rulebooks"].([]any), tc.at, tc.at+1)
			})

			plan := s.moved(t, "")
			if !strings.Contains(plan, tc.gone) {
				t.Errorf("the plan does not name the rulebook that goes: %s", plan)
			}
			now := s.rows(t)
			if len(now) != 1 || now[0].Release != was[tc.stays].Release || now[0].Version != was[tc.stays].Version ||
				now[0].Fingerprint != was[tc.stays].Fingerprint {
				t.Errorf("the lock's rows are %+v, were %+v", now, was)
			}
		})
	}
}

// drop takes the entry at out of the pin.
func (s severalProject) drop(t *testing.T, at int) {
	t.Helper()
	s.repin(t, func(pin map[string]any) {
		pin["rulebooks"] = slices.Delete(pin["rulebooks"].([]any), at, at+1)
	})
}

// sourced writes source as the lock's row of release has it.
func (s severalProject) sourced(t *testing.T, row, source string) {
	t.Helper()
	lock := mustFile(t, s.w, s.root, ".gragas/lock.json")
	was := s.rows(t)
	at := slices.IndexFunc(was, func(r model.LockRulebook) bool { return r.Release == row })
	if at < 0 || was[at].Source == "" {
		t.Fatalf("the lock holds no source of %s: %s", row, lock)
	}
	old := `"source":"` + was[at].Source + `"`
	next := strings.Replace(lock, old, `"source":"`+source+`"`, 1)
	if next == lock {
		t.Fatalf("the lock does not read %s: %s", old, lock)
	}
	files := gitDir()
	for _, p := range []string{".gragas/pin.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	files[".gragas/lock.json"] = next
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, nil)
}

// TestALockRowsSourceIsReadOnlyForARulebookThatWentOut: the entry that stays is
// read where the pin names it, and the lock takes that source back. Risk: an
// edited lock turns a rulebook the project follows to another place.
func TestALockRowsSourceIsReadOnlyForARulebookThatWentOut(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	source := s.rows(t)[0].Source
	s.sourced(t, "fixture-parent", "https://gone.example/elsewhere")
	s.drop(t, 1)

	plan := s.moved(t, "")
	if strings.Contains(plan, "could not be read") {
		t.Errorf("the entry that stays was not read: %s", plan)
	}
	if now := s.rows(t); len(now) != 1 || now[0].Source != "" || source == "" {
		t.Errorf("a lock of one rulebook holds a source: %+v", now)
	}
}

// TestARulebookWhoseSourceIsGoneIsTakenOutByItsName: where neither the cache
// nor the row's source gives the release, the upgrade is refused until the
// rulebook is named, and then its plan says what it cannot name. Risk: a dead
// source stays in the project for good, or locked rules leave unsaid.
func TestARulebookWhoseSourceIsGoneIsTakenOutByItsName(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"a source that gives nothing": "https://gone.example/second",
		"no form a release has":       "second",
		"a source with other content": "https://other.example/second",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			// the other source is there, and holds no release 1.0.0
			s.releases(t, "https://gone.example/second", "9.0.0", secondBook(t))
			// and another holds a release of the row's version that is not the
			// one the row's fingerprint names
			other := secondBook(t)
			other.Rules[1].Statement += " Other."
			s.releases(t, "https://other.example/second", s.rows(t)[1].Version, other)
			s.sourced(t, "second", source)
			// a skip of a rule that stays does not stand in the way
			s.repin(t, func(pin map[string]any) { skipped("std.errors.2")(t, pin) })
			s.drop(t, 1)
			before := s.files(t)

			_, refused := s.upgrade(t, "")
			if refused == nil || !strings.Contains(said(refused), "could not be read") || !strings.Contains(said(refused), "--unread second") {
				t.Fatalf("not refused for the release that is not read: %+v", refused)
			}
			if s.files(t) != before {
				t.Errorf("a refused upgrade wrote")
			}
			plan := s.movedUnread(t, "second")
			if !strings.Contains(plan, "could not be read: its rules, locked ones among them, are not named") {
				t.Errorf("the plan passes over it: %s", plan)
			}
			if now := s.rows(t); len(now) != 1 || now[0].Release != "fixture-parent" {
				t.Errorf("the lock's rows are %+v", now)
			}
		})
	}
}

// setUpThree is a project set up on three rulebooks.
func setUpThree(t *testing.T) severalProject {
	t.Helper()
	w, root, f := twoRulebooks(t)
	const thirdFrom = "https://example.com/third.git"
	book := followedBook(t)
	book.Identity.Name = "third"
	book.Rules = slices.Clone(book.Rules)
	book.Rules[0].Statement += " Third."
	tree, _ := parentRelease(bookText(t, book))
	hash := w.SeedAnnotatedRelease(thirdFrom, "v1.0.0", "third", tree)
	w.CommitTip(thirdFrom, "README.md", "a rulebook\n")
	f.More = append(f.More, coreapi.FurtherRulebook{Rulebook: "third", Source: thirdFrom, Version: "1.0.0", ContentHash: hash})
	f.Parts = []string{"base", "std"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	seededRepo(w, root, nil)
	return severalProject{w: w, root: root}
}

// putFirst lists the second rulebook before the pin's others.
func (s severalProject) putFirst(t *testing.T) {
	t.Helper()
	s.repin(t, func(pin map[string]any) {
		entry := map[string]any{"name": "second", "source": secondFrom, "version": "1.1.0"}
		pin["rulebooks"] = append([]any{entry}, pin["rulebooks"].([]any)...)
	})
}

// TestCheckNamesUpgradeUnderANamesListThatCannotBeRead: every word quoted from
// the pin and the lock is hidden then, and the command is none of them. Risk:
// the message says to run a hidden word.
func TestCheckNamesUpgradeUnderANamesListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.drop(t, 0)
	s.w.SeedOutside("/names", "(\n")
	a := severalAsk(s.w)
	a.NamesFile = "/names"
	_, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
	if err == nil || !strings.Contains(err.Error(), "run gragas upgrade") {
		t.Fatalf("check says %v", err)
	}
	for _, name := range []string{"second", "fixture-parent"} {
		if strings.Contains(err.Error(), name) {
			t.Errorf("the name %s is shown: %v", name, err)
		}
	}
}

// TestCheckSendsAListWithTheSameOrOneOtherRulebookToThePin: the same
// rulebooks in another order, and one rulebook against another, are refused at
// the pin. Risk: upgrade is named for a list it does not take.
func TestCheckSendsAListWithTheSameOrOneOtherRulebookToThePin(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T) severalProject{
		"another order": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpSeveral(t)
			s.repin(t, func(pin map[string]any) { slices.Reverse(pin["rulebooks"].([]any)) })
			return s
		},
		"one other": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpOne(t)
			s.putFirst(t)
			s.drop(t, 1)
			return s
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := change(t)
			_, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", severalAsk(s.w))
			if err == nil || !strings.Contains(err.Error(), "put the pin back to fixture-parent") {
				t.Fatalf("check says %v", err)
			}
			line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
			if next := coreapi.ProjectNext(err, "gragas check", line); next != "edit .gragas/pin.json, then run gragas check" {
				t.Errorf("the line to type is %q", next)
			}
		})
	}
}

// TestCheckSendsAnEntryThatCameOrWentToUpgrade: check fails on a rulebook the
// pin added or took out, and its way out names gragas upgrade. Risk: the
// person is left with no command for the list they changed.
func TestCheckSendsAnEntryThatCameOrWentToUpgrade(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T) severalProject{
		"went": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpSeveral(t)
			s.drop(t, 1)
			return s
		},
		"came": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpOne(t)
			s.add(t)
			return s
		},
		"the first went, two stay": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpThree(t)
			s.drop(t, 0)
			return s
		},
		"the first went, one stays": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpSeveral(t)
			s.drop(t, 0)
			return s
		},
		"a new one is first": func(t *testing.T) severalProject {
			t.Helper()
			s := setUpOne(t)
			s.putFirst(t)
			return s
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := change(t)
			got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", severalAsk(s.w))
			// an entry the lock has no row of is not read, so check is not ready
			// there and says so in its error; one that went is a finding
			// a first entry that is not the lock's first is refused
			if name != "went" {
				if err == nil || !strings.Contains(err.Error(), "run gragas upgrade") {
					t.Fatalf("check says %v, %+v", err, got.Findings)
				}
				line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
				if next := coreapi.ProjectNext(err, "gragas check", line); next != "gragas upgrade" {
					t.Errorf("the line to type is %q", next)
				}
				_, ferr := coreapi.FetchPlanAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", coreapi.FetchAsk{})
				if ferr == nil || !strings.Contains(ferr.Error(), "run gragas upgrade") {
					t.Fatalf("fetch says %v", ferr)
				}
				if next := coreapi.ProjectNext(ferr, "gragas fetch", line); next != "gragas upgrade" {
					t.Errorf("the line to type after fetch is %q", next)
				}
				if _, r, err := s.askOn(t, s.w.Ports(), ""); refusedOr(r, err) != "" {
					t.Errorf("upgrade ends %q", refusedOr(r, err))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			owed := ofKind(got, model.GateUpgradeOwed)
			if len(owed) != 1 || !owed[0].Fails() || !strings.Contains(owed[0].Fix, "gragas upgrade") {
				t.Errorf("the findings owed are %+v, of %+v", owed, got.Findings)
			}
		})
	}
}

// TestTheRulesOfARulebookThatComesWaitAndLeaveWithIt: after the yes, the rules
// the added rulebook brings wait as new ones do, and once it is taken out no
// row of them stays. Risk: a rulebook taken in turns its rules on unasked, or
// one taken out leaves rows that no release stands for.
func TestTheRulesOfARulebookThatComesWaitAndLeaveWithIt(t *testing.T) {
	t.Parallel()
	s := boundOne(t)
	// the rule the second rulebook writes another way sets keys of its own
	bound := secondBook(t)
	limitedBook(&bound)
	ownKey(&bound)
	s.releases(t, secondFrom, "1.1.0", bound)
	s.w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
	s.add(t)
	s.moved(t, "")
	waits := func() []model.LockWait {
		t.Helper()
		var lock struct {
			Waits []model.LockWait `json:"waits"`
		}
		if err := json.Unmarshal([]byte(s.files(t)[1]), &lock); err != nil {
			t.Fatal(err)
		}
		return lock.Waits
	}
	came := waits()
	if len(came) == 0 {
		t.Fatalf("no rule of the rulebook that came waits: %s", s.files(t)[1])
	}
	for _, w := range came {
		if !strings.Contains(string(w.Rule), "second") || w.Held != nil {
			t.Errorf("a row that is no new rule of the rulebook that came: %+v", w)
		}
	}

	s.drop(t, 1)
	s.moved(t, "")
	if left := waits(); len(left) != 0 || strings.Contains(s.files(t)[1], "second") {
		t.Errorf("the rulebook taken out stays in the lock: %s", s.files(t)[1])
	}
}

// TestAnUpgradeRefusesARulebookThatSetsAToolAnotherWay: two settings that
// differ once an entry is added are refused before a file is written. Risk: a
// project is left on two rulebooks whose joined settings hold one of the two.
func TestAnUpgradeRefusesARulebookThatSetsAToolAnotherWay(t *testing.T) {
	t.Parallel()
	s := setUpOne(t)
	other := secondBook(t)
	other.Rules[3].Bindings = slices.Clone(other.Rules[3].Bindings)
	other.Rules[3].Bindings[0].Value = false
	s.releases(t, secondFrom, "1.2.0", other)
	s.addAt(t, "1.2.0")
	was := s.files(t)

	_, r, err := s.ask(t, "")
	if err == nil || !strings.Contains(err.Error(), "is set two ways") {
		t.Errorf("upgrade ends %q, %v", said(r), err)
	}
	if s.files(t) != was {
		t.Error("a file was written")
	}
}

// TestAWaitingRowOfARulebookThatStaysIsKept: a row that waits before the list
// changes waits after it, with its day and what it holds in force, also where
// one rulebook is left and the rule is named without it. Risk: taking a
// rulebook out turns a held setting on unasked.
func TestAWaitingRowOfARulebookThatStaysIsKept(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	next := secondBook(t)
	limitedBook(&next)
	ownKey(&next)
	next.Rules[1].Bindings[0].Value = int64(5)
	s.boundRelease(t, secondFrom, "1.1.0", next)
	s.moved(t, "second")
	was := s.lock(t).Waits
	if len(was) != 1 || was[0].Held == nil {
		t.Fatalf("the move left no row to keep: %+v", was)
	}

	s.drop(t, 0)
	s.moved(t, "")
	now := s.lock(t).Waits
	if len(now) != 1 || now[0].Key != was[0].Key || now[0].Since != was[0].Since || now[0].Held == nil ||
		was[0].Rule != "second:std.errors.2" || now[0].Rule != "std.errors.2" {
		t.Errorf("the rows are %+v, were %+v", now, was)
	}
}

// TestALineThatNamesWhatGoesRefusesTheListChange: a skip of a rule that goes,
// by its name in full or bare, and a level for the rulebook taken out refuse
// before a file is written. Risk: a line stays in the pin and reads as another
// rule, or as none.
func TestALineThatNamesWhatGoesRefusesTheListChange(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line func(t *testing.T, pin map[string]any)
		gone int
		says string
	}{
		"a rule with its rulebook":                  {skipped("second:std.errors.2"), 1, "which goes with the rulebook taken out"},
		"a bare id that would mean another rule":    {skipped("std.errors.2"), 0, "a move never changes what a line names"},
		"the name of the one rulebook that is left": {skipped("second:std.errors.2"), 0, "a project of one rulebook names its rules without the rulebook"},
		"a level for the rulebook": {func(_ *testing.T, pin map[string]any) {
			pin["level"] = []any{map[string]any{"for": "book:second", "is": "warn"}}
		}, 1, "which the project does not follow"},
		"a prefer of the rulebook": {func(_ *testing.T, pin map[string]any) {
			pin["prefer"] = []any{"second"}
		}, 1, "prefer 1 must be the name of a rulebook the pin lists"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.repin(t, func(pin map[string]any) {
				c.line(t, pin)
				pin["rulebooks"] = slices.Delete(pin["rulebooks"].([]any), c.gone, c.gone+1)
			})
			was := s.files(t)
			_, r, err := s.ask(t, "")
			if got := refusedOr(r, err); !strings.Contains(got, c.says) {
				t.Fatalf("not refused for the line: %q", got)
			}
			if s.files(t) != was {
				t.Error("a refused upgrade wrote")
			}
		})
	}
}

// TestALineThatNamesWhatStaysGoesDownToOneRulebook: a skip of a rule of the
// rulebook that stays is planned with the list, bare or with its name. Risk: a
// project cannot take a rulebook out while it skips any rule.
func TestALineThatNamesWhatStaysGoesDownToOneRulebook(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]int{"the first stays": 1, "the second stays": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.repin(t, func(pin map[string]any) {
				skipped("std.errors.2")(t, pin)
				pin["rulebooks"] = slices.Delete(pin["rulebooks"].([]any), gone, gone+1)
			})
			_, r, err := s.ask(t, "")
			got := refusedOr(r, err)
			// bare, the id was the first's: it stays the first's, and would be the second's
			if (gone == 1) != (got == "") || gone == 0 && !strings.Contains(got, "a move never changes what a line names") {
				t.Errorf("refused: %q", got)
			}
		})
	}
}

// TestALineOfOneRulebookStaysWhenAnotherComes: a skip written before the
// project takes a second rulebook still means the same rule, and one of a rule
// the two share is refused, since it would count for the second's too. Risk: a
// project cannot add a rulebook while it skips any rule, or a skip reaches a
// rulebook nobody wrote it for.
func TestALineOfOneRulebookStaysWhenAnotherComes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ rule, says string }{
		"a rule the two differ in": {"std.errors.2", ""},
		"a rule the two share":     {"std.errors.1", "a move never changes what a line names"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpOne(t)
			s.repin(t, func(pin map[string]any) { skipped(c.rule)(t, pin) })
			s.add(t)
			_, r, err := s.ask(t, "")
			if got := refusedOr(r, err); c.says == "" && got != "" || !strings.Contains(got, c.says) {
				t.Errorf("refused: %q", got)
			}
		})
	}
}

func skipped(rule string) func(*testing.T, map[string]any) {
	return func(_ *testing.T, pin map[string]any) {
		pin["skip"] = []any{map[string]any{"rule": rule, "reason": "ours says the other"}}
	}
}

// TestThePlanNamesTheLockedRulesThatGo: the plan names the rules that leave
// with a rulebook and, apart, those that were locked. Risk: a locked rule
// leaves the project and the yes does not say so.
func TestThePlanNamesTheLockedRulesThatGo(t *testing.T) {
	t.Parallel()
	same := func(_ int, tree map[string]string) map[string]string { return tree }
	s := setUpSeveralOf(t, same, func(b *model.Book) { b.Identity.Lock = []string{string(b.Rules[1].ID)} })
	s.drop(t, 1)
	plan := s.moved(t, "")
	for _, want := range []string{"the rules that go with it: second:std.errors.2", "locked among them: second:std.errors.2"} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan does not say %q: %s", want, plan)
		}
	}
}

// TestAListThatSaysMoreThanOneThingIsRefused: two entries changed, a release
// moved beside them, a version named and --unread for nothing are refused. Risk:
// one yes moves more than the plan was made to say.
func TestAListThatSaysMoreThanOneThingIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		edit  func(pin map[string]any)
		asked func(*coreapi.UpgradeAsk)
		says  string
	}{
		"one in and one out": {func(pin map[string]any) {
			pin["rulebooks"].([]any)[1] = map[string]any{"name": "third", "source": secondFrom, "version": "1.0.0"}
		}, func(*coreapi.UpgradeAsk) {}, "differ by more than one rulebook"},
		"a version named": {dropSecond, func(a *coreapi.UpgradeAsk) { a.Version = "1.1.0" }, "takes no release of another"},
		"a stayer moved": {func(pin map[string]any) {
			dropSecond(pin)
			pin["rulebooks"].([]any)[0].(map[string]any)["version"] = "1.0.0"
		}, func(*coreapi.UpgradeAsk) {}, "names release 1.0.0 of fixture-parent"},
		"unread for nothing": {dropSecond, func(a *coreapi.UpgradeAsk) { a.Unread = "second" }, "no rulebook taken out"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.repin(t, c.edit)
			was := s.files(t)
			_, r, err := s.askOn(t, s.w.Ports(), "", c.asked)
			if got := refusedOr(r, err); !strings.Contains(got, c.says) {
				t.Errorf("upgrade ends %q", got)
			}
			if s.files(t) != was {
				t.Error("a file was written")
			}
		})
	}
}

func dropSecond(pin map[string]any) {
	pin["rulebooks"] = pin["rulebooks"].([]any)[:1]
}

// TestAPackagesLevelForTheRulebookTakenOutRefuses: a level a package writes for
// a rulebook the list drops is refused at its line. Risk: the line stays and is
// for no rulebook.
func TestAPackagesLevelForTheRulebookTakenOutRefuses(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.drop(t, 1)
	files := gitDir()
	for _, p := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	files["svc/.gragas/pin.json"] = `{"format": 1, "level": [{"for": "book:second", "is": "warn"}]}` + "\n"
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, map[string]string{"svc/.gragas/pin.json": files["svc/.gragas/pin.json"]})
	was := s.files(t)

	_, r, err := s.ask(t, "")
	if got := refusedOr(r, err); !strings.Contains(got, "svc/.gragas/pin.json:1: a level's for names the rulebook second") {
		t.Errorf("upgrade ends %q", got)
	}
	if s.files(t) != was {
		t.Error("a file was written")
	}
}

// refusedOr is what a run that was to be refused says, refused or not ready.
func refusedOr(r *model.Refusal, err error) string {
	if err != nil {
		return err.Error()
	}
	return said(r)
}

// TestARulebookThatComesAsksTheYesForItsPublisher: a check the added rulebook
// ships asks for its publisher, the yes writes it to the pin, and without the
// yes nothing is written. Risk: a stranger's code arrives with a rulebook and
// nobody was asked.
func TestARulebookThatComesAsksTheYesForItsPublisher(t *testing.T) {
	t.Parallel()
	s := setUpOne(t)
	book := secondBook(t)
	book.Identity.Version = "1.2.0"
	tree, _ := parentRelease(bookText(t, book))
	s.w.SeedAnnotatedRelease(secondFrom, "v1.2.0", "second", withChecks(t, tree, bookCheck{name: "no-dots", publisher: "birch", text: "b"}))
	s.addAt(t, "1.2.0")
	was := s.files(t)

	ch, r, err := s.ask(t, "")
	if r != nil || err != nil {
		t.Fatalf("got %s, %v; want a plan", said(r), err)
	}
	if why, next, _ := ch.Unanswered(); why == "" || next != "gragas upgrade --apply --publisher birch" {
		t.Errorf("the way on is %q for %q", next, why)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Refused || s.files(t) != was {
		t.Errorf("applied without the yes it ended %+v", out)
	}

	ch, r, err = s.askOn(t, s.w.Ports(), "", func(a *coreapi.UpgradeAsk) { a.Publishers = []string{"birch"} })
	if r != nil || err != nil {
		t.Fatalf("got %s, %v; want a plan", said(r), err)
	}
	yesTo(t, ch)
	var pin struct {
		Rulebooks []struct {
			Name       string   `json:"name"`
			Publishers []string `json:"publishers"`
		} `json:"rulebooks"`
	}
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	if e := pin.Rulebooks; len(e) != 2 || len(e[0].Publishers) != 0 || !slices.Equal(e[1].Publishers, []string{"birch"}) {
		t.Errorf("the pin's entries name the publishers %+v", e)
	}
}

// TestNothingOfARulebookTakenOutStaysInAPlacedPreset: a tool that only the
// rulebook taken out ships has its placed file taken away, in the folder and in
// the lock, and the file both rulebooks place stays. Risk: a tool goes on
// reading the settings of a rulebook the project no longer holds.
func TestNothingOfARulebookTakenOutStaysInAPlacedPreset(t *testing.T) {
	t.Parallel()
	const its, shared = ".gragas/presets/other/standin.conf", ".gragas/presets/standin/standin.conf"
	s := boundSeveral(t, func(i int, tree map[string]string) {
		if i == 1 {
			shipsPlugin(t, tree, "other", places)
			// its own rule is checked by that tool
			own := regexp.MustCompile(`("tool":\s*)"standin"([^{}]*"max-own")`)
			if !own.MatchString(tree[format.RulebookFile]) {
				t.Fatalf("no binding of max-own to move: %s", tree[format.RulebookFile])
			}
			tree[format.RulebookFile] = own.ReplaceAllString(tree[format.RulebookFile], `${1}"other"${2}`)
			tree["presets/other/standin.conf"] = placedText
		}
	})
	if got := mustFile(t, s.w, s.root, its); !strings.Contains(got, "max-own") {
		t.Fatalf("the file of the second rulebook is not placed: %q", got)
	}
	s.drop(t, 1)
	s.moved(t, "")
	if _, err := s.w.Ports().Tree.ReadWithin(s.root, its, 1<<20, port.SoleName); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file of the rulebook taken out is still there: %v", err)
	}
	if lock := s.files(t)[1]; strings.Contains(lock, "other") {
		t.Errorf("the lock still holds the rulebook taken out: %s", lock)
	}
	mustFile(t, s.w, s.root, shared)
}

package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// goneFirst drops the first rulebook, with the lock's source of it leading where
// its release is not.
func (s severalProject) goneFirst(t *testing.T) {
	t.Helper()
	s.gone(t, 0)
}

// gone is goneFirst of the rulebook at.
func (s severalProject) gone(t *testing.T, at int) {
	t.Helper()
	const nowhere = "https://gone.example/first"
	s.releases(t, nowhere, "9.0.0", followedBook(t))
	s.drop(t, at)
	files := gitDir()
	for _, p := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	for _, f := range s.lock(t).Tools {
		files[f.Path] = mustFile(t, s.w, s.root, f.Path)
	}
	source := s.rows(t)[at].Source
	if source == "" {
		t.Fatalf("the lock holds no source: %s", files[".gragas/lock.json"])
	}
	files[".gragas/lock.json"] = strings.Replace(files[".gragas/lock.json"], `"source":"`+source+`"`, `"source":"`+nowhere+`"`, 1)
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, nil)
}

// with writes file into the project, tracked, beside what it holds.
func (s severalProject) with(t *testing.T, file, text string) {
	t.Helper()
	files := gitDir()
	for _, p := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	files[file] = text
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, map[string]string{file: text})
}

func unreadFirst(a *coreapi.UpgradeAsk) { a.Unread = "fixture-parent" }

// refuses asks for the upgrade and wants it refused with says, nothing written.
func (s severalProject) refuses(t *testing.T, asked func(*coreapi.UpgradeAsk), says string) {
	t.Helper()
	was := s.files(t)
	_, r, err := s.askOn(t, s.w.Ports(), "", asked)
	if got := refusedOr(r, err); !strings.Contains(got, says) {
		t.Errorf("upgrade ends %q, want %q", got, says)
	}
	if s.files(t) != was {
		t.Error("a file was written")
	}
}

// TestALineThatMayNameTheUnreadFirstRulebookRefuses: with the first rulebook's
// release unread, an id alone that the next one has, and that one's own name in
// a line, are refused. Risk: the line reads as another rule, unsaid.
func TestALineThatMayNameTheUnreadFirstRulebookRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ rule, says string }{
		"an id alone":               {"std.errors.2", "the id alone may have been its rule"},
		"the name of the next book": {"second:std.errors.2", "that rulebook comes first now"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.repin(t, func(pin map[string]any) { skipped(c.rule)(t, pin) })
			s.goneFirst(t)
			s.refuses(t, unreadFirst, c.says)
		})
	}
}

// TestAnIDWrittenOutsideThePinRefusesWhenTheFirstRulebookGoes: a comment, an
// exemption and a package's take that name an id alone are refused where it
// would be the next rulebook's rule. Risk: an exemption or a skip passes over to
// a rule nobody wrote it for.
func TestAnIDWrittenOutsideThePinRefusesWhenTheFirstRulebookGoes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, text, says string }{
		"a comment":      {"main.go", "package main //nolint:a // std.errors.2\n", "the comment on line 1 of main.go names std.errors.2"},
		"an exemption":   {project.ExemptionsFile, `{"exemptions":[{"rule":"std.errors.2","reason":"r","owner":"o","expires":"2027-01-31"}]}`, "a row of " + project.ExemptionsFile + " names std.errors.2"},
		"a package take": {"svc/.gragas/pin.json", `{"format": 1, "take": [{"rule": "std.errors.2"}]}` + "\n", "of svc/.gragas/pin.json names std.errors.2"},
	} {
		for read, ask := range map[string]func(*coreapi.UpgradeAsk){"read": func(*coreapi.UpgradeAsk) {}, "unread": unreadFirst} {
			t.Run(name+", "+read, func(t *testing.T) {
				t.Parallel()
				asked := ask
				var s severalProject
				if name == "a comment" {
					// comments are read where a rule of the release binds a tool
					s = boundSeveral(t)
					plain := asked
					asked = func(a *coreapi.UpgradeAsk) {
						plain(a)
						a.Project.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
					}
				} else {
					s = setUpSeveral(t)
				}
				if name == "a package take" {
					s.repin(t, func(pin map[string]any) {
						for _, e := range pin["rulebooks"].([]any) {
							e.(map[string]any)["take"] = []any{map[string]any{"rule": "std.errors.3"}}
						}
					})
				}
				if read == "read" {
					s.drop(t, 0)
				} else {
					s.goneFirst(t)
				}
				s.with(t, c.file, c.text)
				s.refuses(t, asked, c.says)
			})
		}
	}
}

// waitingSecond is a project whose second rulebook has a held change waiting.
func waitingSecond(t *testing.T) (severalProject, model.LockWait) {
	t.Helper()
	s := boundSeveral(t)
	next := secondBook(t)
	limitedBook(&next)
	ownKey(&next)
	next.Rules[1].Bindings[0].Value = int64(5)
	s.boundRelease(t, secondFrom, "1.1.0", next)
	s.moved(t, "second")
	was := s.lock(t).Waits
	if len(was) != 1 || was[0].Held == nil || was[0].Rule != "second:std.errors.2" {
		t.Fatalf("the move left no row to keep: %+v", was)
	}
	return s, was[0]
}

// TestAWaitingRowStaysWhenTheUnreadFirstRulebookGoes: a held change of the
// rulebook that stays keeps waiting, under its new name. Risk: taking out a
// rulebook whose source is gone turns the stayer's held setting on unasked.
func TestAWaitingRowStaysWhenTheUnreadFirstRulebookGoes(t *testing.T) {
	t.Parallel()
	s, was := waitingSecond(t)
	s.goneFirst(t)
	s.movedUnread(t, "fixture-parent")
	now := s.lock(t).Waits
	if len(now) != 1 || now[0].Rule != "std.errors.2" || now[0].Key != was.Key || now[0].Since != was.Since || now[0].Held == nil {
		t.Errorf("the rows are %+v, were %+v", now, was)
	}
}

// TestAWaitingRowThatMayBeSharedRefusesTheUnreadFirstRulebook: a row at an id
// alone that the next rulebook has too cannot be told apart. Risk: it is dropped
// and what it holds back comes into force.
func TestAWaitingRowThatMayBeSharedRefusesTheUnreadFirstRulebook(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	next := followedBook(t)
	limitedBook(&next)
	// a setting the first rulebook alone gains, of a rule whose id both have
	next.Rules[1].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "max-first", Value: int64(10), Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
	s.boundRelease(t, bookFrom, "1.1.0", next)
	s.moved(t, "fixture-parent")
	if was := s.lock(t).Waits; len(was) != 1 || was[0].Rule != "std.errors.2" {
		t.Fatalf("the move left no bare row: %+v", was)
	}
	s.goneFirst(t)
	s.refuses(t, unreadFirst, "which the rulebook that could not be read may share")
}

// TestTheContentHashHoldsTheRulebookThatComes: a hash that is not the added
// release's refuses, and one given where a rulebook goes refuses. Risk: the line
// a plan prints binds nothing.
func TestTheContentHashHoldsTheRulebookThatComes(t *testing.T) {
	t.Parallel()
	hash := func(a *coreapi.UpgradeAsk) { a.ContentHash = "sha256:" + strings.Repeat("0", 64) }
	t.Run("another release's", func(t *testing.T) {
		t.Parallel()
		s := setUpOne(t)
		s.add(t)
		s.refuses(t, hash, "hash")
	})
	t.Run("where one goes", func(t *testing.T) {
		t.Parallel()
		s := setUpSeveral(t)
		s.drop(t, 1)
		s.refuses(t, hash, "takes a rulebook out")
	})
}

// TestARulebookAddedAtAWithdrawnReleaseRefuses: a release its source withdraws
// is not taken in. Risk: a project is set on a release known to be bad.
func TestARulebookAddedAtAWithdrawnReleaseRefuses(t *testing.T) {
	t.Parallel()
	s := setUpOne(t)
	s.w.CommitTip(secondFrom, "withdrawn.json", jsonLine(`{"format":1,"withdrawn":[{"release":"1.1.0","reason":"a rule that refuses good code","date":"2026-11-01"}]}`))
	s.add(t)
	s.refuses(t, func(*coreapi.UpgradeAsk) {}, "release 1.1.0 is withdrawn")
}

// TestUnreadWhereNoRulebookGoesRefuses: --unread on an unchanged list is not
// passed over. Risk: a person believes a rulebook went out.
func TestUnreadWhereNoRulebookGoesRefuses(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.refuses(t, func(a *coreapi.UpgradeAsk) { a.Unread, a.Rulebook = "second", "second" }, "takes no rulebook out")
}

// TestThePlanNamesTheSharedRulesThatLoseTheirLock: a rule both rulebooks have,
// locked by the one that goes alone, is named. Risk: it stays in the project and
// is locked no more, unsaid.
func TestThePlanNamesTheSharedRulesThatLoseTheirLock(t *testing.T) {
	t.Parallel()
	same := func(_ int, tree map[string]string) map[string]string { return tree }
	s := setUpSeveralOf(t, same, func(b *model.Book) { b.Identity.Lock = []string{string(b.Rules[0].ID)} })
	s.drop(t, 1)
	plan := s.moved(t, "")
	if want := "are locked no more, as only second locked them: std.errors.1"; !strings.Contains(plan, want) {
		t.Errorf("the plan does not say %q: %s", want, plan)
	}
}

// TestABareWaitingRowGoesWithTheUnreadFirstRulebookWhereTheNextHasItsOwn: both
// have the setting and each a row of its own, so the bare one is of the rulebook
// taken out. Risk: a rulebook whose source is gone cannot be taken out at all.
func TestABareWaitingRowGoesWithTheUnreadFirstRulebookWhereTheNextHasItsOwn(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	next := followedBook(t)
	limitedBook(&next)
	next.Rules[2].Bindings[0].Value = int64(5)
	s.boundRelease(t, bookFrom, "1.1.0", next)
	s.moved(t, "fixture-parent")
	if was := s.lock(t).Waits; len(was) != 2 {
		t.Fatalf("the move left no row of each: %+v", was)
	}
	s.goneFirst(t)
	s.movedUnread(t, "fixture-parent")
	// what waited was the change of the rulebook taken out, so no row is left
	if now := s.lock(t).Waits; len(now) != 0 {
		t.Errorf("the rows are %+v", now)
	}
}

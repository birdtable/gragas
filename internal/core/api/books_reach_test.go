package coreapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestAnAnswerIsForTheProjectTheCommandRunsIn: a project below the one that
// moves is on the same two rulebooks. The answer the command gives, by a flag
// or at the terminal, is written in the outer pin alone, and a project below
// that has no such setting does not end the run. Risk: a looser value holds
// below with a reason nobody gave for it, or the move is refused over a flag.
func TestAnAnswerIsForTheProjectTheCommandRunsIn(t *testing.T) {
	t.Parallel()
	const why = "the outer one alone"
	chosen := &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.4", Reason: why}}}
	asIs := func(_ int, tree map[string]string) map[string]string { return tree }
	for name, c := range map[string]struct {
		answers *coreapi.BookAnswers
		// apart is whether the project below follows a rule of the setting
		apart bool
	}{
		"chosen, both set two ways":     {chosen, true},
		"chosen, below sets one way":    {chosen, false},
		"preferred, both set two ways":  {&coreapi.BookAnswers{Prefer: []string{"second"}}, true},
		"asked, both set two ways":      {nil, true},
		"asked, below sets one way too": {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// a project below a relative root is left alone
			s := setUpSeveralAt(t, "/repo", asIs)
			was := s.files(t)
			pin := was[0]
			if !c.apart {
				pin = strings.Replace(strings.Replace(pin, `"part:std"`, `"part:base"`, 1), `"part:base",`, ``, 1)
			}
			s.holds(t, "", nil, below("apps/web", map[string]string{".gragas/pin.json": pin, ".gragas/lock.json": was[1],
				".gragas/history.jsonl": mustFile(t, s.w, s.root, ".gragas/history.jsonl")}))
			s.apart(t, "1.1.0")
			s.ranked()
			asks := 0
			answers := &coreapi.BookAnswers{Prefer: []string{"second"}, Ask: func(_ context.Context, q coreapi.BookQuestion) (coreapi.BookChoice, error) {
				asks++
				at := slices.IndexFunc(q.Sides, func(b coreapi.BookSide) bool { return b.Book == "second" })
				return coreapi.BookChoice{Book: "second", Rule: q.Sides[at].Rule, Reason: why}, nil
			}}
			if c.answers != nil {
				given := *c.answers
				answers = &given
			}
			if ends := s.movedAbove(t, answers); ends != "" {
				t.Fatalf("the move ends %q", ends)
			}
			inner := mustFile(t, s.w, s.root, "apps/web/.gragas/pin.json")
			if strings.Contains(inner, why) || strings.Contains(inner, `"prefer"`) || !strings.Contains(inner, "1.1.0") {
				t.Errorf("the pin of the project below: %s", inner)
			}
			if c.answers == nil && asks != 1 {
				t.Errorf("asked %d times", asks)
			}
		})
	}
}

// movedAbove is the upgrade of the second rulebook of a project with one below
// it, answered with answers: what it ends with, "" where it is applied.
func (s severalProject) movedAbove(t *testing.T, answers *coreapi.BookAnswers) string {
	t.Helper()
	p := s.w.Ports()
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	p.Tree = belowTree{p.Tree, s.root}
	a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
	a.Books = answers
	ch, r, err := coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "nested"},
		coreapi.UpgradeAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Rulebook: "second", Project: a})
	if err != nil || r != nil {
		return strings.TrimSpace(said(r) + " " + errText(err))
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		return string(done.Word) + " " + said(done.Refusal)
	}
	return ""
}

// belowTree opens a folder below the project's root as that root, as the store
// keeps no plugins of a folder below.
type belowTree struct {
	port.Tree
	root model.Root
}

func (b belowTree) OpenIn(root model.Root, dir string) (model.Root, error) {
	if root == b.root && dir == "apps/web" {
		return root, nil
	}
	return b.Tree.OpenIn(root, dir)
}

// TestAnAnswerOverATightenedSettingStands: a rulebook tightens its own rule, and
// the line is written over the value that stands. check reads the line against
// that value. Risk: the answer is out of date as soon as it is written, and
// the setting can't be answered.
func TestAnAnswerOverATightenedSettingStands(t *testing.T) {
	t.Parallel()
	for name, tightens := range map[string]bool{"one rule gives it": false, "a rule tightens it": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			book := secondBook(t)
			limitedBook(&book)
			ownKey(&book)
			book.Rules = slices.Clone(book.Rules)
			key := book.Rules[3].Bindings[0].Key
			stands := atTen(key)
			stands.Value = int64(15)
			if tightens {
				loose := atTen(key)
				loose.Value = int64(20)
				book.Rules[2].Bindings = append(slices.Clone(book.Rules[2].Bindings), loose)
				stands.Tightens = book.Rules[2].ID
			}
			book.Rules[3].Bindings = []model.Binding{stands}
			s.boundRelease(t, secondFrom, "1.1.0", book)
			if _, why := s.answered(t, "tight", &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: book.Rules[3].ID, Reason: "ours"}}}); why != "" {
				t.Fatalf("the move ends %q", why)
			}
			s.holds(t, "", nil, nil)
			a := severalAsk(s.w)
			a.Files.Manifest = ".gragas/manifest.json"
			a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
			got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range got.Exempt {
				if strings.Contains(row, "no more") {
					t.Errorf("the line just written: %s", row)
				}
			}
		})
	}
}

// TestALineThatLeavesARuleOutAfterAMoveKeepsTheRows: a branch moves one
// rulebook over a setting both set and then leaves a rule of it out, by a skip
// or a take. The rows are held to the merge base as its own pin reads it. Risk:
// check is red on the lock that upgrade wrote.
func TestALineThatLeavesARuleOutAfterAMoveKeepsTheRows(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*testing.T, severalProject){
		"as the move wrote it": func(*testing.T, severalProject) {},
		"the stricter rule skipped": func(t *testing.T, s severalProject) {
			t.Helper()
			s.skips(t, "second:std.errors.4")
		},
		"the looser rule skipped": func(t *testing.T, s severalProject) {
			t.Helper()
			s.skips(t, "std.errors.4")
		},
		"the looser rule not taken": func(t *testing.T, s severalProject) {
			t.Helper()
			s.takesNot(t, "std.errors.4")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			at := func(value int64) func(*model.Book) {
				return func(b *model.Book) {
					b.Rules = slices.Clone(b.Rules)
					b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
					b.Rules[3].Bindings[0].Value = value
					b.Rules[3].Statement += " Apart."
				}
			}
			s.movedTo(t, 1, "1.1.0", at(5))
			for _, w := range slices.Clone(s.lock(t).Waits) {
				if slices.ContainsFunc(s.lock(t).Waits, func(l model.LockWait) bool { return l.Rule == w.Rule }) {
					s.raised(t, w.Rule)
				}
			}
			was := s.movedTo(t, 0, "1.1.0", at(3))
			leave(t, s)
			s.waitsChecked(t, was)
			lock := s.lock(t)
			for i := range lock.Waits {
				if lock.Waits[i].Waiting.Value != nil {
					lock.Waits[i].Waiting.Value = int64(7)
				}
			}
			s.writeLock(t, lock)
			// what a row waits for is worked out today, so this decides nothing
			s.waitsChecked(t, was)
		})
	}
}

// TestExplainReadsTheValueThatHoldsOfTwoRulebooks: the index explain reads an
// observation against has, for a setting two rulebooks set two ways, the value
// the built file has, and is made again once a line of the pin chooses another.
// Risk: a project is told its entry is as set, or stricter, against a value
// that does not hold.
func TestExplainReadsTheValueThatHoldsOfTwoRulebooks(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	const key = "max-std.errors.4"
	s.movedTo(t, 1, "1.1.0", func(b *model.Book) {
		b.Rules = slices.Clone(b.Rules)
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = int64(5)
		b.Rules[3].Statement += " Apart."
	})
	a := severalAsk(s.w)
	a.Files.Manifest = ".gragas/manifest.json"
	a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
		Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	s.w.Seed("/kept", nil)
	file := "cache/explain/" + digest.Hex([]byte(s.root))
	s.w.Instant(time.Unix(1_800_000_000, 0))
	read := func() []float64 {
		t.Helper()
		if _, err := coreapi.ExplainProject(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", []string{"std.errors.4"}, a); err != nil {
			t.Fatal(err)
		}
		text, _ := s.w.File("/kept", file)
		// the cache is read back as a file of this machine
		s.w.SeedOutside(path.Join("/kept", file), text)
		var values []float64
		var walk func(any)
		walk = func(v any) {
			switch v := v.(type) {
			case []any:
				for _, x := range v {
					walk(x)
				}
			case map[string]any:
				if n, ok := v["value"].(float64); ok && v["key"] == key {
					values = append(values, n)
				}
				for _, x := range v {
					walk(x)
				}
			}
		}
		var kept any
		if err := json.Unmarshal([]byte(text[strings.Index(text, "{"):]), &kept); err != nil {
			t.Fatalf("the kept index %q: %v", text, err)
		}
		walk(kept)
		return values
	}
	if got := read(); !slices.Equal(got, []float64{5, 5}) {
		t.Errorf("with no line the index holds %v, want the stricter, 5", got)
	}
	first, _ := s.w.File("/kept", file)
	s.w.Instant(time.Unix(1_800_000_100, 0))
	read()
	if again, _ := s.w.File("/kept", file); again != first {
		t.Fatalf("a second explain wrote the index again, so it is never warm:\n%s\nwas\n%s", again, first)
	}
	s.holds(t, "change", []map[string]any{{
		"rule": "std.errors.4", "tool": "standin", "key": key, "value": 10, "reason": "ours",
		"over": []map[string]any{{"book": "fixture-parent", "value": 10}, {"book": "second", "value": 5}},
	}}, nil)
	if got := read(); !slices.Equal(got, []float64{10, 10}) {
		t.Errorf("with a line that chooses 10 the index holds %v", got)
	}
}

// settingBoundAt gives the fourth rule of a book the value, in words of its own.
func settingBoundAt(value any) func(*model.Book) {
	return func(b *model.Book) {
		b.Rules = slices.Clone(b.Rules)
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = value
		b.Rules[3].Statement += fmt.Sprintf(" Apart at %v.", value)
	}
}

// apartAt is a project whose merge base has 10 of the first rulebook and 5 of
// the second, with no line.
func apartAt(t *testing.T) severalProject {
	t.Helper()
	s := boundSeveral(t)
	s.movedTo(t, 1, "1.1.0", settingBoundAt(int64(5)))
	raisedAll(t, s)
	return s
}

// TestALineWrittenBeforeAMoveKeepsTheRows: a branch writes a line that leaves
// a rule out or answers a setting, or takes one out, and then moves a rulebook.
// The upgrade reads the release it holds by the pin it finds, so a row stands
// where it fits that or the merge base's own pin. Risk: check is red on the
// lock that upgrade wrote, or takes a row no upgrade writes.
func TestALineWrittenBeforeAMoveKeepsTheRows(t *testing.T) {
	t.Parallel()
	const key = "max-std.errors.4"
	moved := func(t *testing.T, s severalProject, line func()) [2]string {
		t.Helper()
		was := s.files(t)
		line()
		s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
		return was
	}
	for name, c := range map[string]func(*testing.T) (severalProject, [2]string){
		"the stricter rule skipped": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			return s, moved(t, s, func() { s.skips(t, "second:std.errors.4") })
		},
		"the looser rule skipped": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			return s, moved(t, s, func() { s.skips(t, "std.errors.4") })
		},
		"the looser rule not taken": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			return s, moved(t, s, func() { s.takesNot(t, "std.errors.4") })
		},
		"the base's skip taken out": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			s.skips(t, "second:std.errors.4")
			return s, moved(t, s, func() { s.unholds(t, "skip") })
		},
		"a line over the looser value": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			over := []any{map[string]any{"book": "fixture-parent", "value": 10}, map[string]any{"book": "second", "value": 5}}
			return s, moved(t, s, func() {
				s.holds(t, "change", []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": key, "value": 10, "reason": "ours", "over": over}}, nil)
			})
		},
		"a line turned over a setting with no ranking": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := chosenMode(t, "b")
			was := s.files(t)
			s.holds(t, "change", modeLine("a"), nil)
			s.movedTo(t, 0, "1.2.0", moded("b", "Moved"))
			return s, was
		},
		"the line taken out after the move": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := chosenMode(t, "a")
			was := s.movedTo(t, 0, "1.2.0", moded("b", "Moved"))
			s.unholds(t, "change")
			return s, was
		},
		"the base's skip taken out, of a rule of two entries": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := boundSeveral(t)
			s.movedTo(t, 1, "1.1.0", func(b *model.Book) { settingBoundAt(int64(5))(b); moded("a", "Theirs")(b) })
			raisedAll(t, s)
			s.skips(t, "second:std.errors.4")
			return s, moved(t, s, func() { s.unholds(t, "skip") })
		},
		"a skip between two moves": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			was := s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			s.skips(t, "second:std.errors.4")
			s.movedTo(t, 1, "1.2.0", settingBoundAt(int64(2)))
			return s, was
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, was := c(t)
			s.waitsChecked(t, was)
			lock := s.lock(t)
			i := slices.IndexFunc(lock.Waits, func(w model.LockWait) bool { return (w.Key == key || w.Key == "mode") && w.Held != nil })
			// the looser rule left out has nothing held: the other stands as it was
			if i < 0 && strings.HasPrefix(name, "the looser rule") {
				return
			}
			if i < 0 {
				t.Fatalf("no row holds %s: %+v", key, lock.Waits)
			}
			for what, held := range map[string]model.LockSetting{
				"off":                       {Severity: model.SeverityOff},
				"a value neither pin gives": {Severity: model.SeverityError, Value: int64(7)},
			} {
				changed := s.lock(t)
				changed.Waits[i].Held = &held
				s.writeLock(t, changed)
				if found, unchecked := s.checked(t, was); !foundOn(found, changed.Waits[i].Rule) {
					t.Errorf("a row held by hand at %s: %+v; not checked: %+v", what, found, unchecked)
				}
				s.writeLock(t, lock)
			}
			changed := s.lock(t)
			changed.Waits[i].Held = nil
			s.writeLock(t, changed)
			if found, unchecked := s.checked(t, was); !foundOn(found, changed.Waits[i].Rule) {
				t.Errorf("a row whose held setting was taken out by hand: %+v; not checked: %+v", found, unchecked)
			}
		})
	}
}

// moded gives the fourth rule of a book a key with no ranking, at mode.
func moded(mode, words string) func(*model.Book) {
	return func(b *model.Book) {
		binding := atTen("mode")
		binding.Value = mode
		b.Rules = slices.Clone(b.Rules)
		b.Rules[3].Bindings = append(slices.Clone(b.Rules[3].Bindings), binding)
		b.Rules[3].Statement += " " + words + "."
	}
}

// raisedAll raises each rule that waits, once.
func raisedAll(t *testing.T, s severalProject) {
	t.Helper()
	for _, w := range s.lock(t).Waits {
		if slices.ContainsFunc(s.lock(t).Waits, func(l model.LockWait) bool { return l.Rule == w.Rule }) {
			s.raised(t, w.Rule)
		}
	}
}

// modeLine is the line of change that chooses mode over a of the first
// rulebook and b of the second.
func modeLine(mode string) []any {
	return []any{map[string]any{"rule": "second:std.errors.4", "tool": "standin", "key": "mode", "value": mode, "reason": "ours",
		"over": []any{map[string]any{"book": "fixture-parent", "value": "a"}, map[string]any{"book": "second", "value": "b"}}}}
}

// chosenMode is a project whose two rulebooks set a setting with no ranking to
// a and to b, and whose line chooses chosen for the merge base.
func chosenMode(t *testing.T, chosen string) severalProject {
	t.Helper()
	s := boundSeveral(t)
	s.movedTo(t, 1, "1.1.0", moded("b", "Theirs"))
	s.holds(t, "change", modeLine(chosen), nil)
	s.movedTo(t, 0, "1.1.0", moded("a", "Ours"))
	raisedAll(t, s)
	return s
}

// unholds takes the member out of the pin.
func (s severalProject) unholds(t *testing.T, member string) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	delete(pin, member)
	data, err := json.MarshalIndent(pin, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	s.holds(t, "", nil, map[string]string{".gragas/pin.json": string(data) + "\n"})
}

// TestARuleLeftOutSettlesTwoRulebooksApart: with a rule of one of two
// rulebooks left out, by a line of skip, a take or its scope, the other's rule
// is built and not left out for the conflict. Risk: the refusal names the way,
// and after it both rules are out of force.
func TestARuleLeftOutSettlesTwoRulebooksApart(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		leave func(*testing.T, severalProject)
		scope *model.RuleScope
	}{
		"the second skipped": {leave: func(t *testing.T, s severalProject) {
			t.Helper()
			s.skips(t, "second:std.errors.4")
		}},
		"the first skipped": {leave: func(t *testing.T, s severalProject) {
			t.Helper()
			s.skips(t, "std.errors.4")
		}},
		"the first not taken": {leave: func(t *testing.T, s severalProject) {
			t.Helper()
			s.takesNot(t, "std.errors.4")
		}},
		"the first not followed": {scope: &model.RuleScope{Parts: []string{"elsewhere"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := apartAt(t)
			if c.leave != nil {
				c.leave(t, s)
			}
			book := followedBook(t)
			limitedBook(&book)
			settingBoundAt(int64(3))(&book)
			book.Rules[3].Scope = c.scope
			s.boundRelease(t, bookFrom, "1.1.0", book)
			was := s.files(t)
			if plan := s.moved(t, "fixture-parent"); strings.Contains(plan, "for an open entry conflict") {
				t.Errorf("the plan leaves a rule out for a settled conflict:\n%s", plan)
			}
			s.waitsChecked(t, was)
		})
	}
}

// TestARowWaitsForAValueAnAnswerGives: a row waits for what the release gives
// under some answer of two rulebooks, though a line written since gives
// another. Risk: check is red on the lock upgrade wrote.
func TestARowWaitsForAValueAnAnswerGives(t *testing.T) {
	t.Parallel()
	const key = "max-std.errors.4"
	for name, c := range map[string]func(*testing.T) (severalProject, [2]string){
		"joined options, the second skipped after the move": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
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
			s.skips(t, "second:"+string(followedBook(t).Rules[1].ID))
			return s, was
		},
		"a line written after the move": func(t *testing.T) (severalProject, [2]string) {
			t.Helper()
			s := apartAt(t)
			was := s.movedTo(t, 0, "1.1.0", settingBoundAt(int64(3)))
			over := []any{map[string]any{"book": "fixture-parent", "value": 3}, map[string]any{"book": "second", "value": 5}}
			s.holds(t, "change", []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": key, "value": 5, "reason": "ours", "over": over}}, nil)
			return s, was
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, was := c(t)
			s.waitsChecked(t, was)
		})
	}
}

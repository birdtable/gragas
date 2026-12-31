package coreapi_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const thirdFrom = "/third-versions"

// switched asks for the switch of the rulebook left to release 1.0.0 of third,
// which is book with dress done to its files.
func (s severalProject) switched(t *testing.T, left string, book model.Book, dress func(map[string]string), publishers ...string) (*coreapi.Change, *model.Refusal) {
	t.Helper()
	ch, r, err := s.askSwitch(t, left, book, dress, publishers...)
	if err != nil {
		t.Fatalf("switch: %v", err)
	}
	return ch, r
}

// askSwitch is switched with the error the run gave.
func (s severalProject) askSwitch(t *testing.T, left string, book model.Book, dress func(map[string]string), publishers ...string) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return s.askSwitchOn(t, s.w.Ports(), left, book, dress, publishers...)
}

// askSwitchOn is askSwitch over the ports p.
func (s severalProject) askSwitchOn(t *testing.T, p port.Ports, left string, book model.Book, dress func(map[string]string), publishers ...string) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	tree, _ := parentRelease(bookText(t, book))
	if dress != nil {
		dress(tree)
	}
	hash := s.w.SeedAnnotatedRelease(thirdFrom, "v1.0.0", book.Identity.Name, tree)
	s.w.CommitTip(thirdFrom, "withdrawn.json", jsonLine(noneOut))
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock, a.Files.Baselines, a.Files.State = ".gragas/lock.json", baselinesFile, upState
	a.Files.Manifest = ".gragas/manifest.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
	a.Books = s.books
	ch, r, err := coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Who: testWho, Run: "switch-1"},
		coreapi.SwitchAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Left: left, Rulebook: book.Identity.Name, Source: thirdFrom, Version: "1.0.0", ContentHash: hash, Publishers: publishers, Project: a})
	if ch != nil {
		ch.Confirm("third")
	}
	return ch, r, err
}

// mappedToThird dresses the second rulebook's release with a rule map to third
// that keeps every rule of next.
func mappedToThird(next model.Book) func(int, map[string]string) map[string]string {
	var rows []string
	for _, r := range next.Rules {
		rows = append(rows, `{"left": "`+string(r.ID)+`", "arrived": "`+string(r.ID)+`", "mark": "kept", "reason": "the same"}`)
	}
	return func(i int, tree map[string]string) map[string]string {
		if i == 1 {
			tree["rulemap/third.json"] = `{"format": 1, "toward": "third", "rows": [` + strings.Join(rows, ",") + "]}\n"
		}
		return tree
	}
}

// parsed is the pin text holds.
func (s severalProject) parsed(t *testing.T, text string) model.Pin {
	t.Helper()
	pin, err := project.ParsePin(s.w.Ports().FileNames, ".gragas/pin.json", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return pin
}

// pinned is the rulebook, the source and the publishers of each entry of the
// pin.
func (s severalProject) pinned(t *testing.T) []model.PinEntry {
	t.Helper()
	var out []model.PinEntry
	for _, e := range s.parsed(t, s.files(t)[0]).Entries() {
		out = append(out, model.PinEntry{Rulebook: e.Rulebook, Source: e.Source, Publishers: e.Publishers})
	}
	return out
}

// TestASwitchLeavesTheRulebookNamedAlone: one of several rulebooks is switched
// with the yes to the publisher of the checks its target ships, a skip a rule
// map re-keys names the target's rule, and every other rulebook keeps its entry
// and its row of the lock. Risk: the first entry is switched whichever is named,
// or the yes is recorded for another.
func TestASwitchLeavesTheRulebookNamedAlone(t *testing.T) {
	t.Parallel()
	next := secondBook(t)
	next.Identity.Name = "third"
	apart := string(next.Rules[1].ID)
	s := setUpSeveralOf(t, mappedToThird(next))
	s.skips(t, "second:"+apart)
	was := s.files(t)

	ch, r := s.switched(t, "second", next, func(tree map[string]string) { checkedBy(t, "birch")(tree) }, "birch")
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	want := []model.PinEntry{{Rulebook: "fixture-parent", Source: bookFrom}, {Rulebook: "third", Source: thirdFrom, Publishers: []string{"birch"}}}
	if got := s.pinned(t); !reflect.DeepEqual(got, want) {
		t.Errorf("the pin lists %+v, want %+v", got, want)
	}
	state, _ := s.w.File(s.root, upState)
	if !strings.Contains(state, thirdFrom) {
		t.Errorf("the state file does not name the source read: %s", state)
	}
	now := s.files(t)
	if !strings.Contains(now[0], `"third:`+apart+`"`) {
		t.Errorf("the skip is not re-keyed: %s", now[0])
	}
	before, after := lockRows(t, was[1]), lockRows(t, now[1])
	if len(after) != 2 || !reflect.DeepEqual(after[0], before[0]) || after[1].Release != "third" || after[1].Provenance == nil || after[1].Provenance.From.Release != "second" {
		t.Errorf("the lock's rows are %+v, were %+v", after, before)
	}
}

// TestASwitchOfSeveralNeverChangesWhatALineNames: with no name, onto a rulebook
// the pin lists already, and under a skip that would come to name another rule,
// the switch is refused and nothing is written. Risk: a skip of the rulebook
// left silences the rule the target has under the same id.
func TestASwitchOfSeveralNeverChangesWhatALineNames(t *testing.T) {
	t.Parallel()
	first := string(followedBook(t).Rules[1].ID)
	third, listed := followedBook(t), secondBook(t)
	third.Identity.Name = "third"
	for name, c := range map[string]struct {
		left, skip, says string
		to               model.Book
	}{
		"no name":      {"", "", "lists the rulebooks fixture-parent, second", third},
		"a listed one": {"fixture-parent", "", "lists the rulebook second already", listed},
		"under a line": {"fixture-parent", first, "names " + first + " of fixture-parent, and after the move of fixture-parent it would name " + first + " of third", third},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			if c.skip != "" {
				s.skips(t, c.skip)
			}
			was := s.files(t)
			_, r := s.switched(t, c.left, c.to, nil)
			if !strings.Contains(said(r), c.says) {
				t.Errorf("refusal %q, want %q", said(r), c.says)
			}
			if s.files(t) != was {
				t.Error("the pin or the lock was written")
			}
		})
	}
}

// TestASwitchStopsOnTheLevelLineOfTheRulebookLeft: a level line for the
// rulebook a switch leaves stops it and says what to do, in the project's pin
// and in a package's. Risk: the stop says to name another release, or a
// package's line is left naming no rulebook and the next check is refused.
func TestASwitchStopsOnTheLevelLineOfTheRulebookLeft(t *testing.T) {
	t.Parallel()
	line := []map[string]any{{"for": "book:second", "is": "report"}}
	packaged := map[string]string{"pkg/.gragas/pin.json": `{"format":1,"level":[{"for":"book:second","is":"report"}]}` + "\n", "pkg/a.go": "package pkg\n"}
	for name, c := range map[string]struct {
		member string
		value  any
		more   map[string]string
		file   string
	}{
		"the project's": {"level", line, nil, ".gragas/pin.json line 4"},
		"a package's":   {"", nil, packaged, "pkg/.gragas/pin.json line 1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			third := secondBook(t)
			third.Identity.Name = "third"
			s := setUpSeveralOf(t, mappedToThird(third))
			s.holds(t, c.member, c.value, c.more)
			was := s.files(t)
			_, r := s.switched(t, "second", third, nil)
			s.refusedWith(t, was, r, c.file+": the level is for book:second, and the switch leaves that rulebook",
				"take the line out, run gragas switch again, and write it for book:third")
		})
	}
}

// TestASwitchOfSeveralAsksTheYesOfItsPublisher: a target whose release has a
// check is refused until the command says yes to its publisher, and nothing is
// written. Risk: the rulebook that arrives runs code nobody said yes to.
func TestASwitchOfSeveralAsksTheYesOfItsPublisher(t *testing.T) {
	t.Parallel()
	next := secondBook(t)
	next.Identity.Name = "third"
	s := setUpSeveral(t)
	was := s.files(t)
	ch, r := s.switched(t, "second", next, checkedBy(t, "birch"))
	if r != nil {
		t.Fatalf("the plan is refused: %s", said(r))
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Refused || !strings.Contains(said(out.Refusal), "birch") {
		t.Errorf("apply ends %s (%s), want refused naming birch", out.Word, said(out.Refusal))
	}
	if s.files(t) != was {
		t.Error("the pin or the lock was written")
	}
}

// TestAMoveOfTheFirstKeepsThePlacesAnotherRulebookAsksFor: the project's
// places stand in the first entry for every rulebook, so a move of the first
// takes one only the second declares, and the pin keeps it. Risk: the first
// rulebook can be moved no more, or the move takes the second's places out.
func TestAMoveOfTheFirstKeepsThePlacesAnotherRulebookAsksFor(t *testing.T) {
	t.Parallel()
	for name, switched := range map[string]bool{"an upgrade": false, "a switch": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			asks := secondBook(t)
			limitedBook(&asks)
			ownKey(&asks)
			// a book in JSON holds no vocabulary, so the reader adds the place
			s.w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
				book, ok := bookIn(data)
				if book.Identity.Name == "second" {
					book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
				}
				return book, ok
			})
			s.boundRelease(t, secondFrom, "1.1.0", asks)
			s.moved(t, "second")
			var pin map[string]any
			if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
				t.Fatal(err)
			}
			entries, _ := pin["rulebooks"].([]any)
			first, _ := entries[0].(map[string]any)
			first["places"] = map[string]any{"views": []any{"v/**"}}
			s.holds(t, "rulebooks", entries, nil)
			if switched {
				third := followedBook(t)
				third.Identity.Name, third.Identity.Version = "third", "1.0.0"
				limitedBook(&third)
				ch, r := s.switched(t, "fixture-parent", third, func(tree map[string]string) {
					shipsPlugin(t, tree, "standin", places, mergesOwn()...)
					tree["presets/standin/standin.conf"] = placedText
					approvesShipped(s.w, tree)
				})
				if r != nil {
					t.Fatalf("refused: %s", said(r))
				}
				if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
					t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
				}
			} else {
				next := followedBook(t)
				limitedBook(&next)
				s.boundRelease(t, bookFrom, "1.0.0", next)
				s.moved(t, "fixture-parent")
			}
			if got := s.parsed(t, s.files(t)[0]).Places; got["views"] == nil {
				t.Errorf("the pin's places are %v", got)
			}
		})
	}
}

// TestASwitchStopsWhileThePinRanksTheRulebookLeft: prefer or a line with over
// that names the rulebook left is refused by name, and --prefer in the command
// gives the order again before the pin is read. Risk: the switch is refused
// with a way out that mends nothing.
func TestASwitchStopsWhileThePinRanksTheRulebookLeft(t *testing.T) {
	t.Parallel()
	over := []map[string]any{{"rule": "std.errors.4", "value": true, "reason": "ours", "over": []map[string]any{
		{"book": "fixture-parent", "value": true}, {"book": "second", "value": false},
	}}}
	for name, c := range map[string]struct {
		member  string
		value   any
		prefer  []string
		refused []string
	}{
		"prefer names it": {"prefer", []string{"second"}, nil, []string{
			".gragas/pin.json: prefer names second, and the switch leaves that rulebook",
			"take second out of prefer, or give the order again with --prefer, and run gragas switch again",
		}},
		"--prefer gives the order": {"prefer", []string{"second"}, []string{"third"}, nil},
		"a line over it": {"change", over, []string{"third"}, []string{
			"the line's over names second, and the switch leaves that rulebook",
			"take the line out, run gragas switch again, and answer it again for the rulebooks the pin lists then",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			third := secondBook(t)
			third.Identity.Name = "third"
			s := setUpSeveralOf(t, mappedToThird(third))
			s.holds(t, c.member, c.value, nil)
			if c.prefer != nil {
				s.books = &coreapi.BookAnswers{Prefer: c.prefer}
			}
			was := s.files(t)
			ch, r := s.switched(t, "second", third, nil)
			if c.refused != nil {
				s.refusedWith(t, was, r, c.refused...)
				return
			}
			if r != nil {
				t.Fatalf("refused: %s", said(r))
			}
			if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
			}
			if got := s.parsed(t, s.files(t)[0]).Prefer; !reflect.DeepEqual(got, c.prefer) {
				t.Errorf("the pin prefers %v, want %v", got, c.prefer)
			}
		})
	}
}

// TestASwitchOfSeveralReKeysTheChangeLineOfTheRulebookLeft: where a rule map
// gives a rule of the rulebook left a new id, the line of change for it names
// that id, and the line for the other rulebook's rule of the old id stays byte
// for byte. Risk: the line is left naming a rule the target has not, or the
// other rulebook's line moves with it.
func TestASwitchOfSeveralReKeysTheChangeLineOfTheRulebookLeft(t *testing.T) {
	t.Parallel()
	const at = 3
	apart := func(b *model.Book) { b.Rules[at].Statement += " Apart too." }
	old := string(followedBook(t).Rules[at].ID)
	renamed := old + "9"
	next := secondBook(t)
	next.Identity.Name = "third"
	apart(&next)
	mapped := mappedToThird(next)
	s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
		tree = mapped(i, tree)
		if i == 1 {
			tree["rulemap/third.json"] = strings.Replace(tree["rulemap/third.json"], `"arrived": "`+old+`"`, `"arrived": "`+renamed+`"`, 1)
		}
		return tree
	}, apart)
	next.Rules[at].ID = model.RuleID(renamed)
	s.holds(t, "change", []map[string]any{
		{"rule": "second:" + old, "value": false, "reason": "ours"},
		{"rule": old, "sentence": "Keep the words of this project.", "reason": "theirs stays"},
	}, nil)
	line := func(pin, reason string) string {
		end := strings.Index(pin, reason)
		if end < 0 {
			t.Fatalf("the pin has no line with %q: %s", reason, pin)
		}
		return pin[strings.LastIndex(pin[:end], "{") : end+strings.Index(pin[end:], "}")+1]
	}
	stays := line(s.files(t)[0], "theirs stays")

	ch, r := s.switched(t, "second", next, nil)
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	pin := s.files(t)[0]
	if got := line(pin, `"ours"`); !strings.Contains(got, `"third:`+renamed+`"`) {
		t.Errorf("the line of change is not re-keyed: %s", got)
	}
	if got := line(pin, "theirs stays"); got != stays {
		t.Errorf("the other rulebook's line is %s, was %s", got, stays)
	}
}

// TestAMoveOfSeveralReadsTheExamplesOfALaterRulebooksRule: a line wording a
// rule of a later rulebook does not stop that rulebook's upgrade. Risk: the rule's example pairs are sought
// under the id the join writes, or in a release that has none.
func TestAMoveOfSeveralReadsTheExamplesOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	book := secondBook(t)
	apart := "second:" + string(book.Rules[1].ID)
	s.holds(t, "change", []map[string]any{{"rule": apart, "sentence": "Keep the words of this project.", "reason": "ours"}}, nil)
	book.Rules = slices.Clone(book.Rules)
	book.Rules[3].Statement += " Said again."
	s.releases(t, secondFrom, "1.1.0", book)

	ch, r := s.upgrade(t, "second")
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
}

// TestASwitchGivesTheOrderAgainOverALineOfChange: --prefer answers the order of
// the rulebooks in a project whose pin has a line of change, and the line stays.
// Risk: the switch refuses the command it asks the person to give.
func TestASwitchGivesTheOrderAgainOverALineOfChange(t *testing.T) {
	t.Parallel()
	third := secondBook(t)
	third.Identity.Name = "third"
	s := setUpSeveralOf(t, mappedToThird(third))
	s.holds(t, "prefer", []string{"second"}, nil)
	s.holds(t, "change", []map[string]any{{"rule": "std.errors.4", "value": false, "reason": "ours"}}, nil)
	s.books = &coreapi.BookAnswers{Prefer: []string{"third"}}
	ch, r := s.switched(t, "second", third, nil)
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	pin := s.parsed(t, s.files(t)[0])
	if len(pin.Changes) != 1 || pin.Changes[0].Rule != "std.errors.4" || !slices.Equal(pin.Prefer, []string{"third"}) {
		t.Errorf("the pin prefers %v and holds %+v", pin.Prefer, pin.Changes)
	}
}

// TestASwitchOfTheFirstRulebookRenumbersASkippedRule: the first of several
// rulebooks is switched, and its map gives a skipped rule a new number: the
// skip stays as written and counts by the pair.
// Planted failure: the target read without the pairs, which refuses the line.
func TestASwitchOfTheFirstRulebookRenumbersASkippedRule(t *testing.T) {
	t.Parallel()
	next := followedBook(t)
	next.Identity.Name = "third"
	old := next.Rules[1].ID
	renamed := old + "0"
	var rows []string
	for _, r := range followedBook(t).Rules {
		to := r.ID
		if to == old {
			to = renamed
		}
		rows = append(rows, `{"left": "`+string(r.ID)+`", "arrived": "`+string(to)+`", "mark": "kept", "reason": "the same"}`)
	}
	next.Rules[1].ID = renamed
	s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 0 {
			tree["rulemap/third.json"] = `{"format": 1, "toward": "third", "rows": [` + strings.Join(rows, ",") + "]}\n"
		}
		return tree
	})
	s.skips(t, string(old))
	ch, r := s.switched(t, "fixture-parent", next, nil)
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	if now := s.files(t)[0]; !strings.Contains(now, `"rule": "`+string(old)+`"`) || !strings.Contains(now, `"new": "`+string(renamed)+`"`) {
		t.Errorf("the pin does not hold the skip as written with its pair: %s", now)
	}
}

// TestASwitchOfSeveralReadsATakeByItsPairs: a line of take that counts by a
// pair takes its rule: by the pair the switch writes, the check stays; by one
// the pin holds already, a loss of it is said.
// Planted failure: a book read without its pairs, where the line names no rule.
func TestASwitchOfSeveralReadsATakeByItsPairs(t *testing.T) {
	t.Parallel()
	for name, held := range map[string]bool{"the pair the switch writes": false, "a pair the pin holds": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			next := followedBook(t)
			next.Identity.Name = "third"
			old := next.Rules[1].ID
			renamed := old + "0"
			var rows []string
			for _, r := range followedBook(t).Rules {
				to := r.ID
				if to == old {
					to = renamed
				}
				rows = append(rows, `{"left": "`+string(r.ID)+`", "arrived": "`+string(to)+`", "mark": "kept", "reason": "the same"}`)
			}
			next.Rules[1].ID = renamed
			if held {
				next.Rules[1].Status = model.Proposed
			}
			s := setUpSeveralOf(t, func(i int, tree map[string]string) map[string]string {
				if i == 0 {
					tree["rulemap/third.json"] = `{"format": 1, "toward": "third", "rows": [` + strings.Join(rows, ",") + "]}\n"
				}
				return tree
			})
			line := string(old)
			if held {
				line = "app.errors.1"
				s.holds(t, "same", []map[string]string{{"old": line, "new": string(old)}}, nil)
			}
			var pin struct {
				Rulebooks []map[string]any `json:"rulebooks"`
			}
			if err := json.Unmarshal([]byte(mustFile(t, s.w, s.root, ".gragas/pin.json")), &pin); err != nil {
				t.Fatal(err)
			}
			pin.Rulebooks[0]["take"] = []map[string]string{{"rule": line}}
			s.holds(t, "rulebooks", pin.Rulebooks, nil)
			ch, r := s.switched(t, "fixture-parent", next, nil)
			if r != nil {
				t.Fatalf("refused: %s", said(r))
			}
			out, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("no plan: %+v", out.Refusal)
			}
			lost := "lost: " + string(old) + ", as " + string(renamed) + " is "
			got := titledLines(out.Plan, project.SwitchChecks)
			said := slices.ContainsFunc(got, func(l string) bool {
				return strings.HasPrefix(l, "lost") && strings.Contains(l, string(renamed))
			})
			if said != held || held && !slices.Contains(got, lost+"proposed") {
				t.Errorf("the checks are %q, a loss of %s said: %v, want %v", got, renamed, said, held)
			}
		})
	}
}

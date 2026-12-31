package coreapi_test

import (
	"encoding/json"
	"fmt"
	"hash/crc32"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// severalProject is a project set up on the two rulebooks of twoRulebooks.
type severalProject struct {
	w    *porttest.World
	root model.Root
	// books are the answers a switch is asked with, nil for none
	books *coreapi.BookAnswers
}

func setUpSeveral(t *testing.T) severalProject {
	t.Helper()
	return setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string { return tree })
}

// setUpSeveralOf is setUpSeveral with each release's files as dressed makes
// them, the first's being 0.
func setUpSeveralOf(t *testing.T, dressed func(int, map[string]string) map[string]string, edits ...func(*model.Book)) severalProject {
	t.Helper()
	return setUpSeveralAt(t, "repo", dressed, edits...)
}

// setUpSeveralAt is setUpSeveralOf with the project in the folder at.
func setUpSeveralAt(t *testing.T, at string, dressed func(int, map[string]string) map[string]string, edits ...func(*model.Book)) severalProject {
	t.Helper()
	w, root, f := twoRulebooksAt(t, at, dressed, edits...)
	f.Parts = []string{"base", "std"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	seededRepo(w, root, nil)
	w.CommitTip(secondFrom, "withdrawn.json", jsonLine(noneOut))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	return severalProject{w: w, root: root}
}

// seededRepo gives root a history whose index holds index, with no merge base.
func seededRepo(w *porttest.World, root model.Root, index map[string]string) {
	w.SeedRepo(root, porttest.Repo{Index: index, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: ""}})
}

// second is the second rulebook as its release 1.0.0 has it.
func secondBook(t *testing.T) model.Book {
	t.Helper()
	book := followedBook(t)
	book.Identity.Name = "second"
	book.Rules = slices.Clone(book.Rules)
	book.Rules[1].Statement += " Apart."
	return book
}

// releases puts release version of book at from.
func (s severalProject) releases(t *testing.T, from, version string, book model.Book) {
	t.Helper()
	book.Identity.Version = version
	tree, _ := parentRelease(bookText(t, book))
	s.w.SeedAnnotatedRelease(from, "v"+version, book.Identity.Name, tree)
}

// skips writes a skip line of each rule into the pin.
func (s severalProject) skips(t *testing.T, rules ...string) {
	t.Helper()
	var lines []map[string]string
	for _, r := range rules {
		lines = append(lines, map[string]string{"rule": r, "reason": "ours says the other"})
	}
	s.holds(t, "skip", lines, nil)
}

// holds writes the member of the pin, none where member is "", and the files
// more beside it.
func (s severalProject) holds(t *testing.T, member string, value any, more map[string]string) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(mustFile(t, s.w, s.root, ".gragas/pin.json")), &pin); err != nil {
		t.Fatal(err)
	}
	if member != "" {
		pin[member] = value
	}
	data, err := json.MarshalIndent(pin, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	files := gitDir()
	for _, p := range []string{".gragas/lock.json", ".gragas/history.jsonl"} {
		files[p] = mustFile(t, s.w, s.root, p)
	}
	files[".gragas/pin.json"] = string(data) + "\n"
	maps.Copy(files, more)
	s.w.Seed(string(s.root), files)
	seededRepo(s.w, s.root, more)
}

// upgrade asks for the upgrade of the rulebook named.
func (s severalProject) upgrade(t *testing.T, rulebook string) (*coreapi.Change, *model.Refusal) {
	t.Helper()
	ch, r, err := s.ask(t, rulebook)
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	return ch, r
}

// ask is upgrade with the error the run gave.
func (s severalProject) ask(t *testing.T, rulebook string) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return s.askOn(t, s.w.Ports(), rulebook)
}

// askOn is ask over the ports p, with the ask as each of edits leaves it.
func (s severalProject) askOn(t *testing.T, p port.Ports, rulebook string, edits ...func(*coreapi.UpgradeAsk)) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock, a.Files.Manifest = ".gragas/lock.json", ".gragas/manifest.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
	// a project's journal holds a run id once, so each lock has its own
	run := fmt.Sprintf("dry-run-%x", crc32.ChecksumIEEE([]byte(s.files(t)[1])))
	ask := coreapi.UpgradeAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Rulebook: rulebook, Project: a}
	for _, edit := range edits {
		edit(&ask)
	}
	return coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: run}, ask)
}

// files are the pin and the lock as they stand.
func (s severalProject) files(t *testing.T) [2]string {
	t.Helper()
	return [2]string{mustFile(t, s.w, s.root, ".gragas/pin.json"), mustFile(t, s.w, s.root, ".gragas/lock.json")}
}

// moved plans and applies the upgrade of rulebook, and answers the plan's
// lines.
func (s severalProject) moved(t *testing.T, rulebook string) string {
	t.Helper()
	ch, r := s.upgrade(t, rulebook)
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	return yesTo(t, ch)
}

// movedUnread is moved with the rulebook named that goes unread.
func (s severalProject) movedUnread(t *testing.T, unread string) string {
	t.Helper()
	ch, r, err := s.askOn(t, s.w.Ports(), "", func(a *coreapi.UpgradeAsk) { a.Unread = unread })
	if err != nil || r != nil {
		t.Fatalf("upgrade: %v %+v", err, r)
	}
	return yesTo(t, ch)
}

// yesTo applies ch and answers the plan's lines.
func yesTo(t *testing.T, ch *coreapi.Change) string {
	t.Helper()
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	var lines []string
	for _, section := range done.Plan.Sections {
		lines = append(lines, section.Lines...)
	}
	return strings.Join(lines, "\n")
}

// TestAnUpgradeMovesTheRulebookNamedAlone: the plan says which rulebook moves,
// the pin and the lock take its new release, and every other rulebook keeps
// its version and its row of the lock, hash and record. Risk: a project of
// several rulebooks takes a new release of one and another moves unasked, or
// loses what the lock holds it to.
func TestAnUpgradeMovesTheRulebookNamedAlone(t *testing.T) {
	t.Parallel()
	for name, at := range map[string]int{"fixture-parent": 0, "second": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			book, from := followedBook(t), bookFrom
			if at == 1 {
				book, from = secondBook(t), secondFrom
			}
			book.Rules = slices.Clone(book.Rules)
			book.Rules[1].Statement += " New."
			s.releases(t, from, "1.1.0", book)
			own := "second:" + string(book.Rules[1].ID)
			s.skips(t, own)
			was := s.files(t)

			plan := s.moved(t, name)
			if !strings.Contains(plan, "only the rulebook "+name+" moves") {
				t.Errorf("the plan does not say which rulebook moves: %s", plan)
			}
			now := s.files(t)
			before, after := lockRows(t, was[1]), lockRows(t, now[1])
			if len(after) != 2 || !reflect.DeepEqual(after[1-at], before[1-at]) || after[at].Version != "1.1.0" || after[at].Release != name || after[at].Fingerprint == before[at].Fingerprint {
				t.Errorf("the lock's rows are %+v, were %+v", after, before)
			}
			want := s.parsed(t, was[0])
			if at == 0 {
				want.Version = "1.1.0"
			} else {
				want.More[0].Version = "1.1.0"
			}
			if got := s.parsed(t, now[0]); !reflect.DeepEqual(got.Entries(), want.Entries()) || len(got.Skips) != 1 || got.Skips[0].Rule != own {
				t.Errorf("the pin lists %+v with %+v, want %+v and the skip of %s", got.Entries(), got.Skips, want.Entries(), own)
			}
		})
	}
}

// TestAnUpgradeOfSeveralNamesTheRulebook: with no name, or a name the pin does
// not list, the command names what it lists and writes nothing. Risk: the
// first rulebook is moved unasked.
func TestAnUpgradeOfSeveralNamesTheRulebook(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ given, says string }{
		"no name":       {"", "lists the rulebooks fixture-parent, second"},
		"another's one": {"third", "does not list the rulebook third: it lists fixture-parent, second"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			was := s.files(t)
			_, r := s.upgrade(t, c.given)
			if !strings.Contains(said(r), c.says) || !strings.Contains(said(r), "--rulebook") {
				t.Errorf("refusal %q, want %q and the flag", said(r), c.says)
			}
			if s.files(t) != was {
				t.Error("the pin or the lock was written")
			}
		})
	}
}

// TestAMoveNeverChangesWhatALineNames: a rule two rulebooks shared that is
// shared no longer, and two that become one, are said by the plan; with a skip
// line that would then name other rules the move is refused with the line, and
// nothing is written. Risk: a skip written for one rulebook's rule silences
// another's, or stops silencing what it was written for.
func TestAMoveNeverChangesWhatALineNames(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	apart, shared := string(book.Rules[1].ID), string(book.Rules[2].ID)
	split := func(b *model.Book) { b.Rules[2].Statement += " Apart too." }
	join := func(b *model.Book) { b.Rules[1].Statement = book.Rules[1].Statement }
	for name, c := range map[string]struct {
		edit         func(*model.Book)
		skip         string
		plan, refuse string
	}{
		"a shared rule splits": {edit: split, plan: "rule " + shared + " is shared no longer"},
		"a split under a line": {edit: split, skip: shared, refuse: "names " + shared + " of fixture-parent and " + shared + " of second, and after the move of second it would name " + shared + " of fixture-parent:"},
		"two rules join":       {edit: join, plan: "are shared now: one rule, " + apart},
		"a join under the first's line": {edit: join, skip: apart,
			refuse: "names " + apart + " of fixture-parent, and after the move of second it would name " + apart + " of fixture-parent and " + apart + " of second"},
		"a join under the second's line": {edit: join, skip: "second:" + apart,
			refuse: "names " + apart + " of second, and after the move of second it would name"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			next := secondBook(t)
			c.edit(&next)
			s.releases(t, secondFrom, "1.1.0", next)
			if c.skip != "" {
				s.skips(t, c.skip)
			}
			was := s.files(t)
			if c.refuse == "" {
				if plan := s.moved(t, "second"); !strings.Contains(plan, c.plan) {
					t.Errorf("the plan lacks %q: %s", c.plan, plan)
				}
				return
			}
			_, r := s.upgrade(t, "second")
			if !strings.Contains(said(r), c.refuse) || !strings.Contains(said(r), ".gragas/pin.json line ") {
				t.Errorf("refusal %q, want the line and %q", said(r), c.refuse)
			}
			if s.files(t) != was {
				t.Error("the pin or the lock was written")
			}
		})
	}
}

// TestAMoveToSettingsThatDifferIsRefused: a release that sets a tool another
// way than the rulebook beside it is refused before a file is written. Risk: a
// project is left on two rulebooks whose joined settings hold one of the two.
func TestAMoveToSettingsThatDifferIsRefused(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	next := secondBook(t)
	next.Rules[3].Bindings = slices.Clone(next.Rules[3].Bindings)
	next.Rules[3].Bindings[0].Value = false
	s.releases(t, secondFrom, "1.1.0", next)
	was := s.files(t)
	_, r, err := s.ask(t, "second")
	if err == nil || !strings.Contains(err.Error(), "is set two ways") {
		t.Errorf("upgrade ends %q, %v", said(r), err)
	}
	if s.files(t) != was {
		t.Error("the pin or the lock was written")
	}

	// the way the refusal names is open: a skip of the second's rule, which is
	// shared until the move
	own := "second:" + string(next.Rules[3].ID)
	s.skips(t, own)
	if plan := s.moved(t, "second"); !strings.Contains(plan, "is shared no longer") {
		t.Errorf("the plan does not say the rule splits: %s", plan)
	}
}

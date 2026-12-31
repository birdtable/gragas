package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// overRelease is the upgrade of a project with the files given, from 1.0.0 to a
// release 1.2.0 whose rulebook has each old text of edits as the new one after
// it.
func overRelease(t *testing.T, files map[string]string, edits ...string) upProject {
	t.Helper()
	next := upRelease(t, "1.2.0")
	book := next[format.RulebookFile]
	for i := 0; i < len(edits); i += 2 {
		if n := strings.Count(book, edits[i]); n != 1 {
			t.Fatalf("the release holds %s %d times, want 1", edits[i], n)
		}
		book = strings.Replace(book, edits[i], edits[i+1], 1)
	}
	next[format.RulebookFile] = book
	return upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: files,
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.2.0", next)
		}}
}

// TestAnUpgradeRefusesALineThatWouldNameAnotherRule: the release moved to puts
// an id a line writes, old or current, on another rule, and the upgrade names
// the line and the rule. Planted: the line followed to it with nothing said.
func TestAnUpgradeRefusesALineThatWouldNameAnotherRule(t *testing.T) {
	t.Parallel()
	lines := func(id string) string {
		return strings.Replace(upPin("1.0.0"), `"tags"`, `"skip": [{"rule": "`+id+`","reason":"r"}],
  "level": [{"for": "rule:`+id+`","is": "report"}],
  "tags"`, 1)
	}
	byOldID := lines("std.errors.9")
	for name, c := range map[string]struct {
		pin    string
		alias  string // an old id that std.errors.1 has in the release pinned
		edits  []string
		says   []string
		reason string
	}{
		"an old id goes to another rule": {pin: byOldID, alias: "std.errors.9", says: []string{"the skip on line", "the level on line"}, reason: "std.errors.4",
			edits: []string{`"id": "std.errors.4"`, `"id": "std.errors.4","aliases":["std.errors.9"]`}},
		"the id named no rule before": {pin: byOldID, says: []string{"the skip on line"}, reason: "std.errors.4",
			edits: []string{`"id": "std.errors.4"`, `"id": "std.errors.4","aliases":["std.errors.9"]`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := overRelease(t, map[string]string{pinFile: c.pin}, c.edits...)
			if c.alias != "" {
				u.ships = func(files map[string]string) {
					files[format.RulebookFile] = strings.Replace(files[format.RulebookFile], `"id": "std.errors.1"`, `"id": "std.errors.1","aliases":["`+c.alias+`"]`, 1)
				}
			}
			w := upWorld(t, u)
			_, r, err := upgradeIn(t, w, u)
			if r == nil || err != nil {
				t.Fatalf("got %v, %v; want a refusal", r, err)
			}
			for _, want := range append(c.says, "would be read as "+c.reason) {
				if !strings.Contains(said(r), want) {
					t.Errorf("the refusal is %q, want it to say %q", said(r), want)
				}
			}
		})
	}
}

// TestAnUpgradeOfALaterRulebookWritesItsNewIDs: a rule of the second rulebook
// is renumbered, and the project's line of it is written under the new id.
// Risk: the line stays on an old id, which a later release may give away.
func TestAnUpgradeOfALaterRulebookWritesItsNewIDs(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.holds(t, "level", []map[string]string{{"for": "rule:second:std.errors.2", "is": "report"}}, nil)
	next := secondBook(t)
	next.Rules = slices.Clone(next.Rules)
	next.Rules[1].ID, next.Rules[1].Aliases = "std.errors.22", []model.RuleID{"std.errors.2"}
	s.releases(t, secondFrom, "1.1.0", next)
	s.moved(t, "second")
	if got := s.files(t)[0]; !strings.Contains(got, `"rule:second:std.errors.22"`) {
		t.Errorf("the pin holds %s", got)
	}
}

// TestAnUpgradeWritesTheCurrentIDOfARuleRenamedBefore: lines written by hand
// under an old id, of a rule whose id the release moved to does not change, are
// written under the current one, in the project's pin and in a package's. Risk:
// a line stays on an old id for as long as no release renames the rule again.
func TestAnUpgradeWritesTheCurrentIDOfARuleRenamedBefore(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	release := func(version, more string) {
		next := secondBook(t)
		next.Rules = slices.Clone(next.Rules)
		next.Rules[1].ID, next.Rules[1].Aliases = "std.errors.22", []model.RuleID{"std.errors.2"}
		next.Rules[1].Statement += more
		s.releases(t, secondFrom, version, next)
		s.moved(t, "second")
	}
	release("1.1.0", "")
	const old = "second:std.errors.2"
	// holds keeps the files of its last call alone, so the package's go last
	s.holds(t, "skip", []map[string]string{{"rule": old, "reason": "r"}}, nil)
	s.holds(t, "level", []map[string]string{{"for": "rule:" + old, "is": "report"}}, map[string]string{
		"x/.gragas/manifest.json": jsonLine("format: 1\nparts: [std]\n"),
		nestedPinFile:             `{"format": 1, "level": [{"for": "rule:` + old + `","is": "report"}]}` + "\n",
	})
	release("1.2.0", " More.")
	for _, file := range []string{".gragas/pin.json", nestedPinFile} {
		if got := mustFile(t, s.w, s.root, file); strings.Contains(got, old+`"`) || !strings.Contains(got, "second:std.errors.22") {
			t.Errorf("%s holds %s", file, got)
		}
	}
}

// TestAnOldIDOfARuleThatWentIsNotGivenToAnother: a line writes the old id of a
// rule; a release drops the rule, and a later one gives the old id to another.
// The upgrade to it is refused, for a project that takes each release and for
// one that jumps. Risk: the line holds for a rule nobody wrote it for.
func TestAnOldIDOfARuleThatWentIsNotGivenToAnother(t *testing.T) {
	t.Parallel()
	const old = "std.errors.9"
	for name, each := range map[string]bool{"each release": true, "a jump": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			renamed := secondBook(t)
			renamed.Rules = slices.Clone(renamed.Rules)
			renamed.Rules[1].Aliases = []model.RuleID{old}
			s.releases(t, secondFrom, "1.1.0", renamed)
			s.moved(t, "second")
			s.holds(t, "level", []map[string]string{{"for": "rule:second:" + old, "is": "report"}}, nil)
			gone := secondBook(t)
			gone.Rules = slices.Delete(slices.Clone(gone.Rules), 1, 2)
			s.releases(t, secondFrom, "1.2.0", gone)
			if each {
				s.moved(t, "second")
			}
			taken := gone
			taken.Rules = slices.Clone(gone.Rules)
			taken.Rules[2].Aliases = []model.RuleID{old}
			s.releases(t, secondFrom, "1.3.0", taken)
			_, r := s.upgrade(t, "second")
			if r == nil || !strings.Contains(r.Observed(), "another rule") || !strings.Contains(r.Observed(), old) {
				t.Errorf("got %s; want the upgrade refused by the line", said(r))
			}
		})
	}
}

// takesOfSecond has the take of the second rulebook's entry name every rule of
// it, its second under id.
func (s severalProject) takesOfSecond(t *testing.T, id string) {
	t.Helper()
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	entries, _ := pin["rulebooks"].([]any)
	second, _ := entries[1].(map[string]any)
	var take []any
	for i, r := range secondBook(t).Rules {
		if i == 1 {
			r.ID = model.RuleID(id)
		}
		take = append(take, map[string]any{"rule": string(r.ID)})
	}
	second["take"] = take
	s.holds(t, "rulebooks", entries, nil)
}

// TestAnUpgradeReadsTheTakeOfALaterRulebook: the take of the second rulebook's
// entry names a rule by the id it had. Where the rule was renamed, the line is
// written under the new id; where the id went to another rule, the upgrade is
// refused by the line. Risk: the take keeps in, or leaves out, a rule nobody
// chose.
func TestAnUpgradeReadsTheTakeOfALaterRulebook(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]bool{"renamed": false, "the id went to another": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			release := func(version, id, old string, at int) {
				next := secondBook(t)
				next.Rules = slices.Clone(next.Rules)
				next.Rules[1].ID = model.RuleID(id)
				next.Rules[at].Aliases = []model.RuleID{model.RuleID(old)}
				s.releases(t, secondFrom, version, next)
			}
			const id = "std.errors.2"
			if !gone {
				s.takesOfSecond(t, id)
				release("1.1.0", "std.errors.22", id, 1)
				s.moved(t, "second")
				if got := s.files(t)[0]; !strings.Contains(got, `"std.errors.22"`) || strings.Contains(got, `"`+id+`"`) {
					t.Errorf("the pin holds %s", got)
				}
				return
			}
			// the id is an old one the rule has, which the next release takes
			const old = "std.errors.9"
			release("1.1.0", id, old, 1)
			s.moved(t, "second")
			s.takesOfSecond(t, old)
			release("1.2.0", id, old, 3)
			_, r := s.upgrade(t, "second")
			if r == nil || !strings.Contains(said(r), "the take on line") || !strings.Contains(said(r), "another rule") {
				t.Errorf("got %s; want the upgrade refused by the take", said(r))
			}
		})
	}
}

// TestAnUpgradeThatJumpsRefusesASkipOfARuleThatWent: a skip writes an old id of
// a rule; the releases since drop the rule and give the id to a new one, and
// the project jumps over both. Risk: the new rule arrives left out.
func TestAnUpgradeThatJumpsRefusesASkipOfARuleThatWent(t *testing.T) {
	t.Parallel()
	const old = "std.errors.9"
	s := setUpSeveral(t)
	renamed := secondBook(t)
	renamed.Rules = slices.Clone(renamed.Rules)
	renamed.Rules[1].Aliases = []model.RuleID{old}
	s.releases(t, secondFrom, "1.1.0", renamed)
	s.moved(t, "second")
	s.skips(t, "second:"+old)
	added := secondBook(t)
	added.Rules = slices.Clone(added.Rules)
	added.Rules[1].ID, added.Rules[1].Statement = old, "Another."
	s.releases(t, secondFrom, "1.2.0", added)
	_, r := s.upgrade(t, "second")
	if r == nil || !strings.Contains(said(r), old) {
		t.Errorf("got %s; want the upgrade refused by the skip", said(r))
	}
}

// TestAnUpgradeRefusesACommentThatWouldNameAnotherRule: a skip comment in the
// code writes an id that the release moved to gives to a rule. The comments are
// read where the release is built, after the lines of the pin are judged.
// Risk: the comment goes on to switch off a rule nobody wrote it for.
func TestAnUpgradeRefusesACommentThatWouldNameAnotherRule(t *testing.T) {
	t.Parallel()
	u, w := heldUpgrade(t, ownThree, comparingBound)
	next := u.release(t, "1.1.0")
	const id = `"id": "std.errors.4"`
	if n := strings.Count(next[format.RulebookFile], id); n != 1 {
		t.Fatalf("the release holds %s %d times, want 1", id, n)
	}
	next[format.RulebookFile] = strings.Replace(next[format.RulebookFile], id, id+`,"aliases":["std.errors.9"]`, 1)
	w.SeedFolderRelease(upFrom, "v1.1.0", next)
	approvesShipped(w, next)
	const code = "package main //nolint:a // std.errors.9\n"
	write(t, w, rootOf(t, w), "main.go", code)
	w.SeedRepo(rootOf(t, w), porttest.Repo{Index: map[string]string{"main.go": code}})
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		ask(a)
		a.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
	}
	ch, r, err := upgradeIn(t, w, u)
	if r == nil || err != nil || !strings.Contains(said(r), "the comment on line 1 of main.go names std.errors.9, which would be read as std.errors.4") {
		t.Errorf("got %v, %s, %v; want the upgrade refused by the comment", ch != nil, said(r), err)
	}
}

// TestAnUpgradeRefusesAnOwnRulesReplacesThatWouldNameAnotherRule: a rule of
// the project's own replaces one by an id that the release moved to gives to a
// rule. Risk: the project's rule switches off a rule nobody chose.
func TestAnUpgradeRefusesAnOwnRulesReplacesThatWouldNameAnotherRule(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.owns(t, ownFiles(t, "second:std.errors.9"))
	next := secondBook(t)
	next.Rules = slices.Clone(next.Rules)
	next.Rules[2].Aliases = []model.RuleID{"std.errors.9"}
	s.releases(t, secondFrom, "1.1.0", next)
	_, r := s.upgrade(t, "second")
	if r == nil || !strings.Contains(r.Observed(), "the replaces of acme.errors.1") || !strings.Contains(r.Observed(), "would be read as") {
		t.Errorf("got %s; want the upgrade refused by the replaces", said(r))
	}
}

// baseRelease is a release version on release base of company, whose second
// rule, born there, has id and the old ids aliases.
type baseRelease struct {
	version, base, id string
	aliases           []model.RuleID
}

// releasesOnBase puts the release r of book at from, as tables, which keep the
// base a rule was born in. edits dress the release's files.
func (s severalProject) releasesOnBase(t *testing.T, from string, book model.Book, r baseRelease, edits ...func(map[string]string)) {
	t.Helper()
	book.Rules = slices.Clone(book.Rules)
	book.Rules[1].ID, book.Rules[1].Aliases, book.Rules[1].From = model.RuleID(r.id), r.aliases, "company"
	book.Identity.Version, book.Identity.Governance = r.version, statedBook().Identity.Governance
	book.Identity.Licences = statedBook().Identity.Licences
	on := model.Base{Name: "company", Version: r.base, Source: "acme/company", Fingerprint: model.Digest("t2:" + strings.Repeat("0", 64))}
	book.Identity.Base, book.Identity.Bases = &on, []model.Base{on}
	tree := porttest.BookFiles(book)
	for _, edit := range edits {
		edit(tree)
	}
	s.w.SeedAnnotatedRelease(from, "v"+r.version, book.Identity.Name, tree)
}

// TestAnUpgradeLetsABaseGoBackWithARuleRenamedBetweenTheTwo: the release moved
// to is newer and stands on an earlier release of its base, where a rule has
// the id it had before. A line of the pin and a rule of the project's own that
// name it by that id still name the same rule. Risk: every project that took
// the later base is held there.
func TestAnUpgradeLetsABaseGoBackWithARuleRenamedBetweenTheTwo(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	seedsBookQueries(s.w)
	s.w.ReadTables(coreapi.LoadQueries())
	s.releasesOnBase(t, secondFrom, secondBook(t), baseRelease{"1.1.0", "2.0.0", "std.errors.22", []model.RuleID{"std.errors.2"}})
	s.moved(t, "second")
	s.holds(t, "level", []map[string]string{{"for": "rule:second:std.errors.2", "is": "report"}}, nil)
	s.owns(t, ownFiles(t, "second:std.errors.2"))
	s.releasesOnBase(t, secondFrom, secondBook(t), baseRelease{"1.2.0", "1.0.0", "std.errors.2", nil})
	s.moved(t, "second")
	if got := s.files(t)[0]; !strings.Contains(got, `"rule:second:std.errors.2"`) {
		t.Errorf("the pin holds %s", got)
	}
}

// boundOne is boundSeveral on a pin of the first rulebook alone, whose second
// rule sets a key of its own.
func boundOne(t *testing.T) severalProject {
	t.Helper()
	var placedTree map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		if i != 0 {
			return tree
		}
		book := followedBook(t)
		limitedBook(&book)
		ownKey(&book)
		placedTree, _ = parentRelease(bookText(t, book))
		shipsStandin(t)(placedTree)
		return placedTree
	})
	f.More, f.Parts, f.ContentHash = nil, []string{"base", "std"}, porttest.TreeSum(placedTree)
	w.SeedAnnotatedRelease(bookFrom, "v0.9.0", "fixture-parent", placedTree)
	approvesShipped(w, placedTree)
	hosted(w, root)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	w.SeedRepo(root, porttest.Repo{})
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(noneOut))
	return severalProject{w: w, root: root}
}

// shipsStandin ships the stand-in plugin and its file in a release.
func shipsStandin(t *testing.T) func(map[string]string) {
	t.Helper()
	return func(tree map[string]string) {
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
	}
}

// backProjects are a project on each shape of pin, the rulebook whose second
// rule, bound, a test renames and renames back, and its source.
func backProjects() map[string]backProject {
	return map[string]backProject{
		"a pin of several": {"second", secondFrom, secondBook, func(t *testing.T) severalProject { t.Helper(); return boundSeveral(t) }},
		"a pin of one":     {"fixture-parent", bookFrom, followedBook, boundOne},
	}
}

type backProject struct {
	rulebook, from string
	book           func(*testing.T) model.Book
	set            func(*testing.T) severalProject
}

// renamedByABase sets up the project of c, moves it to a release whose base
// has the second rule under its id, then to one on a later base that renames
// it, and returns the project.
func renamedByABase(t *testing.T, c backProject) severalProject {
	t.Helper()
	s := c.set(t)
	seedsBookQueries(s.w)
	s.w.ReadTables(coreapi.LoadQueries())
	s.backAndForth(t, c, "1.1.0", "1.0.0", "std.errors.2")
	s.backAndForth(t, c, "1.2.0", "2.0.0", "std.errors.22", "std.errors.2")
	return s
}

// backAndForth releases version of c's rulebook on release base of its base,
// the second rule under id with the old ids aliases, moves the project to it,
// and returns the pin and the lock as they were.
func (s severalProject) backAndForth(t *testing.T, c backProject, version, base, id string, aliases ...model.RuleID) [2]string {
	t.Helper()
	book := c.book(t)
	limitedBook(&book)
	ownKey(&book)
	s.releasesOnBase(t, c.from, book, baseRelease{version, base, id, aliases}, shipsStandin(t))
	was := s.files(t)
	s.moved(t, c.rulebook)
	return was
}

// rowsOfRenamed are the lock's rows of the rule under either of its ids.
func (s severalProject) rowsOfRenamed(t *testing.T) (out []model.LockWait) {
	t.Helper()
	for _, w := range s.lock(t).Waits {
		if strings.HasSuffix(string(w.Rule), "std.errors.2") || strings.HasSuffix(string(w.Rule), "std.errors.22") {
			out = append(out, w)
		}
	}
	return out
}

// TestARuleInForceStaysSoWhereABaseGoesBackToItsOldID: a rule in force is
// renamed by a later base, and a release goes back to the base before. The
// next lock holds no row of it, and check finds nothing against the lock at the
// merge base. Risk: the rule waits as a new one and is in force no more, with
// no word that it is the same rule.
func TestARuleInForceStaysSoWhereABaseGoesBackToItsOldID(t *testing.T) {
	t.Parallel()
	for name, c := range backProjects() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := renamedByABase(t, c)
			if got := s.rowsOfRenamed(t); len(got) != 0 {
				t.Fatalf("before the base goes back the lock has %+v", got)
			}
			was := s.backAndForth(t, c, "1.3.0", "1.0.0", "std.errors.2")
			if got := s.rowsOfRenamed(t); len(got) != 0 {
				t.Errorf("the lock has rows of a rule that was in force: %+v", got)
			}
			if found, unchecked := s.checked(t, was); len(found) != 0 {
				t.Errorf("check finds %+v (not checked: %+v)", found, unchecked)
			}
		})
	}
}

// TestARuleSkippedUnderItsLaterIDStaysOffWhereABaseGoesBack: the project skips
// the rule under the id the later base gave it, and a release goes back to the
// base before, where the line names nothing. The rule comes with a row that
// holds nothing, and check finds nothing on it. Risk: a rule the project left
// out is taken for one that was in force, or check refuses what upgrade wrote.
func TestARuleSkippedUnderItsLaterIDStaysOffWhereABaseGoesBack(t *testing.T) {
	t.Parallel()
	for name, c := range backProjects() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := renamedByABase(t, c)
			skipped := "std.errors.22"
			if c.rulebook == "second" {
				skipped = "second:" + skipped
			}
			s.skips(t, skipped)
			was := s.backAndForth(t, c, "1.3.0", "1.0.0", "std.errors.2")
			got := s.rowsOfRenamed(t)
			if len(got) == 0 || slices.ContainsFunc(got, func(w model.LockWait) bool { return w.Held != nil }) {
				t.Errorf("the lock has %+v, want rows that hold nothing", got)
			}
			if found, unchecked := s.checked(t, was); len(found) != 0 {
				t.Errorf("check finds %+v (not checked: %+v)", found, unchecked)
			}
		})
	}
}

// takesAll writes a take of the entry of c's rulebook that names each rule of
// it, the second one under id.
func (s severalProject) takesAll(t *testing.T, c backProject, id string) {
	t.Helper()
	var take []any
	for i, r := range c.book(t).Rules {
		name := string(r.ID)
		if i == 1 {
			name = id
		}
		take = append(take, map[string]any{"rule": name})
	}
	var pin map[string]any
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	entries, several := pin["rulebooks"].([]any)
	if !several {
		s.holds(t, "take", take, nil)
		return
	}
	moved, _ := entries[len(entries)-1].(map[string]any)
	moved["take"] = take
	s.holds(t, "rulebooks", entries, nil)
}

// TestAnUpgradeRefusesATakeThatABaseGoingBackWouldLeaveDead: a line of take
// names a rule by the id a later base gave it, and a release goes back to the
// base before, where no rule has that id. The move is refused with the line
// named. A line under the id before stands through both moves. Risk: the rule
// goes out of force with no word.
func TestAnUpgradeRefusesATakeThatABaseGoingBackWouldLeaveDead(t *testing.T) {
	t.Parallel()
	for name, c := range backProjects() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for id, refused := range map[string]bool{"std.errors.22": true, "std.errors.2": false} {
				s := renamedByABase(t, c)
				s.takesAll(t, c, id)
				book := c.book(t)
				limitedBook(&book)
				ownKey(&book)
				s.releasesOnBase(t, c.from, book, baseRelease{"1.3.0", "1.0.0", "std.errors.2", nil}, shipsStandin(t))
				_, r := s.upgrade(t, c.rulebook)
				switch {
				case !refused && r != nil:
					t.Errorf("a take of %s is refused: %s", id, said(r))
				case refused && (r == nil || !strings.Contains(said(r), "the take of "+id+" takes std.errors.22 of "+c.rulebook) ||
					!strings.Contains(said(r), "name std.errors.2 in the line")):
					t.Errorf("a take of %s: %+v", id, r)
				}
			}
		})
	}
}

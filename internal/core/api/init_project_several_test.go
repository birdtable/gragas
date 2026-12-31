package coreapi_test

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// secondFrom is where the second rulebook of a project of two is.
const secondFrom = "https://example.com/second.git"

// twoRulebooks is a project to be set up on the stand-in and on a second
// rulebook, whose second rule says something else under the same id.
func twoRulebooks(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	return twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree })
}

// twoRulebooksOf is twoRulebooks with each release's files as dressed makes
// them, the first's being 0.
func twoRulebooksOf(t *testing.T, dressed func(int, map[string]string) map[string]string, edits ...func(*model.Book)) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	return twoRulebooksAt(t, "repo", dressed, edits...)
}

// twoRulebooksAt is twoRulebooksOf with the project in the folder at.
func twoRulebooksAt(t *testing.T, at string, dressed func(int, map[string]string) map[string]string, edits ...func(*model.Book)) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	book := followedBook(t)
	tree, _ := parentRelease(bookText(t, book))
	w, _, f := projectInitWorldOf(t, dressed(0, tree), "")
	root := w.Seed(at, gitDir())
	book.Identity.Name = "second"
	book.Rules = slices.Clone(book.Rules)
	book.Rules[1].Statement += " Apart."
	for _, edit := range edits {
		edit(&book)
	}
	more, _ := parentRelease(bookText(t, book))
	hash := w.SeedAnnotatedRelease(secondFrom, "v1.0.0", "second", dressed(1, more))
	w.CommitTip(secondFrom, "README.md", "a rulebook\n")
	f.More = []coreapi.FurtherRulebook{{Rulebook: "second", Source: secondFrom, Version: "1.0.0", ContentHash: hash}}
	return w, root, f
}

// TestInitSetsUpAProjectOfSeveralRulebooks: init given two rulebooks writes a
// pin that lists both and a lock that holds a release of each, its yes in the
// history, and a second run changes nothing. A hash not given is taken from
// each release's own tag. Risk: a rulebook named to init is left out of the pin
// or the lock, or is held to the other's hash.
func TestInitSetsUpAProjectOfSeveralRulebooks(t *testing.T) {
	t.Parallel()
	for name, hashes := range map[string]bool{"hashes given": true, "hashes read": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooks(t)
			want := []string{f.ContentHash, f.More[0].ContentHash}
			if !hashes {
				f.ContentHash, f.More[0].ContentHash = "", ""
				f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
				f = f.AtItsHash(t.Context(), w.Ports(), root)
			}
			done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if done.Word != model.Done {
				t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			text, _ := w.File(root, ".gragas/pin.json")
			pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(text))
			if err != nil || len(pin.More) != 1 || pin.Rulebook != "fixture-parent" || pin.More[0].Rulebook != "second" || pin.More[0].Source != secondFrom || pin.More[0].Version != "1.0.0" {
				t.Fatalf("the pin holds %s, %v", text, err)
			}
			text, _ = w.File(root, ".gragas/lock.json")
			lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
			if err != nil || len(lock.Rulebooks) != 2 {
				t.Fatalf("the lock holds %s, %v", text, err)
			}
			for i, r := range lock.Rulebooks {
				if r.Release != pin.Entries()[i].Rulebook || r.Fingerprint != want[i] || len(r.Files) == 0 {
					t.Errorf("entry %d of the lock is %+v", i, r)
				}
			}
			history, _ := w.File(root, ".gragas/history.jsonl")
			for _, entry := range []string{"release:fixture-parent@0.9.0", "release:second@1.0.0"} {
				if !strings.Contains(history, entry) {
					t.Errorf("the history lacks %s: %s", entry, history)
				}
			}
			if again := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); again.Word != model.Done || len(again.Changes) != 0 {
				t.Errorf("a second run ends %s: %+v", again.Word, again)
			}
			w.SeedRepo(root, porttest.Repo{})
			w.SeedOutside("/names", "zorbquux\n")
			a := asked()
			a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
			a.Files.Lock = ".gragas/lock.json"
			a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
			if err != nil || len(got.Findings) != 0 {
				t.Errorf("check of what init wrote = %+v, %v; want no finding", got.Findings, err)
			}
		})
	}
}

// TestInitRefusesOneRulebookNamedTwice: the refusal names it.
func TestInitRefusesOneRulebookNamedTwice(t *testing.T) {
	t.Parallel()
	w, _, f := twoRulebooks(t)
	f.More[0].Rulebook = f.Rulebook
	if err := f.Check(w.Ports()); err == nil || !strings.Contains(err.Error(), f.Rulebook+" is named twice") {
		t.Errorf("Check = %v", err)
	}
}

// TestInitAsksForThePublisherOfEachRulebook: the checks of both releases are
// asked for in one line, each entry of the pin names the publishers of its own
// release alone, and a yes to nobody's check is refused. Risk: a publisher
// allowed for one rulebook vouches for another's code.
func TestInitAsksForThePublisherOfEachRulebook(t *testing.T) {
	t.Parallel()
	oak, birch := bookCheck{name: "no-loops", publisher: "@oak", text: "a"}, bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	for name, c := range map[string]struct {
		given         []string
		refused       string
		first, second string
	}{
		"none given": {refused: initApplies + " --publisher @oak --publisher birch"},
		"one of two": {given: []string{"birch"}, refused: initApplies + " --publisher @oak"},
		"nobody's":   {given: []string{"birch", "@oak", "@yew"}, refused: "no check of a release named is by @yew"},
		"both":       {given: []string{"birch", "@oak"}, first: "@oak", second: "birch"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
				return withChecks(t, tree, []bookCheck{oak, birch}[i])
			})
			f.Publishers = c.given
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.refused != "" {
				if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.refused) {
					t.Errorf("it ends %s: %s; want refused with %q", out.Word, said(out.Refusal), c.refused)
				}
				return
			}
			if out.Word != model.Done {
				t.Fatalf("it ends %+v", out)
			}
			text, _ := w.File(root, ".gragas/pin.json")
			pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(text))
			if err != nil || len(pin.More) != 1 || strings.Join(pin.Publishers, " ") != c.first || strings.Join(pin.More[0].Publishers, " ") != c.second {
				t.Errorf("the pin holds %s, %v", text, err)
			}
		})
	}
}

// TestInitNamesTheApprovalOfEachRulebooksPlugins: a plugin of each release has
// no approval, and init names a line for each release. Risk: the second
// rulebook's plugin is run, or left out, with nobody asked.
func TestInitNamesTheApprovalOfEachRulebooksPlugins(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 0 {
			shipsPlugin(t, tree, "standin", places, mergesOwn()...)
			tree["presets/standin/standin.conf"] = placedText
		} else {
			shipsPlugin(t, tree, "other", places, "standin.conf", "other.conf", "standin.conf", "other.conf")
			tree["presets/other/other.conf"] = "other lines\n"
		}
		return tree
	})
	f.Parts = []string{"base"}
	hosted(w, root)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	l := coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init",
		Line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil }}
	ch, err := coreapi.InitProject(w.Ports(), root, f, l, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	out := ch.Apply(t.Context(), "")
	var said []string
	shown, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", shown)
	}
	for _, section := range shown.Plan.Sections {
		said = append(said, section.Lines...)
	}
	for _, want := range []string{"standin 1.0.0 is not approved", "other 1.0.0 is not approved", "--from " + bookFrom + " ", "--from " + secondFrom + " "} {
		if !strings.Contains(strings.Join(said, "\n"), want) {
			t.Errorf("it ends %s and lacks %q:\n%s", out.Word, want, strings.Join(said, "\n"))
		}
	}
	if _, ok := w.File(root, ".gragas/lock.json"); ok {
		t.Error("a lock was written")
	}
}

// TestInitOverAPinOfSeveralRulebooks: over the pin of a set up project that
// lists two, init keeps it where the lock is gone and writes a release of each
// to the new one, and moves the parts the same way; a command that names one of
// the two is refused. Risk: a lock of one release beside a pin that lists two.
func TestInitOverAPinOfSeveralRulebooks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lockGone, one bool
		parts         []string
		refused       string
	}{
		"lock gone":              {lockGone: true, parts: []string{"base"}},
		"lock gone, one named":   {lockGone: true, one: true, parts: []string{"base"}, refused: "--rulebook, --from, --version"},
		"parts moved":            {parts: []string{"base", "std"}},
		"parts moved, one named": {one: true, parts: []string{"base", "std"}, refused: "--rulebook, --from, --version"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooks(t)
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("init ends %+v", done)
			}
			if c.lockGone {
				if err := w.Ports().Writer.Remove(root, ".gragas/lock.json"); err != nil {
					t.Fatal(err)
				}
			}
			pinWas, _ := w.File(root, ".gragas/pin.json")
			f.Parts, f.Moves = c.parts, !c.lockGone
			if c.one {
				f.More = nil
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.refused != "" {
				if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.refused) {
					t.Errorf("it ends %s: %s; want refused with %q", out.Word, said(out.Refusal), c.refused)
				}
				if now, _ := w.File(root, ".gragas/pin.json"); now != pinWas {
					t.Errorf("the pin changed:\n%s", now)
				}
				return
			}
			if out.Word != model.Done {
				t.Fatalf("it ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			text, _ := w.File(root, ".gragas/lock.json")
			lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
			if err != nil || len(lock.Rulebooks) != 2 || lock.Rulebooks[1].Release != "second" {
				t.Errorf("the lock holds %s, %v", text, err)
			}
		})
	}
}

// TestInitRefusesOneSettingTwoRulebooksSetTwoWays: the refusal names the
// setting, both rules, their rulebooks and their values, and nothing is
// written. Risk: a rulebook's setting is taken over another's unsaid.
func TestInitRefusesOneSettingTwoRulebooksSetTwoWays(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	f.Parts = []string{"base", "std"}
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	said := fmt.Sprint(done.Refusal, done.Cause)
	want := "errorlint is set two ways, by rule std.errors.4 of fixture-parent (value true) and by rule second:std.errors.4 of second (value false)"
	if done.Word == model.Done || !strings.Contains(said, want) {
		t.Errorf("init ends %s: %s; want %q", done.Word, said, want)
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("init wrote a pin")
	}
}

// TestInitWritesTheAnswerToTwoRulebooks: init refused over a setting two
// rulebooks set two ways takes --prefer and --choose with it: both are written
// into the pin, the line over both values. Risk: init drops the answer, and
// stays refused or writes a pin that check refuses.
func TestInitWritesTheAnswerToTwoRulebooks(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	f.Parts = []string{"base", "std"}
	f.Books = &coreapi.BookAnswers{Prefer: []string{"second"}, Choose: []coreapi.BookChoice{{Book: "second", Rule: "second:std.errors.4"}}}
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("init ends %s: %v %v", done.Word, done.Refusal, done.Cause)
	}
	pin := mustFile(t, w, root, ".gragas/pin.json")
	for _, want := range []string{`"prefer"`, `"over"`, `"second:std.errors.4"`} {
		if !strings.Contains(pin, want) {
			t.Errorf("the pin lacks %s: %s", want, pin)
		}
	}
}

// TestInitTakesOneSettingTwoRulebooksSetAlike: two rules of two rulebooks that
// say other things and set a setting to one value are no conflict.
func TestInitTakesOneSettingTwoRulebooksSetAlike(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Statement += " Apart."
	})
	f.Parts = []string{"base", "std"}
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if said := fmt.Sprint(done.Refusal, done.Cause); strings.Contains(said, "set two ways") {
		t.Errorf("init ends %s: %s", done.Word, said)
	}
}

// checkedAfterInit is what check says of the project init made at root, with
// pin as its pin.
func checkedAfterInit(t *testing.T, w *porttest.World, root model.Root, pin string) error {
	t.Helper()
	files := gitDir()
	files[".gragas/pin.json"] = pin
	for _, path := range []string{".gragas/lock.json", ".gragas/history.jsonl"} {
		files[path], _ = w.File(root, path)
	}
	w.Seed(string(root), files)
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	return err
}

// TestCheckRefusesOneSettingTwoRulebooksSetTwoWays: a part the project takes on
// later can bring two rules that differ, and check refuses them as init does.
func TestCheckRefusesOneSettingTwoRulebooksSetTwoWays(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	more := strings.Replace(pin, `"part:base"`, `"part:base", "part:std"`, 1)
	if more == pin {
		t.Fatalf("the pin names no part to add to: %s", pin)
	}
	err := checkedAfterInit(t, w, root, more)
	if err == nil || !strings.Contains(err.Error(), "errorlint is set two ways") {
		t.Errorf("check = %v", err)
	}
	skipped := strings.Replace(more, "{", `{"skip": [{"rule": "second:std.errors.4", "reason": "ours says the other"}],`, 1)
	if err := checkedAfterInit(t, w, root, skipped); err != nil && strings.Contains(err.Error(), "set two ways") {
		t.Errorf("check with the rule skipped = %v", err)
	}
}

// TestCheckListNamesTheRulebookOfEachRule: the list of a project of two names
// each rule's rulebook, a shared rule's first. Risk: a rule of a later
// rulebook is listed as the first's.
func TestCheckListNamesTheRulebookOfEachRule(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	f.Parts = []string{"base", "std"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	from := map[model.RuleID]string{}
	for _, r := range got.Listed {
		from[r.Rule] = r.From
	}
	for id, want := range map[model.RuleID]string{
		"std.errors.1": "fixture-parent", "std.errors.2": "fixture-parent", "second:std.errors.2": "second",
	} {
		if from[id] != want {
			t.Errorf("%s is from %q, want %q: %v", id, from[id], want, from)
		}
	}
}

// TestAPersonMovesOneRulebookByHand: a version written for the second rulebook
// in the pin, and the lock taken away, is followed by init, whose plan names
// that rulebook as the one that moves; the pin stays as written and the first
// rulebook's row of the lock comes back as it was. Risk: a project of several
// rulebooks can never take a new release, or a move goes unsaid.
func TestAPersonMovesOneRulebookByHand(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init %+v %v", done.Refusal, done.Cause)
	}
	book := followedBook(t)
	book.Identity.Name = "second"
	book.Rules[2].Statement += " New."
	more, _ := parentRelease(bookText(t, book))
	w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", more)

	pin, _ := w.File(root, ".gragas/pin.json")
	lock, _ := w.File(root, ".gragas/lock.json")
	history, _ := w.File(root, ".gragas/history.jsonl")
	files := gitDir()
	files[".gragas/pin.json"] = strings.Replace(pin, `"1.0.0"`, `"1.1.0"`, 1)
	files[".gragas/history.jsonl"] = history
	w.Seed(string(root), files)

	g := f
	g.More = []coreapi.FurtherRulebook{{Rulebook: "second", Source: secondFrom, Version: "1.1.0"}}
	g.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	g.ContentHash = ""
	g = g.AtItsHash(t.Context(), w.Ports(), root)
	ch := newProjectInit(t, w, root, g, true)
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("init over the moved pin %+v %v", done.Refusal, done.Cause)
	}
	said := fmt.Sprintf("%+v", done.Plan.Sections)
	if !strings.Contains(said, "the rulebook second moves from 1.0.0") || strings.Contains(said, "the rulebook fixture-parent moves") {
		t.Errorf("the plan does not name the rulebook that moves, and it alone: %s", said)
	}
	if got, _ := w.File(root, ".gragas/pin.json"); got != files[".gragas/pin.json"] {
		t.Errorf("the pin was written again: %s", got)
	}
	was, now := lockRows(t, lock), lockRows(t, mustFile(t, w, root, ".gragas/lock.json"))
	if len(now) != 2 || !reflect.DeepEqual(now[0], was[0]) || now[1].Version != "1.1.0" {
		t.Errorf("the lock's rows are %+v, want the first as it was (%+v) and the second at 1.1.0", now, was[0])
	}
}

func lockRows(t *testing.T, text string) []model.LockRulebook {
	t.Helper()
	got, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return got.Rulebooks
}

func mustFile(t *testing.T, w *porttest.World, root model.Root, path string) string {
	t.Helper()
	text, ok := w.File(root, path)
	if !ok {
		t.Fatalf("no %s", path)
	}
	return text
}

// TestWhatOneReleaseAloneCanDoIsRefusedOfSeveral: a flag or a command that
// takes one release is refused over two rulebooks, naming both and what to do
// instead. Risk: the first
// rulebook's release answers for both, unsaid.
func TestWhatOneReleaseAloneCanDoIsRefusedOfSeveral(t *testing.T) {
	t.Parallel()
}

// TestThePlanOfSeveralRulebooksSaysEachShare: beside the count of the rules
// that apply, the plan says how many each rulebook holds. Risk: a person says
// yes to rules with no word of whose they are.
func TestThePlanOfSeveralRulebooksSaysEachShare(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	f.Parts = []string{"base", "std"}
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("preview %+v", out)
	}
	var got []string
	for _, s := range out.Plan.Sections {
		if s.Title == "the rules that apply" {
			got = s.Lines
		}
	}
	for _, want := range []string{"of them are of the rulebook fixture-parent", "of the rulebook second"} {
		if !strings.Contains(strings.Join(got, "\n"), want) {
			t.Errorf("no line says %q:\n%s", want, strings.Join(got, "\n"))
		}
	}
}

// TestAProjectOfThreeRulebooksIsSetUpAndChecked: init writes the pin's three
// entries and a release of each, the plan says each one's share, and check
// lists a rule of each under its name. Risk: a third rulebook is dropped where
// two are kept.
func TestAProjectOfThreeRulebooksIsSetUpAndChecked(t *testing.T) {
	t.Parallel()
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
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	plan := fmt.Sprint(done.Plan.Sections)
	for _, name := range []string{"of the rulebook fixture-parent", "of the rulebook second", "of the rulebook third"} {
		if !strings.Contains(plan, name) {
			t.Errorf("the plan has no line %q: %s", name, plan)
		}
	}
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	from := map[string][]model.RuleID{}
	for _, r := range got.Listed {
		from[r.From] = append(from[r.From], r.Rule)
	}
	for _, name := range []string{"fixture-parent", "second", "third"} {
		if len(from[name]) == 0 {
			t.Errorf("no rule is listed of %s: %v", name, from)
		}
	}
}

// TestThePluginsOfBothRulebooksAreApprovedTogether: once init has set the
// project up, the plugins of its lock are those of both releases, one digest
// approves them together, and the plan's line for CI is over both.
//
// Risk: the second rulebook's plugin is never shown, so its checks never run,
// or CI approves the first rulebook's alone.
func TestThePluginsOfBothRulebooksAreApprovedTogether(t *testing.T) {
	t.Parallel()
	var trees []map[string]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		// both ship standin, and the second one more
		shipsPlugin(t, tree, "standin", places, mergesOwn()...)
		tree["presets/standin/standin.conf"] = placedText
		if i > 0 {
			shipsPlugin(t, tree, "other", extending)
			tree["presets/other/other.conf"] = "other lines\n"
		}
		trees = append(trees, tree)
		return tree
	})
	f.Parts = []string{"base"}
	for _, tree := range trees {
		approvesShipped(w, tree)
	}
	hosted(w, root)
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	p := w.Ports()
	b := coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: releasesCache, PinFile: ".gragas/pin.json", Lock: ".gragas/lock.json",
	})
	shown, err := coreapi.ShowLock(t.Context(), b, p.Trust, p.Tree, root)
	if err != nil {
		t.Fatalf("ShowLock: %v", err)
	}
	var names []string
	for _, a := range shown {
		names = append(names, a.Name)
	}
	if !slices.Equal(names, []string{"standin", "other"}) {
		t.Fatalf("the plugins shown are %v; want those of both rulebooks", names)
	}
	sum, err := coreapi.LockRows(shown)
	if err != nil {
		t.Fatalf("LockRows: %v", err)
	}
	var said []string
	for _, section := range done.Plan.Sections {
		said = append(said, section.Lines...)
	}
	if !strings.Contains(strings.Join(said, "\n"), string(sum)) {
		t.Errorf("no line approves both as %s:\n%s", sum, strings.Join(said, "\n"))
	}
}

// TestExplainShowsThePairOfALaterRulebooksRule: explain reads the pair of a
// rule written <book>:<id> from that rulebook's release.
//
// Risk: a release that holds a pair is said to hold none, or the pair of the
// first rulebook's rule of the same id is shown for it.
func TestExplainShowsThePairOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	id := string(followedBook(t).Rules[1].ID)
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		word := []string{"first", "second"}[i]
		tree["pairs/"+id+"/1/good.go"], tree["pairs/"+id+"/1/bad.go"] = word+" good\n", word+" bad\n"
		return tree
	})
	f.Parts = []string{"base"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	p := w.Ports()
	a := coreapi.ProjectAsk{}
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}
	for asked, want := range map[string]string{id: "first good\n", "second:" + id: "second good\n"} {
		got, err := coreapi.ExplainProject(t.Context(), p, string(root), ".gragas/pin.json", []string{asked}, a)
		if err != nil {
			t.Fatalf("explain %s: %v", asked, err)
		}
		var shown []string
		if got.Says != nil && got.Says.Pair != nil {
			shown = append(shown, fmt.Sprint(got.Says.Pair.Good))
		} else {
			t.Logf("%+v", got.Says)
		}
		if len(shown) != 1 || !strings.Contains(shown[0], strings.TrimSpace(want)) {
			t.Errorf("explain %s shows the pair %q; want that of %q", asked, shown, want)
		}
	}
}

// TestInitOverSeveralKeepsTheCommitItsLockHoldsOfEach: a later rulebook's tag
// that names another commit with the same tree leaves the lock's commit as it
// was, and init warns of it, naming the version. Risk: only the first
// rulebook's commit is held, and the other's moved tag is written over unsaid.
func TestInitOverSeveralKeepsTheCommitItsLockHoldsOfEach(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	commit := func() string {
		t.Helper()
		lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(mustFile(t, w, root, ".gragas/lock.json")))
		if err != nil {
			t.Fatal(err)
		}
		return lock.Rulebooks[1].Commit
	}
	run := func() {
		t.Helper()
		out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		if out.Word != model.Done {
			t.Fatalf("init ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
		}
	}
	run()
	held, now := commit(), strings.Repeat("c", 40)
	if held == "" {
		t.Fatal("the lock names no commit of the second release")
	}
	w.SeedTag(secondFrom, "v1.0.0", now, porttest.TagMessage("second", "1.0.0", f.More[0].ContentHash))
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok && !out.Nothing {
		t.Fatalf("init has no plan: %+v, %v", out.Refusal, out.Cause)
	}
	want := "the lock holds it at " + held + " and it names " + now + " now"
	if !slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
		return s.Title == "warning" && strings.Contains(strings.Join(s.Lines, "\n"), want)
	}) {
		t.Errorf("the plan says %+v, want a warning saying %q", out.Plan.Sections, want)
	}
	if got := commit(); got != held {
		t.Errorf("the lock names the second release at %s, want %s as it was", got, held)
	}
}

// TestInitTakesTheChoiceOfALaterRulebooksRule: --choose names a rule of a
// later rulebook as the rules are joined, <rulebook>:<id>, so three rulebooks
// of which a later one differs are answered, and check asks nothing of the
// pin it wrote. Risk: the flag's colons are read as the start of a reason, and no --choose
// can answer.
func TestInitTakesTheChoiceOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	// what the command reads from --choose third:third:std.errors.4[:why]
	for name, c := range map[string]struct{ reason, want string }{
		"no reason": {"std.errors.4", "the value of third, chosen for the project"},
		"a reason":  {"std.errors.4:why: this", "why: this"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := threeRulebooksOneLooser(t)
			f.Parts = []string{"base", "std"}
			f.Books = &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "third", Rule: "third", Reason: c.reason}}}
			done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if done.Word != model.Done {
				t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			pin := mustFile(t, w, root, ".gragas/pin.json")
			for _, want := range []string{`"third:std.errors.4"`, c.want} {
				if !strings.Contains(pin, want) {
					t.Errorf("the pin lacks %s: %s", want, pin)
				}
			}
			if err := checkedAfterInit(t, w, root, pin); err != nil && strings.Contains(err.Error(), "set two ways") {
				t.Errorf("check = %v", err)
			}
		})
	}
}

// threeRulebooksOneLooser is three rulebooks of which the third gives the
// setting of std.errors.4 a value of its own, asking asks of a project's lines.
func threeRulebooksOneLooser(t *testing.T, asks ...string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Statement += " Second."
	})
	const thirdFrom = "https://example.com/third.git"
	book := followedBook(t)
	book.Identity.Name, book.Identity.Require = "third", asks
	book.Rules = slices.Clone(book.Rules)
	book.Rules[3].Statement += " Third."
	book.Rules[3].Bindings = slices.Clone(book.Rules[3].Bindings)
	book.Rules[3].Bindings[0].Value = false
	tree, _ := parentRelease(bookText(t, book))
	hash := w.SeedAnnotatedRelease(thirdFrom, "v1.0.0", "third", tree)
	w.CommitTip(thirdFrom, "README.md", "a rulebook\n")
	f.More = append(f.More, coreapi.FurtherRulebook{Rulebook: "third", Source: thirdFrom, Version: "1.0.0", ContentHash: hash})
	return w, root, f
}

// TestAChooseWithoutAnAskedFieldWritesNothing: a rulebook asks for approved_by,
// so the line of change --choose would write is refused before the plan, and
// shown with the field to fill in. Risk: the line is written and check is red
// on the command's own pin.
func TestAChooseWithoutAnAskedFieldWritesNothing(t *testing.T) {
	t.Parallel()
	w, root, f := threeRulebooksOneLooser(t, "approved_by")
	f.Parts = []string{"base", "std"}
	f.Books = &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "third", Rule: "third", Reason: "std.errors.4:why"}}}
	done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	said := fmt.Sprintf("%+v %v", done.Refusal, done.Cause)
	for _, want := range []string{
		"a change of third:std.errors.4 needs approved_by, which the rulebook third asks for",
		`"approved_by": "<who agreed>"`, `over [{"book":"fixture-parent","value":true},`,
		`there is no .gragas/pin.json yet`,
	} {
		if done.Word == model.Done || !strings.Contains(said, want) {
			t.Errorf("init ends %s: %s; want a refusal holding %s", done.Word, said, want)
		}
	}
	if _, ok := w.File(root, ".gragas/pin.json"); ok {
		t.Error("the refused init wrote a pin")
	}
}

// TestAChooseAtAFirstInitSaysToWriteThePin: at a first init there is no pin to
// write the line into, so the refusal says to write the file, and init keeps the
// pin a person writes so, with the line it showed. Risk: the refusal names a
// file that is not there, and no way leads on.
func TestAChooseAtAFirstInitSaysToWriteThePin(t *testing.T) {
	t.Parallel()
	asked := []string{"approved_by"}
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		if i > 0 {
			return tree
		}
		first := followedBook(t)
		first.Identity.Require = asked
		tree, _ = parentRelease(bookText(t, first))
		return tree
	}, func(b *model.Book) {
		b.Identity.Require = asked
		b.Rules[3].Statement += " Second."
		b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
		b.Rules[3].Bindings[0].Value = false
	})
	f.ContentHash = ""
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	f = f.AtItsHash(t.Context(), w.Ports(), root)
	f.Parts = []string{"base", "std"}
	refused := f
	refused.Books = &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "second", Reason: "std.errors.4:why"}}}
	done := newProjectInit(t, w, root, refused, true).Apply(t.Context(), "")
	said := fmt.Sprint(done.Cause)
	const before = `there is no .gragas/pin.json yet: write it with "format": 1, "rulebooks", "tags" and this line in "change", with what stands in <> filled in: `
	_, shown, found := strings.Cut(said, before)
	line, _, ended := strings.Cut(shown, ", then run gragas init without the flags that the file answers")
	if done.Word == model.Done || !found || !ended {
		t.Fatalf("init ends %s: %+v %v; want a refusal that says to write the pin", done.Word, done.Refusal, done.Cause)
	}
	book := func(name, from, version string) string {
		return fmt.Sprintf(`{"name": %q, "source": %q, "version": %q}`, name, from, version)
	}
	pin := fmt.Sprintf(`{"format": 1, "rulebooks": [%s, %s], "tags": ["part:base", "part:std"], "change": [%s]}`+"\n",
		book(f.Rulebook, f.Source, f.Version), book(f.More[0].Rulebook, f.More[0].Source, f.More[0].Version),
		strings.Replace(asMembers(t, line), "<who agreed>", "lead", 1))
	files := gitDir()
	files[".gragas/pin.json"] = pin
	root = w.Seed(string(root), files)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init over the pin written by hand ends %s: %+v, %v\n%s", done.Word, done.Refusal, done.Cause, pin)
	}
	if got, _ := w.File(root, ".gragas/pin.json"); got != pin {
		t.Errorf("init left the pin as %s, want %s", got, pin)
	}
	if _, ok := w.File(root, ".gragas/lock.json"); !ok {
		t.Error("init made no lock")
	}
}

// asMembers is a line of change told in words written as the pin writes it.
func asMembers(t *testing.T, line string) string {
	t.Helper()
	words := regexp.MustCompile(`^rule (\S+), tool (\S+), key (\S+), value (.+?), over (\[.*?\]), ("reason".*)$`)
	if !words.MatchString(line) {
		t.Fatalf("the line shown is %s", line)
	}
	return words.ReplaceAllString(line, `{"rule": "$1", "tool": "$2", "key": "$3", "value": $4, "over": $5, $6}`)
}

// TestTheAgentFilesShowThePairOfALaterRulebooksRule: the review file reads the
// pair of a rule written <book>:<id> from that rulebook's release.
//
// Risk: a later rulebook's rule is asked about with no example, or with the
// first rulebook's example of the same id.
func TestTheAgentFilesShowThePairOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	id := string(followedBook(t).Rules[1].ID)
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		word := []string{"first", "second"}[i]
		tree["pairs/"+id+"/1/good.go"], tree["pairs/"+id+"/1/bad.go"] = word+" good\n", word+" bad\n"
		return tree
	})
	f.Parts = []string{"base"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	p := w.Ports()
	a := coreapi.ProjectAsk{}
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}
	for asked, want := range map[string]string{id: "first good", "second:" + id: "second good"} {
		got, err := coreapi.PairOfPin(t.Context(), p, string(root), a, model.RuleID(asked), 1)
		if err != nil || got == nil || !strings.Contains(fmt.Sprint(got.Good), want) {
			t.Errorf("the pair of %s = %+v, %v; want %q", asked, got, err, want)
		}
	}
}

// TestCheckHoldsTheAgentFilesOfSeveralRulebooks: check finds an agent file of a
// project on two rulebooks that was edited since it was written, and says
// nothing of one that was not.
//
// Risk: the agent files of several are passed over.
func TestCheckHoldsTheAgentFilesOfSeveralRulebooks(t *testing.T) {
	t.Parallel()
	const wrote = "rules\n"
	w, root, f := twoRulebooks(t)
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	p := w.Ports()
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(mustFile(t, w, root, ".gragas/lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	lock.Head().Plugins = append(lock.Head().Plugins, model.LockPlugin{Name: "fixture", Version: "1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)})
	for _, name := range []string{"KEPT.md", "EDITED.md"} {
		lock.Written = append(lock.Written, model.WrittenFile{Path: name, Digest: model.Digest(digest.Prefixed([]byte(wrote))), Plugin: "fixture"})
	}
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{".gragas/lock.json": string(data), "KEPT.md": wrote, "EDITED.md": "by hand\n"} {
		if err := p.Writer.Replace(root, name, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	a.Line = func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	// the harness of the lock is there and not approved, so only the written
	// files are held
	var b porttest.Bundles
	b.Put(string(root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
	ports := w.Ports()
	ports.Bundles = &b
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, g := range got.Findings {
		found = append(found, string(g.Kind)+" "+g.File)
	}
	if !slices.Equal(found, []string{string(model.GateRenderingEdited) + " EDITED.md"}) {
		t.Errorf("check found %v, want the edited agent file alone", found)
	}
}

// TestASecondRulebooksLockHoldsItsOwnRule: the second rulebook locks a rule
// whose id the first has too, with other words, so the project has it as
// second:<id>. A skip of that is a finding that names the second rulebook, and
// a skip of the first's rule is none. Risk: the lock is held under an id no rule
// of the project has, or under the first rulebook's.
func TestASecondRulebooksLockHoldsItsOwnRule(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Identity.Lock = []string{"std.errors.2"}
	})
	f.Parts = []string{"base", "std"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	files := gitDir()
	for _, path := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"} {
		files[path], _ = w.File(root, path)
	}
	pin := files[".gragas/pin.json"]
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	for rule, want := range map[string][]string{
		"second:std.errors.2": {"second:std.errors.2 is locked by the rulebook second, and the line of skip for second:std.errors.2 leaves it out"},
		"std.errors.2":        nil,
	} {
		files[".gragas/pin.json"] = strings.Replace(pin, "{", `{"skip": [{"rule": "`+rule+`", "reason": "r"}],`, 1)
		w.Seed(string(root), files)
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, x := range ofKind(got, model.GateLockedRule) {
			found = append(found, x.Msg)
		}
		if !slices.Equal(found, want) {
			t.Errorf("a skip of %s: check finds %q, want %q", rule, found, want)
		}
	}
}

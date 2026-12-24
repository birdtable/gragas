package coreapi_test

import (
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	initApplies = "gragas init --kind project --apply"
	lockPath    = ".gragas/lock.json"
)

// initTaking is a world whose source holds release 0.9.0 with checks in it, and
// the form that sets a project up on it with given said yes to.
func initTaking(t *testing.T, given []string, checks ...bookCheck) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	files, _ := parentRelease(followed(t))
	w, root, f := projectInitWorldOf(t, withChecks(t, files, checks...), "")
	f.Publishers = given
	return w, root, f
}

// yesRuns numbers the runs of yesIn, as the journal takes an id once.
var yesRuns atomic.Int32

// yesIn is the yes alone in the project root of w is set up as.
func yesIn(w *porttest.World, root model.Root, names string, given ...string) *coreapi.Change {
	ask := coreapi.ProjectAsk{NamesFile: names, Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}}
	l := coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}
	return coreapi.PublishersIn(w.Ports(), root, coreapi.PublishersAsk{Given: given, Project: ask}, l, "yes-"+strconv.Itoa(int(yesRuns.Add(1))), "v0.0.0-test")
}

// asBefore reports each file that differs between was and is.
func asBefore(t *testing.T, was, is map[string]string) {
	t.Helper()
	for p := range was {
		if is[p] != was[p] {
			t.Errorf("%s changed:\n%s", p, is[p])
		}
	}
	for p := range is {
		if _, ok := was[p]; !ok {
			t.Errorf("%s was written:\n%s", p, is[p])
		}
	}
}

// TestInitAsksForThePublisherOfACheck: init on a release with checks says each
// one's publisher and the line that says yes to them all; applied without that
// yes it is refused with nothing written, and with it the pin names them and
// the history holds each check with its digest. Risk: a project is set up on
// code nobody was asked about.
func TestInitAsksForThePublisherOfACheck(t *testing.T) {
	t.Parallel()
	oak, birch := bookCheck{name: "no-loops", publisher: "@oak", text: "a"}, bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	for name, c := range map[string]struct {
		given []string
		open  []string // the checks still asked for, each by its first words
		next  string
		pin   string // the publishers the pin names after an apply, "" for one refused
	}{
		"none given":      {open: []string{"no-loops by @oak, ", "no-dots by birch, "}, next: initApplies + " --publisher @oak --publisher birch"},
		"one of two":      {given: []string{"birch"}, open: []string{"no-loops by @oak, "}, next: initApplies + " --publisher @oak"},
		"both":            {given: []string{"birch", "@oak"}, pin: "@oak birch"},
		"one named twice": {given: []string{"birch", "@oak", "birch"}, pin: "@oak birch"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := initTaking(t, c.given, oak, birch)
			ch := newProjectInit(t, w, root, f, true)
			shown, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", shown)
			}
			open := sectionOf(shown.Plan, openTitle)
			for _, want := range c.open {
				if !strings.Contains(open, want+"sha256:") {
					t.Errorf("the plan says of open checks\n%s\nwant %q and a digest", open, want)
				}
			}
			if _, next, words := ch.Unanswered(); next != c.next || words {
				t.Errorf("the way on is %q (words: %v), want %q", next, words, c.next)
			}
			out := ch.Apply(t.Context(), "")
			if c.pin == "" {
				if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.next) {
					t.Errorf("it ended %+v, want refused with %q", out, c.next)
				}
				asBefore(t, nil, heldFiles(t, w, root))
				return
			}
			if out.Word != model.Done || open != "" {
				t.Fatalf("it ended %+v with open checks %q, want done with none", out, open)
			}
			if got := publishersIn(t, w, root); got != c.pin {
				t.Errorf("the pin names %q, want %q", got, c.pin)
			}
			for _, b := range []bookCheck{oak, birch} {
				if h := historyOf(w, root); !strings.Contains(h, "release:fixture-parent@0.9.0 publisher:"+b.publisher+" check:"+b.name) || !strings.Contains(h, b.digest(t)) {
					t.Errorf("the history lacks %s with its digest:\n%s", b.name, h)
				}
			}
		})
	}
}

// TestAYesIsKeptForOneSource: over a pin that names a check's publisher, init on
// a release of the same rulebook and source asks no more, and on one from
// another source it asks again. Risk: a yes to a name under one source is taken
// for the same name under another.
func TestAYesIsKeptForOneSource(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ source, open string }{
		"the same source": {source: bookFrom},
		"another source":  {source: "https://example.com/before.git", open: "no-dots by birch, "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := initTaking(t, nil, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			w.SeedAnnotatedRelease(c.source, "v0.8.0", "fixture-parent", sourceTree())
			pin := strings.Replace(handPin(porttest.TreeSum(sourceTree())), bookFrom, c.source, 1)
			w.Seed(string(root), map[string]string{pinFile: pinTaking(pin, "birch")})
			shown, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", shown)
			}
			if got := sectionOf(shown.Plan, openTitle); (got == "") != (c.open == "") || !strings.HasPrefix(got, c.open) {
				t.Errorf("the plan says of open checks %q, want %q", got, c.open)
			}
		})
	}
}

// TestInitTakesNoReleaseWhoseChecksDisagreeWithItsTable: a check whose files
// have another digest than its row, a folder no row names and a row with no
// folder are refused with the check named, though its publisher has the yes, and
// nothing is written. Risk: a yes to a check's digest covers other files.
func TestInitTakesNoReleaseWhoseChecksDisagreeWithItsTable(t *testing.T) {
	t.Parallel()
	for name, spoil := range disagreements() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, _ := parentRelease(followed(t))
			files = withChecks(t, files, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			spoil(files)
			w, root, f := projectInitWorldOf(t, files, "")
			f.Publishers = []string{"birch"}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || !strings.Contains(said(out.Refusal), "no-") {
				t.Errorf("it ended %+v, want refused with the check named", out)
			}
			asBefore(t, nil, heldFiles(t, w, root))
		})
	}
}

// TestInitRefusesAYesToNothing: a name no check of the release bears, and a
// word that is no publisher's name, are refused with nothing written. Risk: a
// yes stands in the pin that nobody was shown the reason for.
func TestInitRefusesAYesToNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ given, says string }{
		"a name no check bears": {given: "maple", says: "no check of release 0.9.0 of fixture-parent is by maple"},
		"no name":               {given: "", says: "--publisher"},
		"a line of its own":     {given: "birch\nmaple", says: "--publisher"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := initTaking(t, []string{c.given}, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.says) {
				t.Errorf("it ended %+v, want refused saying %q", out, c.says)
			}
			asBefore(t, nil, heldFiles(t, w, root))
		})
	}
}

// TestAYesAloneWritesThePinAndTheHistory: in a project that is set up, init with
// --publisher alone writes the name to the pin and each check to the history,
// and leaves the lock and the state as they are; the same yes again writes
// nothing. Risk: a yes that moves the release with it, or that leaves no line.
func TestAYesAloneWritesThePinAndTheHistory(t *testing.T) {
	t.Parallel()
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	w, root := setUp(t, birch)
	before := heldFiles(t, w, root)
	out := yesIn(w, root, "", "birch").Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing {
		t.Fatalf("it ended %+v, want done", out)
	}
	after := heldFiles(t, w, root)
	if got := publishersIn(t, w, root); got != "birch" {
		t.Errorf("the pin names %q, want birch", got)
	}
	if after[lockPath] != before[lockPath] || after[stateFile] != before[stateFile] {
		t.Error("the yes changed the lock or the state file")
	}
	added, grown := strings.CutPrefix(after[format.ProjectHistoryFile], before[format.ProjectHistoryFile])
	if !grown || !strings.Contains(added, "publisher:birch check:no-dots") || !strings.Contains(added, birch.digest(t)) {
		t.Errorf("the history gained\n%s\nwant the check and its digest", added)
	}
	if again := yesIn(w, root, "", "birch").Apply(t.Context(), ""); again.Word != model.Done || !again.Nothing {
		t.Errorf("the same yes again ended %+v, want done with nothing to write", again)
	}
	asBefore(t, after, heldFiles(t, w, root))
}

// setUp is a project on release 0.9.0 with checks, whose pin names no publisher
// of them, as one set up before a pin named any.
func setUp(t *testing.T, checks ...bookCheck) (*porttest.World, model.Root) {
	t.Helper()
	var given []string
	for _, c := range checks {
		given = append(given, c.publisher)
	}
	w, root, f := initTaking(t, given, checks...)
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the project was not set up: %+v", out)
	}
	files := heldFiles(t, w, root)
	pin, named := files[pinFile], publishersNamed(files[pinFile])
	if named == "" {
		t.Fatalf("the pin names no publisher:\n%s", pin)
	}
	files[pinFile] = strings.Replace(pin, named, "", 1)
	files[".git"] = "gitdir: elsewhere\n"
	return w, w.Seed(string(root), files)
}

// publishersNamed is the publishers member of pin with the comma after it, ""
// for a pin with none.
func publishersNamed(pin string) string {
	_, rest, ok := strings.Cut(pin, `"publishers":[`)
	if !ok {
		return ""
	}
	names, _, _ := strings.Cut(rest, "],")
	return `"publishers":[` + names + "],"
}

// TestAYesAloneIsRefused: a yes to a name no check bears, one in a project with
// no pin, and one where the lock holds another release than the pin each write
// nothing and say the way on, a listed name hidden. Risk: a yes for one release
// is taken as one for another.
func TestAYesAloneIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		given, names string
		edit         func(files map[string]string)
		word         model.Word
		says         []string
	}{
		"a name no check bears": {given: "maple", word: model.Refused, says: []string{"no check of release 0.9.0 of fixture-parent is by maple"}},
		"a listed name no check bears": {given: madeUpName, names: madeUpHash(), word: model.Refused,
			says: []string{"no check of release 0.9.0 of fixture-parent is by <name>"}},
		"no pin": {given: "birch", edit: func(f map[string]string) { delete(f, pinFile) },
			word: model.NotReady, says: []string{"the project has no .gragas/pin.json"}},
		"a lock at another release": {given: "birch",
			edit: func(f map[string]string) { f[lockPath] = strings.Replace(f[lockPath], `"0.9.0"`, `"0.8.0"`, 1) },
			word: model.Refused, says: []string{"hold two releases", "gragas upgrade --publisher birch"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := setUp(t, bookCheck{name: "no-dots", publisher: "birch", text: "b"})
			if c.edit != nil {
				files := heldFiles(t, w, root)
				c.edit(files)
				w.Seed(string(root), files)
			}
			names := ""
			if c.names != "" {
				names = "/names"
				w.SeedOutside(names, c.names)
			}
			before := heldFiles(t, w, root)
			out := yesIn(w, root, names, c.given).Apply(t.Context(), "")
			got := said(out.Refusal)
			if out.Word != c.word || strings.Contains(got, madeUpName) {
				t.Errorf("it ended %s saying\n%s\nwant %s and no listed name", out.Word, got, c.word)
			}
			for _, want := range c.says {
				if !strings.Contains(got, want) {
					t.Errorf("it says\n%s\nwant %q", got, want)
				}
			}
			asBefore(t, before, heldFiles(t, w, root))
		})
	}
}

package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
)

// The hash of zorbquux, as a names list holds it.
const endingsList = "686869264faf15f92223468b7ace456406cc169c0c12362bc20410dd8c7bbd87\n"

// pinOf is a pin of release 1.0.0 of rulebook, whose content hash is no
// release's.
func pinOf(rulebook string) string {
	return `{"content_hash":"t2:` + strings.Repeat("0", 64) + `","format":1,"rulebook":"` + rulebook + `","source":"` + lineFrom +
		`","tags":["part:base"],"version":"1.0.0"}` + "\n"
}

// TestACheckThatEndsEarlyHidesAListedName: a run of check that ends before its
// document says no listed name, under --json or on the screen; a list that
// cannot be read is said alone.
//
// Risk: the ending's sentence, taken out of a masked error, is printed as it
// is. Planted: no masked in session.end.
func TestACheckThatEndsEarlyHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	seeded := func(files map[string]string) func(*testing.T) *journalProcess {
		// written here: the two forms of a case run side by side
		files[".git"] = "gitdir: x\n"
		return func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, nil)
			j.sc.out.Seed(".", files)
			return j
		}
	}
	// a project whose release was fetched, with a name in a records file
	records := func(t *testing.T) *journalProcess {
		t.Helper()
		j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
		if code := j.run(); code != exit.Done {
			t.Fatalf("init ends %d\n%s", code, j.told())
		}
		j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"),
			".gragas/waivers.jsonl": `{"format":1,"` + name + `":1}` + "\n"})
		return j
	}
	for what, c := range map[string]struct {
		project     func(t *testing.T) *journalProcess
		list        string
		says, never string
	}{
		"a pin of a listed rulebook": {seeded(map[string]string{pinPath: pinOf(name)}), endingsList, "<name>", name},
		"a records file with a name": {records, endingsList, "<name>", name},
		// the first ending names the source
		"a list that cannot be read": {seeded(map[string]string{pinPath: pinOf(name)}), "(\n", "the names file", lineFrom},
	} {
		for how, args := range map[string][]string{"screen": {"check"}, "--json": {"check", "--json"}} {
			t.Run(what+" "+how, func(t *testing.T) {
				t.Parallel()
				j := c.project(t)
				before := len(j.told() + sayOf(j))
				j.sc.out.SeedOutside(namesAt(), c.list)
				j.p.Config.NamesFile = namesAt()
				var out strings.Builder
				j.p.Args, j.p.Stdout = args, &out
				code := j.run()
				all := (j.told() + sayOf(j))[before:] + strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(out.String())
				if code == exit.Done || strings.Contains(all, c.never) || !strings.Contains(all, c.says) {
					t.Errorf("exit %d: %q is said, or %q is not:\n%s", code, c.never, c.says, all)
				}
			})
		}
	}
}

// TestAnEndingHidesAPathTakenOutOfItsError: the sentence Reason gives for a
// parent file is masked, though Reason takes it from inside a
// masked error.
func TestAnEndingHidesAPathTakenOutOfItsError(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	j := newJournal(t, nil, "check")
	j.sc.out.SeedOutside(namesAt(), endingsList)
	j.p.Config.NamesFile = namesAt()
	err := coreapi.MaskRefusal(j.p.World.Owned, namesAt(), &coreapi.ParentError{Msg: name + "/a.yaml is written in a newer format"})
	got := (&session{p: j.p}).masked(ending{what: coreapi.Reason(err), next: name, said: name, steps: []string{name}})
	if all := got.what + got.next + got.said + strings.Join(got.steps, ""); strings.Contains(all, name) {
		t.Errorf("ending = %+v", got)
	}
}

// TestAnEndingThatRefusesTheNamesPathIsSaidAsItIs: a names file's path the
// settings did not take names no list to mask with, and the refusal of it,
// which holds no part of the path, is the ending. Any other ending of such a
// run still says only why the list was not used.
func TestAnEndingThatRefusesTheNamesPathIsSaidAsItIs(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	j.p.Config.NamesFile = "zebra/list.txt"
	s := &session{p: j.p}
	refusal := config.NamesPathRefusal("zebra/list.txt")
	if refusal == "" {
		t.Fatal("the path is taken")
	}
	if got := s.masked(ending{what: refusal, next: "unset it"}); got.what != refusal || got.next != "unset it" {
		t.Errorf("the refusal ends %+v", got)
	}
	if got := s.masked(ending{what: "zorbquux", next: "zorbquux"}); got.what == "zorbquux" || got.next != "" {
		t.Errorf("another ending is %+v", got)
	}
}

// TestAnAnswerUnderARefusedNamesPathSaysTheRefusal: a --json, a --sarif and a
// --help --json run whose names file's path the settings did not take say their
// refusal of it, with its next line, and no part of the path.
//
// Risk: the answer is given up as under a list that cannot be read, and the
// variable to mend is not named.
func TestAnAnswerUnderARefusedNamesPathSaysTheRefusal(t *testing.T) {
	t.Parallel()
	const path = "zebra/list.txt"
	refusal := config.NamesPathRefusal(path)
	for how, args := range map[string][]string{
		"--json":        {"check", "--json"},
		"--sarif":       {"validate", "--sarif"},
		"--help --json": {"check", "--help", "--json"},
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			j := newJournal(t, nil, args...)
			j.p.Config.NamesFile = path
			j.p.Problem = config.NamesPathProblem(path)
			var out strings.Builder
			j.p.Stdout = &out
			code := j.run()
			all := j.told() + sayOf(j) + out.String()
			for _, screen := range j.sc.diag.Shown {
				all += said(screen)
			}
			if code != exit.Refused || !strings.Contains(all, refusal) || strings.Contains(all, "zebra") || strings.Contains(all, "could not be read") {
				t.Errorf("exit %d:\n%s", code, all)
			}
			if how != "--sarif" && (!strings.Contains(out.String(), `"ended": "refused"`) || !strings.Contains(out.String(), `"next": "unset `)) {
				t.Errorf("the answer:\n%s", out.String())
			}
		})
	}
}

// TestAnAnswerUnderARefusedNamesPathKeepsTheRunsWord: with the home folder
// wrong too the run ends not ready, and so does its answer, which says the
// names path's refusal.
func TestAnAnswerUnderARefusedNamesPathKeepsTheRunsWord(t *testing.T) {
	t.Parallel()
	const path = "zebra/list.txt"
	j := newJournal(t, nil, "check", "--json")
	j.p.Config.NamesFile = path
	j.p.Problem = &config.Problem{Kind: config.NotReady, What: "the home folder is not absolute", Next: "set HOME"}
	var out strings.Builder
	j.p.Stdout = &out
	code := j.run()
	if code != exit.NotReady || !strings.Contains(out.String(), `"ended": "not ready"`) || !strings.Contains(out.String(), `"kind": "not-ready"`) ||
		!strings.Contains(out.String(), config.NamesPathRefusal(path)) || strings.Contains(out.String(), "zebra") {
		t.Errorf("exit %d:\n%s", code, out.String())
	}
}

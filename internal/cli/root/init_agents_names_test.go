package root

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// optsInAgain opts a project in to the harness helper, edits a file of it, takes
// another away and runs init with args under the names list list, "" for none. It
// answers that run and all it said.
func optsInAgain(t *testing.T, list string, args ...string) (j *journalProcess, code int, said string) {
	t.Helper()
	j = withHarness(t, nil, "--agents", "helper", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("opt in: exit %d\n%s", code, j.told()+sayOf(j))
	}
	if err := j.sc.out.Ports().Writer.Replace(j.root, ".helper/demo-base.md", []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	if err := j.sc.out.Ports().Writer.Remove(j.root, ".helper/RULES.md"); err != nil {
		t.Fatal(err)
	}
	if list != "" {
		j.p.Config.NamesFile = filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(j.p.Config.NamesFile, list)
	}
	j.p.Args = append([]string{"init"}, args...)
	j.sc.out.Said, j.sc.out.Shown = nil, nil
	code = j.run()
	return j, code, j.told() + sayOf(j)
}

// TestInitsOptInHidesAListedName: what init --agents says of a harness, in its
// plan and after a run given --apply, holds no listed name, and no line to type
// holds the mask: the line that opts in again is left to words, and the hook's
// line is not given where the list would change a word of it.
//
// Risk: init says a listed name an upgrade of the same harness hides, or a
// person types the mask. Planted: the kept lines, the hook lines and the
// section's shown form each made with every word as it is.
func TestInitsOptInHidesAListedName(t *testing.T) {
	t.Parallel()
	const (
		again  = "delete it and run `gragas init --kind project --agents helper` again"
		worded = "delete it and opt the harness in again"
		hook   = "that runs: gragas query rules-for-files --file-at tool_input.file_path --hook"
		held   = "The line it runs holds a word that is not shown, and is not given."
	)
	for name, c := range map[string]struct {
		list         string
		plan         string // said by the plan alone
		says, hidden []string
	}{
		"no list":               {"", "write .helper/RULES.md", []string{again, hook, ".helper/demo-base.md, edited"}, nil},
		"another name":          {"^help$\n", "what changes for helper 1.0.0", []string{again, hook, ".helper/demo-base.md, edited"}, nil},
		"the harness":           {"^helper$\n", "what changes for <name> 1.0.0", []string{worded, hook, ".<name>/demo-base.md, edited"}, []string{"--agents helper", "helper 1.0.0", "--agents <name>"}},
		"a file":                {"^demo-base.md$\n", "write .helper/RULES.md", []string{again, hook, ".helper/<name>, edited"}, []string{"demo-base.md"}},
		"a word of the hook":    {"^rules-for-files$\n", "write .helper/RULES.md", []string{again, held}, []string{"rules-for-files", "query <name>"}},
		"the harness, anywhere": {"helper\n", "what changes for <name> 1.0.0", []string{worded, "<name>/demo-base.md, edited"}, []string{"helper", "--agents <name>"}},
	} {
		for _, args := range [][]string{{"--agents", "helper"}, {"--agents", "helper", "--apply"}} {
			t.Run(name+" "+strings.Join(args[2:], ""), func(t *testing.T) {
				t.Parallel()
				_, _, said := optsInAgain(t, c.list, args...)
				if len(args) == 2 && !strings.Contains(said, c.plan) {
					t.Errorf("the plan does not say %q\n%s", c.plan, said)
				}
				for _, want := range c.says {
					if !strings.Contains(said, want) {
						t.Errorf("does not say %q\n%s", want, said)
					}
				}
				for _, not := range c.hidden {
					if strings.Contains(said, not) {
						t.Errorf("says %q\n%s", not, said)
					}
				}
			})
		}
	}
}

// TestInitsOptInUnderAListThatCannotBeReadIsNotReady: nothing is said of the
// harness and nothing is written. The change says so itself, before a refusal
// that names the harness, whatever its caller read of the list.
//
// Risk and planted fault: the plan made with no list where one is set.
func TestInitsOptInUnderAListThatCannotBeReadIsNotReady(t *testing.T) {
	t.Parallel()
	j, code, said := optsInAgain(t, "(\n", "--agents", "helper", "--apply")
	if code != codeOf(model.NotReady) || !strings.Contains(said, "the names file") || strings.Contains(said, "helper") {
		t.Errorf("exit %d\n%s", code, said)
	}
	if got := j.file(".helper/demo-base.md"); got != "mine\n" {
		t.Errorf("the edited file holds %q", got)
	}
	ask := coreapi.ProjectAsk{Files: projectFiles(), NamesFile: j.p.Config.NamesFile}
	lines := coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}
	out := coreapi.AgentsIn(t.Context(), j.p.World, j.root, []string{"zorbquux"}, ask)(lines, "run-9", "v0.0.0-test").Apply(t.Context(), "")
	if out.Refusal != nil || !errors.Is(out.Cause, coreapi.ErrNotReady) || strings.Contains(out.Cause.Error(), "zorbquux") {
		t.Errorf("the change ends %+v", out)
	}
}

// TestInitsRefusalOfAHarnessHidesAListedName: a harness that cannot be opted in
// is refused by its name masked, and with another list by its name.
//
// Risk: a refusal says a name an anchored line of the list holds. Planted: the
// refusal passed on as it is.
func TestInitsRefusalOfAHarnessHidesAListedName(t *testing.T) {
	t.Parallel()
	for under, l := range map[string]struct{ list, want string }{
		"no list":      {"", "no plugin zorbquux is installed in this project"},
		"another name": {"^quux$\n", "no plugin zorbquux is installed in this project"},
		"the harness":  {"^zorbquux$\n", "no plugin <name> is installed in this project"},
	} {
		_, code, said := optsInAgain(t, l.list, "--agents", "zorbquux", "--apply")
		if code != codeOf(model.NotReady) || !strings.Contains(said, l.want) || strings.Contains(l.want, "<name>") && strings.Contains(said, "zorbquux") {
			t.Errorf("under %s: exit %d, want %q\n%s", under, code, l.want, said)
		}
	}
}

// TestInitsLineToApproveIsNotGivenWithAListedName: a harness that is installed
// and not approved ends init not ready on the line that approves it. Under a list
// that holds a part of its name and version the line is not given, on the screen
// or in the document, and init's help stands in its place.
//
// Risk: the reason hides a name and the line under it says it. Planted: ^ and $
// of a list line read as the text's two ends.
func TestInitsLineToApproveIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	const line = "gragas plugin approve helper@1.0.0"
	for name, c := range map[string]struct {
		list, hidden string
	}{
		"no list":               {"", ""},
		"another name":          {"^help$\n", ""},
		"the harness":           {"^helper$\n", "helper"},
		"the harness, anywhere": {"helper\n", "helper"},
		"its version":           {"^1.0.0$\n", "1.0.0"},
	} {
		for how, args := range map[string][]string{"the plan": nil, "applied": {"--apply"}, "the document": {"--json"}, "the document, applied": {"--apply", "--json"}} {
			t.Run(name+", "+how, func(t *testing.T) {
				t.Parallel()
				j := withHarness(t, nil, append([]string{"--agents", "helper"}, args...)...)
				for _, a := range j.sc.out.Approvals() {
					if err := j.sc.out.Ports().Trust.Revoke(t.Context(), a.Digest); err != nil {
						t.Fatal(err)
					}
				}
				if c.list != "" {
					j.p.Config.NamesFile = filepath.Join(testenv.TempDir(t), "names")
					j.sc.out.SeedOutside(j.p.Config.NamesFile, c.list)
				}
				var out strings.Builder
				if strings.HasPrefix(how, "the document") {
					j.p.Stdout = &out
				}
				j.sc.out.Said, j.sc.out.Shown, j.sc.diag.Said = nil, nil, nil
				code := j.run()
				said := j.told() + sayOf(j) + out.String()
				if code != codeOf(model.NotReady) || strings.Contains(said, line) != (c.hidden == "") || strings.Contains(said, "gragas init --help") != (c.hidden != "") {
					t.Errorf("exit %d\n%s", code, said)
				}
				if c.hidden != "" && strings.Contains(said, c.hidden) {
					t.Errorf("says %q\n%s", c.hidden, said)
				}
			})
		}
	}
}

// TestAFailedPlanKeepsTheWordsBesideAListedName: the fault a changed plan failed
// on keeps its sentence, with the name an anchored line of the list holds masked.
//
// Risk: standard error says the name the screen hides. Planted: ^ and $ of a
// list line read as the text's two ends.
func TestAFailedPlanKeepsTheWordsBesideAListedName(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	j.p.Config.NamesFile = namesAt()
	j.sc.out.SeedOutside(namesAt(), "^zorbquux$\n")
	planHost{&session{p: j.p}}.Fault(errors.Join(errors.New("the lock with zorbquux, helper: it is closed"), errors.New("the plugin zorbquux is gone")))
	said := j.told() + sayOf(j)
	if !strings.Contains(said, "the lock with <name>, helper: it is closed") || !strings.Contains(said, "the plugin <name> is gone") {
		t.Errorf("standard error:\n%s", said)
	}
}

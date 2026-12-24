package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeInARulebooksFolderSendsNobodyToInit: in a folder that holds a
// rulebook, where check reads no pin, each project an upgrade would send to
// init ends not ready on why init makes none there, and names no init line.
// What init does not cure ends as in any project.
// Risk: a circle, as init refuses the folder and upgrade names init.
func TestAnUpgradeInARulebooksFolderSendsNobodyToInit(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("0", 64)
	lists := []string{"1.0.0"}
	for name, c := range map[string]struct {
		u    upProject
		word model.Word // of an upgrade init would not cure, "" for one it would
		says string
	}{
		"a pin of a built release, no lock": {u: upProject{lists: lists, pin: "1.0.0"}},
		"a pin of the source, no lock": {u: upProject{lists: lists, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.1.0", porttest.TreeSum(sourceTree()))},
			plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedFolderRelease(upFrom, "v1.1.0", sourceTree())
			}}},
		"a pin in YAML": {u: upProject{lists: lists, pin: "1.0.0", files: map[string]string{pinFile: "",
			".gragas/pin.yaml": "rulebook: fixture-parent\nsource: " + upFrom + "\nversion: 1.0.0\ncontent_hash: " + other + "\nparts: [base]\nformat: 3\n"}}},
		"no pin": {u: upProject{lists: lists, pin: "1.0.0", files: map[string]string{pinFile: ""}}},
		"a release refused, no lock": {u: upProject{lists: lists, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.0", other)}},
			word: model.Refused, says: "hash-mismatch"},
		"a version not listed": {u: upProject{lists: lists, pin: "1.0.0", lock: "1.0.0", given: "1.2.9"}, word: model.Refused, says: "lists no release 1.2.9"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.u.book = true
			_, _, r, err := upgraded(t, c.u)
			if err != nil || r == nil {
				t.Fatalf("ends %v, %v; want a refusal", r, err)
			}
			if c.word != "" {
				if r.Word() != c.word || !strings.Contains(r.Observed(), c.says) {
					t.Errorf("ends %s: %s; want %s, saying %q", r.Word(), r.Observed(), c.word, c.says)
				}
				return
			}
			if r.Word() != model.NotReady || r.Observed() != coreapi.InRulebook || r.Hint() != "gragas validate" {
				t.Errorf("ends %s: %s, on %q; want not ready, %q", r.Word(), r.Observed(), r.Hint(), coreapi.InRulebook)
			}
		})
	}
}

// TestProjectInitSaysWhatTheFirstPinChangesForCheck: in a folder that keeps a
// rulebook in rulebook/ and has no pin, the plan says in one line that check
// there reads the project from then on, and where the rulebook is read; with a
// pin, or with no rulebook, it says nothing of it.
// Risk: a repository whose rulebook check drops out of CI unsaid.
func TestProjectInitSaysWhatTheFirstPinChangesForCheck(t *testing.T) {
	t.Parallel()
	const reads = "gragas check in this folder reads the project from then on"
	for name, c := range map[string]struct {
		book   string
		pinned bool
		want   string
	}{
		"the new form":        {book: "rulebook/rulebook.json", want: reads + ", and the rulebook from inside rulebook/"},
		"tables":              {book: "rulebook/rulebook.jsonl", want: reads + ", and the rulebook from inside rulebook/"},
		"YAML":                {book: "rulebook/rulebook.yaml", want: reads + ", and the rulebook from inside rulebook/"},
		"the old layout":      {book: "rulebook/parts.yaml", want: reads + ", and not the rulebook in rulebook/"},
		"a pin already there": {book: "rulebook/rulebook.jsonl", pinned: true},
		"no rulebook":         {book: "notes/rulebook.txt"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unlocked(t, func(hash string) map[string]string {
				files := map[string]string{c.book: "x\n"}
				if c.pinned {
					files[".gragas/pin.json"] = builtPin(hash)
				}
				return files
			})
			out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if !ok {
				t.Fatalf("no plan: %+v", out)
			}
			var got []string
			for _, line := range out.Plan.Sections[0].Lines {
				if strings.Contains(line, "gragas check") {
					got = append(got, line)
				}
			}
			if strings.Join(got, "\n") != c.want {
				t.Errorf("the plan says of check %q, want %q", got, c.want)
			}
		})
	}
}

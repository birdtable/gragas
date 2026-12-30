package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	weakerFile = ".gragas/baseline.jsonl"
	weakerText = "b on {\"max\":9}"
	weakerHeld = `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b on {\"max\":9}"}` + "\n"
	weakerNone = `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b on {\"max\":3}"}` + "\n"
)

// TestAWeakerLineFailsUnlessItIsRecorded: a weaker line the record does not
// hold fails, a should rule's too and not a trial rule's; a recorded one is
// listed and fails nothing; and a line the record gained since the merge base
// is a finding, where a record the base has none of is not.
// Risk: a new weak line passes, or an old one turns a project red.
func TestAWeakerLineFailsUnlessItIsRecorded(t *testing.T) {
	t.Parallel()
	yes := true
	const gained = "that it had not at the merge base"
	should := func(book string) string {
		return strings.Replace(boundStandin(t)(book), `"strength": "must"`, `"strength": "should"`, 1)
	}
	for name, c := range map[string]struct {
		record     string
		bundle     func(string) string
		base       map[string]string // the files at the merge base, nil for no history
		fails      bool
		said, fix  string
		sinceMerge bool
	}{
		"no record":                {fails: true, fix: "type gragas init"},
		"no record, a should rule": {bundle: should, fails: true},
		"recorded":                 {record: weakerHeld, said: "it is recorded in " + weakerFile},
		"another line recorded":    {record: weakerNone, fails: true},
		"gained since the base":    {record: weakerHeld, base: map[string]string{weakerFile: weakerNone}, sinceMerge: true},
		"held at the base":         {record: weakerHeld, base: map[string]string{weakerFile: weakerHeld}},
		"written whole since":      {record: weakerHeld, base: map[string]string{"a.json": "{}\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bundle := c.bundle
			if bundle == nil {
				bundle = boundStandin(t)
			}
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			var world *porttest.World
			var at0 model.Root
			got, _, err := placedProject{own: weakerText + "\n", files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				world, at0 = w, root
				p := readsPlaced(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
						Verdict: plugin.VerdictWeaker, Looser: &yes, Folders: []string{}}}}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
				readsScratch(p, a)
				if c.base != nil {
					a.BaseRef = "main"
					commit := strings.Repeat("a", 40)
					world.SeedRepo(at0, porttest.Repo{Tags: map[string]porttest.Rev{"main": {Commit: commit, Files: c.base}}, Bases: map[[2]string]string{{"main", "HEAD"}: commit, {"HEAD", "HEAD"}: commit}})
				}
			}, bundle: bundle}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is weaker than release") })
			if at < 0 {
				t.Fatalf("no finding of the weaker line: %+v rows %+v", got.Findings, got.NotChecked)
			}
			f := got.Findings[at]
			if c.record == "" || c.record == weakerNone {
				if f.Advisory == c.fails || !strings.Contains(f.Fix, c.fix) {
					t.Errorf("the new line: listed only %v, fix %q; want it to fail: %v", f.Advisory, f.Fix, c.fails)
				}
			} else if !f.Advisory || !strings.Contains(f.Msg, c.said) {
				t.Errorf("the recorded line: %+v, want it listed only and saying %q", f, c.said)
			}
			added := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, gained) })
			if (added >= 0) != c.sinceMerge || added >= 0 && got.Findings[added].Advisory {
				t.Errorf("gained since the merge base: %+v, want one failing: %v; rows %+v", got.Findings, c.sinceMerge, got.NotChecked)
			}
		})
	}
}

// TestALineOfAToolOnlyCheckAsksKeepsItsStrength: init can't compare a tool
// whose plugin is handed what the tool prints, so none of its lines can be
// recorded, and a weaker one of a should rule is listed as it was.
// Risk: a project turns red with no command that records the line.
func TestALineOfAToolOnlyCheckAsksKeepsItsStrength(t *testing.T) {
	t.Parallel()
	yes := true
	for name, needs := range map[string]bool{"needs built-results": true, "needs nothing (a control)": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			with := readsProjectFile("*.cfg", "never written", map[string]string{"a.cfg": "x"})
			got, _, err := placedProject{own: weakerText + "\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := with(w, root)
				if needs {
					p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
				}
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
						Verdict: plugin.VerdictWeaker, Looser: &yes, Folders: []string{}}}}, nil
				}
				return p
			}, bundle: func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"strength": "must"`, `"strength": "should"`, 1)
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is weaker than release") })
			if at < 0 {
				t.Fatalf("no finding of the weaker line: %+v rows %+v", got.Findings, got.NotChecked)
			}
			if f := got.Findings[at]; f.Advisory != needs || f.New == needs {
				t.Errorf("the line: %+v, want it listed only: %v", f, needs)
			}
		})
	}
}

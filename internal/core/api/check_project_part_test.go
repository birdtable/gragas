package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	execSet = "id: no-exec\nlanguage: JavaScript\nseverity: warning\nrule: {pattern: exec($A)}\n"
	// the release's file of the two rules, and its part in another order
	releaseRules = asSet + "---\n" + execSet
	turned       = execSet + "---\n" + asSet
)

// partRun is one check of a project that holds project, with a plugin that
// builds built of the two rules, or nothing where it is "". read are the rule
// files the plugin was asked to read.
func partRun(t *testing.T, built, project string, needs ...string) (findings, rows, read []string) {
	t.Helper()
	var mu sync.Mutex
	got := astGrepCheckWith(t, func(p *porttest.StandinPlugin) {
		p.Facts.Needs = needs
		p.OnEntries = func(r plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			read = append(read, *r.Config[0].Data.Text)
			return ruleEntries(r)
		}
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			if built == "" {
				return plugin.BuildResponse{}, errors.New("it builds nothing today")
			}
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "rules.yml", Text: built, Role: plugin.RoleBuilt}},
				Requires: []plugin.Requirement{}, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{}}, nil
		}
	}, goRules(evalRule(), execRule()), map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": project})
	findings, rows = astGrepSays(got)
	return findings, rows, read
}

// TestCheckReadsTheProjectsPartOfTheReleasesRules: a part of the release's rule
// file is read only where its documents stand in that file byte for byte and
// every judged entry comes back from it.
// Risk: the installed plugin's own build takes the release's place, and a rule
// it writes weaker is weak on both sides.
func TestCheckReadsTheProjectsPartOfTheReleasesRules(t *testing.T) {
	t.Parallel()
	weak := func(s string) string { return strings.Replace(s, "warning", "hint", 1) }
	// a project that is not the release's file, so that reading that file is
	// reading the release's side
	stricter := strings.Replace(releaseRules, "warning", "error", 1)
	for name, c := range map[string]struct {
		built, project string
		// part is whether built is what the release's side is read from
		part  bool
		found string
	}{
		"its documents turned":              {built: turned, project: turned, part: true},
		"one rule weaker, in the file too":  {built: weak(releaseRules), project: weak(releaseRules), found: "severity"},
		"a rule dropped, in the file too":   {built: asSet, project: asSet, found: "no-exec is not set"},
		"one byte more":                     {built: asSet + "\n---\n" + execSet, project: stricter},
		"another opening comment":           {built: "# by: mine\n" + turned, project: stricter},
		"a cut line that holds more":        {built: execSet + "--- \n" + asSet, project: stricter},
		"a document the release holds once": {built: turned + "---\n" + asSet, project: stricter},
		"the build fails":                   {project: stricter},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			findings, rows, read := partRun(t, c.built, c.project)
			if c.found == "" && (len(findings) > 0 || len(rows) > 0) {
				t.Errorf("findings %q, rows %q, want none", findings, rows)
			}
			if c.found != "" && !slices.ContainsFunc(findings, func(f string) bool { return strings.Contains(f, c.found) }) {
				t.Errorf("findings %q, want one with %q", findings, c.found)
			}
			if whole := slices.Contains(read, releaseRules); whole == c.part {
				t.Errorf("the whole release file read: %v, want %v (read %q)", whole, !c.part, read)
			}
		})
	}
}

// TestCheckReadsTheWholeForAPartWithoutAnEntryBoundOff: a part that leaves out
// an entry the release binds off would hide what the release says of it.
func TestCheckReadsTheWholeForAPartWithoutAnEntryBoundOff(t *testing.T) {
	t.Parallel()
	off := asSet + "---\n" + strings.Replace(execSet, "warning", "off", 1)
	_, _, read := partRun(t, asSet, strings.Replace(off, "warning", "error", 1), plugin.FeatureOffEntries)
	if !slices.Contains(read, off) {
		t.Errorf("the whole was not read: %q", read)
	}
}

// TestCheckSaysTheSameByThePartAndByTheWhole: findings and rows, in order, are
// the whole file's whatever the project holds.
func TestCheckSaysTheSameByThePartAndByTheWhole(t *testing.T) {
	t.Parallel()
	for name, project := range map[string]string{
		"as set": releaseRules, "none": "id: other\nlanguage: JavaScript\nseverity: error\nrule: {pattern: x}\n",
		"one weaker": strings.Replace(releaseRules, "warning", "hint", 1), "one missing": execSet,
		"both another": strings.NewReplacer("eval($A)", "a", "exec($A)", "b").Replace(releaseRules),
		"used twice":   releaseRules + "---\n" + asSet, "not YAML": "x\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			partF, partR, read := partRun(t, turned, project)
			if slices.Contains(read, releaseRules) && project != releaseRules {
				t.Errorf("the part was not what was read: %q", read)
			}
			wholeF, wholeR, _ := partRun(t, "", project)
			if !slices.Equal(partF, wholeF) || !slices.Equal(partR, wholeR) {
				t.Errorf("by the part %q %q, by the whole %q %q", partF, partR, wholeF, wholeR)
			}
			// equal because both are empty shows nothing of the rows
			if name == "not YAML" && len(wholeR) == 0 {
				t.Error("no row to compare")
			}
			t.Logf("rows %q", partR)
		})
	}
}

// TestCheckAsksThePartForAWithheldRulesSharedKey: a withheld rule is judged, so
// where another rule ships its key the part holds that entry too, though the
// other rule is of no part the project follows.
func TestCheckAsksThePartForAWithheldRulesSharedKey(t *testing.T) {
	t.Parallel()
	docs := map[string]string{"no-eval": asSet, "no-exec": execSet}
	for name, project := range map[string]string{
		"the release's": releaseRules,
		"one weaker":    strings.Replace(asSet, "warning", "off", 1) + "---\n" + execSet,
		"one missing":   execSet,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			run := func(builds bool) (findings, rows []string, whole bool) {
				got := astGrepCheckWith(t, func(p *porttest.StandinPlugin) {
					p.OnEntries = func(r plugin.EntriesRequest) (plugin.EntriesResponse, error) {
						mu.Lock()
						defer mu.Unlock()
						whole = whole || *r.Config[0].Data.Text == releaseRules
						return ruleEntries(r)
					}
					p.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
						if !builds {
							return plugin.BuildResponse{}, errors.New("it builds nothing today")
						}
						// only the rules asked for, turned, so that reading the
						// part is not reading the release's file
						var text []string
						for _, pkg := range r.Packages {
							for _, e := range pkg.Entries {
								text = append(text, docs[e.Key])
							}
						}
						slices.Reverse(text)
						return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "rules.yml", Text: strings.Join(text, "---\n"), Role: plugin.RoleBuilt}},
							Requires: []plugin.Requirement{}, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{}}, nil
					}
				}, goRules(evalRule(), astRule("go.errors.3", "no-exec", "exec($A)")),
					map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": project})
				findings, rows = astGrepSays(got)
				return findings, rows, whole
			}
			partF, partR, readWhole := run(true)
			if readWhole && project != releaseRules {
				t.Error("the whole release file was read")
			}
			wholeF, wholeR, _ := run(false)
			if !slices.Equal(partF, wholeF) || !slices.Equal(partR, wholeR) {
				t.Errorf("by the part %q %q, by the whole %q %q", partF, partR, wholeF, wholeR)
			}
			// the release's own project is clean, and the others are not
			if (project == releaseRules) != (len(wholeF) == 0) {
				t.Errorf("findings by the whole: %q", wholeF)
			}
		})
	}
}

// shareKey makes of doc's rule three: go.errors.1, of another part of the
// project's than it follows; go.errors.2 on trial with the same key at another
// severity, so withheld while the two differ; and go.errors.3, of no-exec.
func shareKey(doc *model.Book, at int) {
	first, trial, third := doc.Rules[at], doc.Rules[at], doc.Rules[at]
	first.Scope = &model.RuleScope{Parts: []string{"web"}}
	weak, other := first.Bindings[0], first.Bindings[0]
	weak.Severity = "hint"
	other.Key, other.Value = "no-exec", map[string]any{"pattern": "exec($A)"}
	trial.ID, trial.Status, trial.Bindings = "go.errors.2", model.Trial, []model.Binding{weak}
	third.ID, third.Bindings = "go.errors.3", []model.Binding{other}
	doc.Rules = []model.Rule{first, trial, third}
}

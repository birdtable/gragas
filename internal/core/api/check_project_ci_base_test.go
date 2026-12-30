package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	flowLints  = "on: [pull_request]\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task lint\n"
	flowLands  = "on: [pull_request]\njobs:\n  land:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task landing\n"
	flowCalls  = "on: [pull_request]\njobs:\n  far:\n    uses: acme/ci/.github/workflows/go.yml@v1\n"
	flowNoRead = "- a\n"
)

// landSince checks a project whose Taskfile has the land task, with the
// workflows flows, against a merge base with the workflows was; with was nil
// there is no commit in common. It answers the findings on the land task in CI
// and the rows on it.
func landSince(t *testing.T, flows, was map[string]string, wrap func(port.History) port.History) (model.ProjectCheck, []model.GateFinding, []model.NotChecked) {
	t.Helper()
	files := cleanOfTiers(t)
	delete(files, wiredCI)
	book := goRules(rule("go.errors.1", "active", "task", "lint"))
	w, l := projectOf(t, book, nil, "go", "gates")
	followGates(w, book)
	base := maps.Clone(files)
	for name, text := range flows {
		files[".github/workflows/"+name] = text
	}
	for name, text := range was {
		base[".github/workflows/"+name] = text
	}
	l.Root, l.Rulebook = w.Seed("lands", files), w.book
	repo := porttest.Repo{Index: files, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
	if was != nil {
		repo.Bases[[2]string{"origin/main", "HEAD"}] = "c0"
		repo.Heads = map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}
	}
	w.SeedRepo(l.Root, repo)
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	a.BaseRef = "origin/main"
	a.OpenHistory = func() (port.History, error) {
		if wrap != nil {
			return wrap(w.Ports().History), nil
		}
		return w.Ports().History, nil
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	found := slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool { return !strings.Contains(f.Msg, "landing in CI") })
	rows := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.Contains(n.Msg, `whether a CI job runs "task landing"`) })
	return got, found, rows
}

// TestAWorkflowTheChangeAddsIsNoReasonNotToAskTheOthers: a workflow gragas
// cannot read may run the land task only where the merge base has it; one the
// change adds is named, and the others are asked.
// Risk: the workflows that can be read are not asked for the land task.
func TestAWorkflowTheChangeAddsIsNoReasonNotToAskTheOthers(t *testing.T) {
	t.Parallel()
	const isNew, unasked = "the merge base has no .github/workflows/x.yml", "whether it is new since the merge base was not checked"
	for name, c := range map[string]struct {
		flows, was map[string]string
		found      bool
		says       string // the one row's, empty where there is none
	}{
		"it calls another, added":     {map[string]string{"ci.yml": flowLints, "x.yml": flowCalls}, map[string]string{"ci.yml": flowLands}, true, isNew},
		"no mapping, added":           {map[string]string{"ci.yml": flowLints, "x.yml": flowNoRead}, map[string]string{"ci.yml": flowLands}, true, isNew},
		"in place of the only one":    {map[string]string{"x.yml": flowCalls}, map[string]string{"ci.yml": flowLands}, true, isNew},
		"there at the base":           {map[string]string{"ci.yml": flowLints, "x.yml": flowCalls}, map[string]string{"ci.yml": flowLands, "x.yml": flowCalls}, false, "runs another workflow"},
		"added beside one there":      {map[string]string{"a.yml": flowCalls, "x.yml": flowCalls}, map[string]string{"a.yml": flowCalls}, false, ""},
		"the first workflow there is": {map[string]string{"x.yml": flowCalls}, map[string]string{}, false, isNew},
		"added, and another lands":    {map[string]string{"ci.yml": flowLands, "x.yml": flowCalls}, map[string]string{"ci.yml": flowLands}, false, "none"},
		"no merge base to ask":        {map[string]string{"ci.yml": flowLints, "x.yml": flowCalls}, nil, false, unasked},
	} {
		got, found, rows := landSince(t, c.flows, c.was, nil)
		if (len(found) == 1) != c.found {
			t.Errorf("%s: findings %+v, want one: %v", name, found, c.found)
		}
		switch c.says {
		case "none":
			if len(rows) != 0 {
				t.Errorf("%s: rows %+v, want none", name, rows)
			}
		case "": // both are named
			if len(rows) != 2 {
				t.Errorf("%s: rows %+v, want one for each file", name, rows)
			}
		default:
			if len(rows) != 1 || !strings.Contains(rows[0].Msg, c.says) || rows[0].Contract {
				t.Errorf("%s: rows %+v, want one that says %q and ends nothing", name, rows, c.says)
			}
		}
		if got.Word() == model.NotReady {
			t.Errorf("%s: the run is not ready: %+v", name, rows)
		}
	}
}

// TestAWorkflowNobodyCouldAskAboutEndsNotReady: neither read of the merge base
// may fail in silence. Risk: the run ends as if the file had been asked about.
func TestAWorkflowNobodyCouldAskAboutEndsNotReady(t *testing.T) {
	t.Parallel()
	flows, was := map[string]string{"ci.yml": flowLints, "x.yml": flowCalls}, map[string]string{"ci.yml": flowLands}
	for name, wrap := range map[string]func(port.History) port.History{
		"the merge base": func(h port.History) port.History { return unreadBase{h} },
		"its files":      func(h port.History) port.History { return noListing{h} },
	} {
		_, _, rows := landSince(t, flows, was, wrap)
		if len(rows) != 1 || !rows[0].Contract || rows[0].Cause != model.CauseBase || !strings.Contains(rows[0].Msg, "could not be read: ") {
			t.Errorf("%s: rows %+v, want one that ends the run for the merge base", name, rows)
		}
	}
}

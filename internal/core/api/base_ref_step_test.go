package coreapi_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// basedOn is a history in which refs alone have a merge base with HEAD.
type basedOn struct {
	port.History
	refs []string
}

func (h basedOn) Base(_ context.Context, _ model.Root, a, b string) (string, error) {
	if b == "HEAD" && slices.Contains(h.refs, a) {
		return strings.Repeat("a", 40), nil
	}
	return "", port.ErrNoRev
}

// setEnv is a line maker whose lines no shell has, so that a test sees whose
// line it reads.
func setEnv(name, value string) (string, error) { return "SET " + name + " " + value, nil }

// noEnv is a line maker with no line for the run's shell.
func noEnv(string, string) (string, error) { return "", model.ErrInWords }

// envLines are the lines that set a variable, and at the place of the first
// among lines, -1 for none.
func envLines(lines []model.WiringLine) (out []model.WiringLine, at int) {
	at = slices.IndexFunc(lines, func(l model.WiringLine) bool { return l.Kind == model.WiringEnv })
	for _, l := range lines {
		if l.Kind == model.WiringEnv {
			out = append(out, l)
		}
	}
	return out, at
}

// noBaseRef are seeded merge bases that say that no ref a base is looked for by
// has a commit in common with HEAD.
func noBaseRef() map[[2]string]string {
	out := map[[2]string]string{}
	for _, ref := range []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"} {
		out[[2]string{ref, "HEAD"}] = ""
	}
	return out
}

const noBaseRefText = "set GRAGAS_BASE_REF to the branch this one merges into"

// TestInitPrintsTheBaseRefWhereNoCIFileNamesIt: with no CI file, init's lines
// name the first of the five refs that has a merge base with HEAD, before the
// lines that run check; with none, no ref is named; with a CI file, whose own
// step names one, there is no such line.
//
// Risk: a project with no CI is not ready at its first check, or is told a ref
// it does not have.
// Planted: a ref of the five left out, or two in another order; a ref made up
// where none has a merge base; the line in a project with a CI file; the line
// after the ones that run check.
func TestInitPrintsTheBaseRefWhereNoCIFileNamesIt(t *testing.T) {
	t.Parallel()
	five := []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"}
	type want struct {
		refs  []string
		files map[string]string // beside the project's own
		above map[string]string // where the project is a folder below its repository's root
		env   func(name, value string) (string, error)
		shut  bool   // no history can be opened
		text  string // "" for no line
	}
	cases := map[string]want{
		"none of the five":           {refs: []string{"origin/trunk", "trunk"}, text: noBaseRefText},
		"no history":                 {shut: true, text: noBaseRefText},
		"no line in this shell":      {refs: five, env: noEnv, text: "set GRAGAS_BASE_REF to origin/HEAD"},
		"a workflow":                 {refs: five, files: map[string]string{".github/workflows/a.yaml": "jobs: {}\n"}},
		"a GitLab file":              {refs: five, files: map[string]string{".gitlab-ci.yml": "a: {}\n"}},
		"issue forms alone":          {refs: five, files: map[string]string{".github/a.yml": "a: 1\n"}, text: "SET GRAGAS_BASE_REF origin/HEAD"},
		"a folder, no CI above":      {refs: five, above: map[string]string{"a.txt": "a"}, text: "SET GRAGAS_BASE_REF origin/HEAD"},
		"a folder, a workflow above": {refs: five, above: map[string]string{".github/workflows/a.yml": "jobs: {}\n"}},
	}
	for i, ref := range five {
		cases["from "+ref+" on"] = want{refs: five[i:], text: "SET GRAGAS_BASE_REF " + ref}
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			top := map[string]string{".git": "gitdir: elsewhere\n"}
			maps.Copy(top, c.files)
			maps.Copy(top, c.above)
			root := w.Seed("/repo", top)
			if c.above != nil {
				root = w.Seed("/repo/app", map[string]string{"a.json": "{}\n"})
			}
			env := c.env
			if env == nil {
				env = setEnv
			}
			got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
				Root: root, Ignore: ".gragas/state.json", Line: markedLine, Env: env,
				Tiers: coreapi.LoadTiers(embedded(t).Ports().Assets),
				OpenHistory: func() (port.History, error) {
					if c.shut {
						return nil, port.ErrUnavailable
					}
					return basedOn{w.Ports().History, c.refs}, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			lines, at := envLines(got.Lines)
			if c.text == "" {
				if at >= 0 {
					t.Fatalf("a base ref is said beside a CI file: %+v", lines)
				}
				return
			}
			if len(lines) != 1 || lines[0].Text != c.text {
				t.Fatalf("the lines are %+v, want one: %s", lines, c.text)
			}
			if runs := slices.IndexFunc(got.Lines, func(l model.WiringLine) bool { return l.Kind == model.WiringHook }); runs < at {
				t.Errorf("the line is at %d, after the first that runs check, at %d", at, runs)
			}
			says := []string{"in this shell alone", "base-ref in the settings file keeps it, for every project of yours"}
			if c.text == noBaseRefText {
				says = append(says, "none of "+strings.Join(five, ", ")+" has a merge base with HEAD")
			} else {
				says = append(says, "change it if that is another")
			}
			for _, want := range says {
				if !strings.Contains(lines[0].Where, want) {
					t.Errorf("no %q in: %s", want, lines[0].Where)
				}
			}
			if slices.ContainsFunc(got.Files, func(f model.WiringFile) bool {
				return strings.Contains(f.Text, "GRAGAS_BASE_REF") && f.File != coreapi.OwnWorkflow
			}) {
				t.Errorf("a file to save holds the line: %+v", got.Files)
			}
		})
	}
}

// TestCheckSaysTheBaseRefStepInItsRow: where a placed file is named by nothing
// and no base ref says that nothing named it before, the row that ends the run
// has init's own step. It is said only: the run ends as it does without it.
//
// Risk: a person at a first check is told that it is not ready and not how to
// go on; or check takes a ref nobody named for the base.
// Planted: the step left out; said beside a base ref, a CI file or --ci, or
// where a file is there and a base ref would end nothing; the ref found used as
// the base.
func TestCheckSaysTheBaseRefStepInItsRow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		refs  []string
		named string // the base ref the run is given
		ci    bool
		says  string // "" for no step
	}{
		"no base ref":              {refs: []string{"origin/main", "main"}, says: "SET GRAGAS_BASE_REF origin/main"},
		"no base ref, none found":  {says: noBaseRefText},
		"a base ref with no base":  {refs: []string{"main"}, named: "origin/gone"},
		"in CI":                    {refs: []string{"main"}, ci: true},
		"a GitLab file":            {refs: []string{"main"}, files: map[string]string{".gitlab-ci.yml": "a: {}\n"}},
		"a workflow":               {refs: []string{"main"}, files: map[string]string{".github/workflows/a.yml": "jobs: {}\n"}},
		"a workflow, in .yaml":     {refs: []string{"main"}, files: map[string]string{".github/workflows/a.yaml": "jobs: {}\n"}},
		"a file that names it not": {refs: []string{"main"}, files: map[string]string{namedTask: "tasks: {}\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reader := readerOfStandin(t)
			got, _, err := (placedProject{files: maps.Clone(c.files), bundle: boundStandin(t), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
				reader(p, a)
				a.CI, a.BaseRef, a.Env = c.ci, c.named, setEnv
				history := basedOn{p.History, c.refs}
				a.OpenHistory = func() (port.History, error) { return history, nil }
			}}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			var rows []model.NotChecked
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, placedAt) && strings.Contains(n.Msg, "; not judged: go.errors.9") {
					rows = append(rows, n)
				}
			}
			if len(rows) != 1 || len((model.ProjectCheck{NotChecked: rows}).Unjudged()) == 0 {
				t.Fatalf("want one row, which ends the run: %+v", got.NotChecked)
			}
			if c.says == "" && strings.Contains(rows[0].Msg, "no base ref is named") || !strings.Contains(rows[0].Msg, c.says) {
				t.Errorf("want the step %q in the row:\n%s", c.says, rows[0].Msg)
			}
		})
	}
}

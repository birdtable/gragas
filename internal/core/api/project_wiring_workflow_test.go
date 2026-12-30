package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitSaysWhatAProjectsOwnCILacks: a project that has a CI is given the
// whole workflow where its own gragas.yml does not run gragas check --ci, and is
// told of each call without --ci, and of each file that cannot be judged.
// Risk: check is green on a person's machine, and their CI installs another
// gragas than the lock names with no word on any screen.
func TestInitSaysWhatAProjectsOwnCILacks(t *testing.T) {
	t.Parallel()
	const own, other = ".github/workflows/gragas.yml", ".github/workflows/test.yml"
	job := func(run string) string {
		return "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + run + "\n"
	}
	spoiled := job("echo x >> \"$GITHUB_PATH\"") + "      - run: gragas check --ci\n"
	words := coreapi.LoadCIWords(embedded(t).Ports().Assets)
	for name, c := range map[string]struct {
		files    map[string]string
		whole    bool // the workflow is given whole
		instead  bool // for a job of a file that is there
		plain    []model.WiringPlain
		unjudged string
		spoiled  string // the file whose first step is to be changed
	}{
		"no CI":                           {},
		"a call in another workflow":      {files: map[string]string{other: job("gragas check")}, whole: true, plain: []model.WiringPlain{{File: other, Line: 6}}},
		"two calls in one file":           {files: map[string]string{other: job("gragas check") + "      - run: gragas check --json\n"}, whole: true, plain: []model.WiringPlain{{File: other, Line: 6}}},
		"a call in the named file":        {files: map[string]string{own: job("gragas check")}, whole: true, instead: true, plain: []model.WiringPlain{{File: own, Line: 6}}},
		"the named file has no call":      {files: map[string]string{own: job("true")}, whole: true, instead: true},
		"the named file runs it":          {files: map[string]string{own: job("gragas check --ci")}},
		"it runs, and one is left":        {files: map[string]string{own: job("gragas check --ci"), other: job("gragas check")}, plain: []model.WiringPlain{{File: other, Line: 6}}},
		"another file runs it":            {files: map[string]string{own: job("true"), other: job("gragas check --ci")}},
		"the named file is no YAML":       {files: map[string]string{own: "a: [\n"}, whole: true, instead: true, unjudged: own},
		"a step spoils the named file's":  {files: map[string]string{own: spoiled}, spoiled: own},
		"a step spoils another file's":    {files: map[string]string{other: spoiled}, spoiled: other},
		"another runs it, no named file":  {files: map[string]string{other: job("gragas check --ci")}},
		"one is spoiled, another runs it": {files: map[string]string{own: spoiled, other: job("gragas check --ci")}},
		"GitLab, which it can't read":     {files: map[string]string{".gitlab-ci.yml": "gragas:\n  script: [gragas check]\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := embedded(t)
			ask := coreapi.ProjectWiringAsk{
				Root: w.Seed("proj", c.files), Ignore: ".gragas/state.json", Line: markedLine,
				Tiers: coreapi.LoadTiers(w.Ports().Assets),
			}
			ask = releasedBy(t, w, ask)
			ask.Words = words
			got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
			if err != nil {
				t.Fatal(err)
			}
			whole, instead := false, false
			for _, f := range got.Files {
				if f.File == own && strings.Contains(f.Text, "run: gragas check --ci") {
					whole, instead = true, f.Instead
				}
			}
			if whole != c.whole || instead != c.instead {
				t.Errorf("whole %v, in place of a job %v; want %v, %v: %+v", whole, instead, c.whole, c.instead, got.Files)
			}
			if len(got.Plain)+len(c.plain) > 0 && !reflect.DeepEqual(got.Plain, c.plain) {
				t.Errorf("calls without --ci = %+v, want %+v", got.Plain, c.plain)
			}
			if said := strings.Join(got.Unjudged, "; "); (said == "") != (c.unjudged == "") || !strings.Contains(said, c.unjudged) {
				t.Errorf("not judged = %q, want one that names %q", said, c.unjudged)
			}
			step := ""
			if c.spoiled != "" {
				step = "in " + c.spoiled + ", change step 1 of the job a, which comes before the line; the line is there already, so add no other"
			}
			if got.Spoiled != step {
				t.Errorf("the step to change = %q, want %q", got.Spoiled, step)
			}
		})
	}
}

// TestCheckPointsAtTheWholeJobWhereItsFileIsThere: the finding on the CI line
// says to put the job of the file init prints in place of the one in gragas.yml, where the
// project has that file, and still ends on the line to paste. With no such file it
// gives the line alone. Risk: a person pastes the one line into a job that installs
// another gragas than the lock names.
func TestCheckPointsAtTheWholeJobWhereItsFileIsThere(t *testing.T) {
	t.Parallel()
	const own = ".github/workflows/gragas.yml"
	const job = "put the job gragas of the file init prints in .github/workflows/gragas.yml, as init says there, so that the gragas the lock names is installed, or "
	for name, c := range map[string]struct {
		file string
		says bool
	}{
		"gragas.yml is there": {own, true},
		"another workflow":    {".github/workflows/test.yml", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := wired()
			delete(files, wiredCI)
			files[c.file] = ciFile("      - run: gragas check\n")
			got := ofKind(wiringOf(t, files), model.GateWiringMissing)
			if len(got) != 1 || !got[0].Fails() || strings.Contains(got[0].Fix, job) != c.says || !strings.HasSuffix(got[0].Fix, ": "+wiredCILine) {
				t.Errorf("findings = %+v, want one that fails, with the job named %v and the line last", got, c.says)
			}
		})
	}
}

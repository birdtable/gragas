package coreapi_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// fourSums is a file of sums that names gragas 9.0.0 for each system.
func fourSums() []byte {
	var sums strings.Builder
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		sums.WriteString(strings.Repeat("a", 64) + "  gragas_9.0.0_" + system + ".tar.gz\n")
	}
	return []byte(sums.String())
}

// firstRowCI is what the upgrade that gives u's lock its first gragas row says of
// the project's CI.
func firstRowCI(t *testing.T, u upProject) model.ProjectWiring {
	t.Helper()
	tiers := coreapi.LoadTiers(embedded(t).Ports().Assets)
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		a.Tiers = tiers
		if ask != nil {
			ask(a)
		}
	}
	w := wordedWorld(t, u)
	w.SeedOutside("/names", "zorbquux\n")
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: fourSums(), Build: "v9.0.0", Project: u.asked(w)})
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", r, err)
	}
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	return ch.CI()
}

// TestUpgradeSaysOfTheCIWhatInitSays: the upgrade that gives a lock its first
// gragas row reads the project's CI files and says of them what init says of the
// same ones: the whole workflow where init gives it, and none where a workflow has
// the line or the CI is another's. The CI line comes with it where no file has
// the line. Risk: a project whose CI runs the check is told to save a second
// workflow, or one on GitLab is given GitHub's.
func TestUpgradeSaysOfTheCIWhatInitSays(t *testing.T) {
	t.Parallel()
	const own, other = ".github/workflows/gragas.yml", ".github/workflows/test.yml"
	job := func(run string) string {
		return "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + run + "\n"
	}
	spoiled := job("echo x >> \"$GITHUB_PATH\"") + "      - run: gragas check --ci\n"
	pastLimit := strings.Repeat("%TAG !a! tag:example.test,2026:\n", 17) + "---\n" + job("gragas check --ci")
	words := coreapi.LoadCIWords(embedded(t).Ports().Assets)
	for name, c := range map[string]struct {
		files  map[string]string
		in     string // the file the CI line goes in, "-" for none known, "" for no line
		whole  string // the file given whole, or whose job is
		judged bool   // every CI file could be judged
		step   bool   // a step is to be changed
	}{
		"no CI":                       {in: "-", judged: true},
		"GitLab alone":                {files: map[string]string{".gitlab-ci.yml": "test:\n  script: [make]\n"}, in: ".gitlab-ci.yml", judged: true},
		"a CI gragas does not know":   {files: map[string]string{".circleci/config.yml": "version: 2.1\n"}, in: "-", judged: true},
		"a workflow with no call":     {files: map[string]string{other: job("make")}, in: own, whole: own, judged: true},
		"a call without --ci":         {files: map[string]string{other: job("gragas check")}, in: own, whole: own, judged: true},
		"its own file has no call":    {files: map[string]string{own: job("make")}, in: own, whole: own, judged: true},
		"its own file is no YAML":     {files: map[string]string{own: "a: [\n"}, in: own, whole: own},
		"one is past a YAML limit":    {files: map[string]string{other: pastLimit}, in: own, whole: own},
		"its own is past a limit":     {files: map[string]string{own: pastLimit}, in: own, whole: own},
		"its own file runs it":        {files: map[string]string{own: job("gragas check --ci")}, judged: true},
		"another file runs it":        {files: map[string]string{other: job("gragas check --ci")}, judged: true},
		"it runs, and a call is left": {files: map[string]string{own: job("gragas check --ci"), other: job("gragas check")}, judged: true},
		"a step spoils the line":      {files: map[string]string{other: spoiled}, judged: true, step: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := firstRowCI(t, upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: c.files})

			w := embedded(t)
			ask := releasedBy(t, w, coreapi.ProjectWiringAsk{
				Root: w.Seed("proj", c.files), Ignore: ".gragas/state.json", Tiers: coreapi.LoadTiers(w.Ports().Assets),
				Line: func(argv []string) (string, error) { return strings.Join(argv, " "), nil },
			})
			ask.Words = words
			init, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
			if err != nil {
				t.Fatal(err)
			}
			init.Lines = slices.DeleteFunc(init.Lines, func(l model.WiringLine) bool { return l.Kind != model.WiringCI })
			init.Files = slices.DeleteFunc(init.Files, func(f model.WiringFile) bool { return f.File != own })
			if c.in == "" {
				init.Lines = nil
			}
			for what, pair := range map[string][2]any{
				"lines":           {got.Lines, init.Lines},
				"files":           {got.Files, init.Files},
				"plain calls":     {got.Plain, init.Plain},
				"unjudged":        {got.Unjudged, init.Unjudged},
				"step to change":  {got.Spoiled, init.Spoiled},
				"lines to remove": {got.Remove, []model.WiringRemoved(nil)},
			} {
				a, b := reflect.ValueOf(pair[0]), reflect.ValueOf(pair[1])
				if a.Len()+b.Len() > 0 && !reflect.DeepEqual(pair[0], pair[1]) {
					t.Errorf("%s: upgrade says %+v, init %+v", what, pair[0], pair[1])
				}
			}

			in := ""
			if len(got.Lines) == 1 {
				if in = got.Lines[0].Place.File; in == "" {
					in = "-"
				}
			}
			whole := ""
			if len(got.Files) == 1 && strings.Contains(got.Files[0].Text, "run: gragas check --ci") {
				whole = got.Files[0].File
			}
			if in != c.in || whole != c.whole || (len(got.Unjudged) == 0) != c.judged || (got.Spoiled != "") != c.step {
				t.Errorf("upgrade says %+v, want the line in %q, the file %q, all judged %v, a step %v", got, c.in, c.whole, c.judged, c.step)
			}
		})
	}
}

// TestUpgradeGivesTheNodeStepOfTheReleaseItMovesTo: where a tool the project's rules
// use runs as node in the release, the CI lines begin with the step that puts node
// in a folder of the job's own, as init's do, and the last runs check. Risk: a
// project adds the one line, and its CI starts no node.
func TestUpgradeGivesTheNodeStepOfTheReleaseItMovesTo(t *testing.T) {
	t.Parallel()
	for name, asNode := range map[string]bool{"a tool that runs as node": true, "a tool that does not": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := firstRowCI(t, upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0",
				files: map[string]string{".github/workflows/test.yml": "on: push\njobs: {}\n", pinFile: strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1)},
				ships: func(files map[string]string) {
					var script []string
					if asNode {
						script = []string{`"path": "bin/golangci-lint"`, `"interpreter": "node", "manifest": "node_modules/lint/package.json", "script_at": "/cli/lint"`}
					}
					shipsPlugin(t, files, "golangci-lint", places, script...)
					files["presets/golangci-lint/standin.conf"] = placedText
				}}).Lines
			if want := map[bool]int{true: 4, false: 1}[asNode]; len(got) != want || got[want-1].Text != "gragas check --ci" ||
				asNode && !strings.Contains(got[1].Text, "command -v node") {
				t.Errorf("the CI lines are %+v, want %d, the last of them the one that runs check", got, want)
			}
		})
	}
}

// TestUpgradeHidesAListedNameOfTheCI: the words on the project's CI are said with
// a listed name hidden, here the name of the job whose step is to be changed.
// Risk: a job named for a customer is printed by the plan and kept in its document.
func TestUpgradeHidesAListedNameOfTheCI(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: map[string]string{
		".github/workflows/test.yml": "on: push\njobs:\n  zorbquux:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo x >> \"$GITHUB_PATH\"\n      - run: gragas check --ci\n",
	}}
	if got := firstRowCI(t, u); !strings.Contains(got.Spoiled, "of the job zorbquux") {
		t.Fatalf("with no names list the step is %q, want one that names the job", got.Spoiled)
	}
	u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
	if got := firstRowCI(t, u); strings.Contains(got.Spoiled, "zorbquux") || !strings.Contains(got.Spoiled, "change step 1 of the job <name>") {
		t.Errorf("the step to change = %q, want it said with the name hidden", got.Spoiled)
	}
}

// TestTheAskedLinesNameWhatIsSaidOfTheCI: the document of an upgrade gives each part
// of it by its own name, so too the lines its releases differ in, and a run that
// says nothing of either has the lines alone.
// Risk: a part is renamed and a script reads its absence as a CI that is in order.
func TestTheAskedLinesNameWhatIsSaidOfTheCI(t *testing.T) {
	t.Parallel()
	line := []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci"}}
	for want, a := range map[string]coreapi.AskedLines{
		"lines": {Lines: line},
		"ci_lines files lines plain spoiled unjudged": {Lines: line, CILines: line, Files: []model.WiringFile{{File: "a.yml"}},
			Plain: []model.WiringPlain{{File: "a.yml", Line: 6}}, Unjudged: []string{"b.yml"}, Spoiled: "in a.yml"},
		"changed_lines ci_step gone_lines lines lines_unknown new_lines": {Lines: line, From: "1.0.0", To: "2.0.0", New: line,
			Changed: line, Gone: line, CIStep: "put node there", Unknown: "it could not be read"},
	} {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(slices.Sorted(maps.Keys(doc)), " "); got != want {
			t.Errorf("the document's names are %q, want %q", got, want)
		}
	}
}

package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestThePlansLockDecidesTheApprovalInTheWorkflow: init takes the digest and
// whether a plugin is approved from the lock its plan writes, and from no plan
// before. Risk: a file that approves with the digest of an earlier plan, leaves
// the approving step out over a lock that names plugins, or shows a hidden name.
func TestThePlansLockDecidesTheApprovalInTheWorkflow(t *testing.T) {
	t.Parallel()
	lockOf := func(names ...string) []model.Target {
		lock := model.LockRecord{Release: "r", Version: "1.0.0", Fingerprint: "sha256:" + strings.Repeat("a", 64)}
		for _, name := range names {
			lock.Plugins = append(lock.Plugins, model.LockPlugin{Name: name, Version: "1.0.0", Digest: "sha256:" + strings.Repeat("b", 64)})
		}
		data, err := project.WriteLockRecord(lock)
		if err != nil {
			t.Fatal(err)
		}
		return []model.Target{{Path: lockPath(), Data: data}}
	}
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{".git": ""})
	lines := []model.ProjectWiring{{Lines: []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci"}}}}[0]
	hides := func(s string) string { return strings.ReplaceAll(s, "secretname", "<hidden>") }
	for name, c := range map[string]struct {
		plans [][]model.Target
		// the file: none, or one with the digest's place, its digest or no approval
		file, place, digest, approves bool
	}{
		"a good plan":                                {plans: [][]model.Target{lockOf("alpha")}, file: true, digest: true, approves: true},
		"a plan that ends before its lock":           {plans: [][]model.Target{nil}},
		"a lock that cannot be read":                 {plans: [][]model.Target{{{Path: lockPath(), Data: []byte("{")}}}},
		"a good plan, then one that ends early":      {plans: [][]model.Target{lockOf("alpha"), nil}},
		"a good plan, then an unreadable lock":       {plans: [][]model.Target{lockOf("alpha"), {{Path: lockPath(), Data: []byte("{")}}}},
		"a plan with no lock among its targets":      {plans: [][]model.Target{lockOf("alpha"), {{Path: "other"}}}},
		"a plugin whose name the list hides":         {plans: [][]model.Target{lockOf("secretname")}, file: true, place: true, approves: true},
		"a lock with no plugin, after one with some": {plans: [][]model.Target{lockOf("alpha"), lockOf()}, file: true},
	} {
		f := &ciFacts{tree: w.Ports().Tree, root: root, workflow: ShippedWords().read.Workflow}
		for _, targets := range c.plans {
			_ = f.then(targets, hides, nil)
		}
		got := f.whole(lines)
		if !c.file {
			// the lines keep their named place, and no file is filled
			if len(got.Files) != 0 {
				t.Errorf("%s: a file is given: %+v", name, got.Files)
			}
			continue
		}
		if len(got.Files) != 1 {
			t.Errorf("%s: files %+v", name, got.Files)
			continue
		}
		text := got.Files[0].Text
		if strings.Contains(text, ciDigestPlace) != c.place || strings.Contains(text, "--digest sha256:bb") || strings.Contains(text, "plugin approve") != c.approves {
			if !c.digest {
				t.Errorf("%s:\n%s", name, text)
			}
		}
		_, sum, err := ciApproval([]model.LockPlugin{{Name: "alpha", Version: "1.0.0", Digest: "sha256:" + strings.Repeat("b", 64)}}, asIs)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text, "--digest "+string(sum)+" --apply") != c.digest || got.Files[0].Approves != c.digest {
			t.Errorf("%s: approves %v, digest wanted %v:\n%s", name, got.Files[0].Approves, c.digest, text)
		}
		if c.place && strings.Contains(text, "secretname") {
			t.Errorf("%s: the name is shown", name)
		}
	}
}

// TestANodeToolsEntryIsNoStepAndAGlobalInstallIsOne: from the lines init makes
// itself to the filled file. Risk: a step a person has nothing true to put in,
// or a linter the job never installs.
func TestANodeToolsEntryIsNoStepAndAGlobalInstallIsOne(t *testing.T) {
	t.Parallel()
	programs := []plugin.Program{{Script: &plugin.ProgramScript{ID: "eslint", Manifest: "node_modules/eslint/package.json"}}}
	outside, err := outsideLines("eslint", programs, []string{"eslint@10.16.0"}, ProjectWiringAsk{Root: "proj"})
	if err != nil || len(outside) != 2 {
		t.Fatalf("outsideLines = %+v, %v; want the install and the entry", outside, err)
	}
	const global = "npm i @ast-grep/cli@0.51.0 -g"
	lines := append(outside, model.WiringLine{Kind: model.WiringInstall, Tool: "ast-grep", Text: global,
		Place: model.WiringPlace{How: model.WiringAsCommand}})
	w := porttest.NewWorld(t)
	f := &ciFacts{tree: w.Ports().Tree, root: w.Seed("proj", map[string]string{".git": ""}), workflow: ShippedWords().read.Workflow, read: true}
	got := f.whole(model.ProjectWiring{Lines: lines})
	if len(got.Files) != 1 {
		t.Fatalf("files %+v", got.Files)
	}
	text := got.Files[0].Text
	if strings.Contains(text, "<the install of") || !strings.Contains(text, "          "+global+"\n") || !strings.Contains(text, "setup-node") {
		t.Errorf("want the global install, node and no place:\n%s", text)
	}
}

// TestAToolWithNothingToJudgeHasNoCILine: init prints for CI what check asks
// for. A tool that judges workflows has its line where init is about to give
// the workflow, which is then there to judge.
// Risk: a step init asks for and check does not, or the other way round.
func TestAToolWithNothingToJudgeHasNoCILine(t *testing.T) {
	t.Parallel()
	line := "lint run"
	ask := ProjectWiringAsk{Words: ShippedWords()}
	for name, c := range map[string]struct {
		judges string
		files  map[string]string
		want   int
	}{
		"nothing to judge":                           {judges: "*.lint", files: map[string]string{".git": ""}},
		"a file to judge":                            {judges: "a.lint", files: map[string]string{".git": "", "a.lint": "x"}, want: 1},
		"workflows, and init gives one":              {judges: ".github/workflows/*.yml", files: map[string]string{".git": ""}, want: 1},
		"workflows, and the project's CI is its own": {judges: ".github/workflows/*.yml", files: map[string]string{".git": "", ".gitlab-ci.yml": "a: {}\n"}},
	} {
		w := porttest.NewWorld(t)
		files := wiredAt(w.Ports().Tree, w.Seed("proj", c.files))
		var paths []string
		for p := range c.files {
			paths = append(paths, p)
		}
		files.judged = toJudge{list: func() ([]string, bool) { return paths, true }}
		got, err := toolLines("lint", plugin.Tool{Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{c.judges}}}, ask, files)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range got {
			if l.Kind == model.WiringCI {
				n++
			}
		}
		if n != c.want {
			t.Errorf("%s: %d CI lines in %+v, want %d", name, n, got, c.want)
		}
	}
}

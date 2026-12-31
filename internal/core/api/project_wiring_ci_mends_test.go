package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestThePlansLockDecidesTheApprovalInTheWorkflow: init takes the digest and
// whether a plugin is approved from the lock its plan writes, and from no plan
// before. Risk: a file that approves with the digest of an earlier plan, leaves
// the approving step out over a lock that names plugins, or shows a hidden name.
func TestThePlansLockDecidesTheApprovalInTheWorkflow(t *testing.T) {
	t.Parallel()
	lockOf := func(names ...string) []model.Target {
		lock := model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "r", Version: "1.0.0", Fingerprint: "sha256:" + strings.Repeat("a", 64)}}}
		for _, name := range names {
			lock.Head().Plugins = append(lock.First().Plugins, model.LockPlugin{Name: name, Version: "1.0.0", Digest: "sha256:" + strings.Repeat("b", 64)})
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

// TestAWorkflowToolHasItsHookLineBesideTheWorkflowInitGives: in a project with
// no CI of its own, the workflow init prints is what check judges once it is
// saved, so every line of a tool that judges it is printed with it, and the hook
// line says which file it is for. With no whole workflow there is none.
// Risk: check asks, after the workflow is saved, for a line init left out.
func TestAWorkflowToolHasItsHookLineBesideTheWorkflowInitGives(t *testing.T) {
	t.Parallel()
	run, fixed := "lint run", "other --table sha256:00"
	lint := plugin.Tool{Tool: "lint", Setting: &plugin.Setting{Argv: &plugin.SettingArgv{File: "c.json", Argv: []string{"--config", "{file}"}}},
		Wiring: &plugin.Wiring{RunLine: &run, Judges: []string{".github/workflows/*.yml"}}}
	other := plugin.Tool{Tool: "other", Wiring: &plugin.Wiring{RunLine: &fixed, Judges: []string{"go.mod"}}}
	const saved = "; it is for " + ownWorkflow + ", once that is saved"
	for name, c := range map[string]struct {
		files         []string
		tools         []string
		lines, saysIt bool
	}{
		"no CI":                           {files: []string{"go.mod"}, tools: []string{"lint"}, lines: true, saysIt: true},
		"a workflow of its own":           {files: []string{"go.mod", ".github/workflows/a.yml"}, tools: []string{"lint"}, lines: true},
		"another CI":                      {files: []string{"go.mod", ".gitlab-ci.yml"}, tools: []string{"lint"}},
		"no whole workflow for the lines": {files: []string{"go.mod"}, tools: []string{"lint", "other"}},
	} {
		w := porttest.NewWorld(t)
		seed := map[string]string{".git": ""}
		for _, f := range c.files {
			seed[f] = "x"
		}
		root := w.Seed("proj", seed)
		// init also names the base ref, and finds none here
		bases := map[[2]string]string{}
		for _, ref := range baseRefs() {
			bases[[2]string{ref, "HEAD"}] = ""
		}
		w.SeedRepo(root, porttest.Repo{Bases: bases, Head: &model.HeadTree{Untracked: c.files}})
		world := w.Ports()
		history := world.History
		got, err := ProjectWiringOf(t.Context(), world, ProjectWiringAsk{
			OpenHistory: func() (port.History, error) { return history, nil },
			Root:        root, Tools: c.tools, Released: map[string]plugin.Tool{"lint": lint, "other": other}, Words: ShippedWords(),
			Line:  func(argv []string) (string, error) { return strings.Join(argv, " "), nil },
			Hooks: map[string]string{"lint": "pre-commit"},
		})
		if err != nil {
			t.Fatal(err)
		}
		var kinds []model.WiringKind
		says := false
		for _, l := range got.Lines {
			if l.Tool == "lint" && l.Kind != model.WiringCI {
				kinds = append(kinds, l.Kind)
				says = says || l.Kind == model.WiringHook && strings.HasSuffix(l.Where, saved)
			}
		}
		slices.Sort(kinds)
		var want []model.WiringKind
		if c.lines {
			want = []model.WiringKind{model.WiringHook, model.WiringRun, model.WiringSetting}
			slices.Sort(want)
		}
		if !slices.Equal(kinds, want) || says != c.saysIt {
			t.Errorf("%s: lines %v, want %v; the hook line says the workflow %v; lines %+v, no hook %+v", name, kinds, want, says, got.Lines, got.NoHook)
		}
	}
}

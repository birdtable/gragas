package coreapi

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// Each file against the globs of two tools that collect their own: what the
// tools themselves pick up.
func TestAToolHasSomethingToJudgeAsItCollects(t *testing.T) {
	t.Parallel()
	actionlint := []string{".github/workflows/**/*.yml", ".github/workflows/**/*.yaml"}
	zizmor := []string{
		".github/workflows/*.yml", ".github/workflows/*.yaml", "**/action.yml", "**/action.yaml",
		".github/dependabot.yml", ".github/dependabot.yaml",
	}
	for _, c := range []struct {
		file               string
		actionlint, zizmor bool
	}{
		{"go.sum", false, false},
		{".github/workflows/a.yml", true, true},
		{".github/workflows/a.yaml", true, true},
		{".github/workflows/a.YML", false, false},
		{".github/workflows/sub/a.yml", true, false},
		{"workflows/a.yml", false, false},
		{".github/a.yml", false, false},
		{"sub/.github/workflows/a.yml", false, false},
		{"action.yml", false, true},
		{"action.yaml", false, true},
		{".github/actions/x/action.yml", false, true},
		{".hidden/action.yml", false, true},
		{"node_modules/x/action.yml", false, true},
		{"vendor/x/action.yaml", false, true},
		{"Action.yml", false, false},
		{"d/my-action.yml", false, false},
		{".github/dependabot.yml", false, true},
		{".github/dependabot.yaml", false, true},
		{"dependabot.yml", false, false},
		{"sub/.github/dependabot.yml", false, false},
	} {
		on := filesToJudge("go.mod", c.file)
		for tool, want := range map[string]struct {
			globs []string
			has   bool
		}{"actionlint": {actionlint, c.actionlint}, "zizmor": {zizmor, c.zizmor}} {
			why := on.nothing(plugin.Tool{Wiring: &plugin.Wiring{Judges: want.globs}})
			if (why == "") != want.has {
				t.Errorf("%s with %q: %q, want something to judge: %v", tool, c.file, why, want.has)
			}
		}
	}
	m := plugin.Tool{Wiring: &plugin.Wiring{Judges: actionlint}}
	if why := (toJudge{}).nothing(m); why != "" {
		t.Errorf("files that could not be listed: %q, want the lines asked for", why)
	}
	if why := filesToJudge().nothing(plugin.Tool{Wiring: &plugin.Wiring{}}); why != "" {
		t.Errorf("no judges: %q, want the lines asked for", why)
	}
}

// check asks for no CI step of a tool with nothing to judge, says so once and
// counts none of its rules as held; one file, and the step is asked for.
func TestCheckAsksForAStepOnceThereIsAFileToJudge(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	line := "lint run"
	manifests := map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{"*.lint"}}}}
	for name, c := range map[string]struct {
		files    []string
		places   []string
		says     int
		findings int
		notInCI  int
	}{
		"no file":              {places: []string{flow}, says: 1, notInCI: 1},
		"no file, no CI tier":  {says: 1, notInCI: 1},
		"one file":             {files: []string{"a.lint"}, places: []string{flow}, findings: 1},
		"one file, no CI tier": {files: []string{"a.lint"}},
	} {
		repo := fstest.MapFS{flow: {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: true\n")}}
		h := atBase{head: repo, base: repo}
		in := wiredProject{repo: repo, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): c.places}}},
			BaseRef:     "main",
			OpenHistory: func() (port.History, error) { return h, nil },
		}}
		look := ciTools{
			book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
			inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
			manifests: manifests,
			waived:    func(string) (string, bool) { return "", false },
			today:     "2026-12-24",
			judged:    filesToJudge(c.files...),
		}
		got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
		says := len(slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool {
			return !strings.Contains(n.Msg, "nothing to judge") || !strings.Contains(n.Msg, "*.lint")
		}))
		if says != c.says || len(got.Findings) != c.findings || got.MustNotInCI != c.notInCI {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// check asks for no hook line of a tool with nothing to judge, and asks for it
// again once a workflow is added.
func TestCheckAsksForAHookLineOnceAWorkflowIsAdded(t *testing.T) {
	t.Parallel()
	line := "lint run"
	from := toPlace{
		builds:    []string{"lint"},
		runs:      map[string]string{"lint": line},
		manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{".github/workflows/**/*.yml"}}}},
	}
	for name, c := range map[string]struct {
		files       []string
		hooks, says int
	}{
		"no workflow":      {says: 1},
		"a workflow added": {files: []string{".github/workflows/ci.yml"}, hooks: 1},
	} {
		var hooks []model.WiringLine
		check := placedCheck{judged: filesToJudge(c.files...), from: from, hooks: &hooks}
		check.hookLines(fstest.MapFS{}, map[string]string{"lint": model.TierPreCommit})
		if len(hooks) != c.hooks || len(check.out.NotChecked) != c.says {
			t.Errorf("%s: hook lines %+v, not checked %+v", name, hooks, check.out.NotChecked)
		}
	}
}

// TestAProjectBelowTheRootJudgesByItsOwnPathsToo: the files of a repository are
// known to a project in a folder of it by their paths from that folder too, and
// one beside the folder by its own alone. Risk: an upgrade asks for the hook line
// of a tool init says has nothing to judge, or leaves one out that has.
func TestAProjectBelowTheRootJudgesByItsOwnPathsToo(t *testing.T) {
	t.Parallel()
	all := filesToJudge("svc/a.sh", "svcs/b.sh", "c.sh")
	whole := []string{"svc/a.sh", "svcs/b.sh", "c.sh"}
	for name, c := range map[string]struct {
		folder string
		want   []string
	}{
		"no folder":            {"", whole},
		"the root's own":       {".", whole},
		"a folder of the root": {"svc", append(slices.Clone(whole), "a.sh")},
	} {
		if got, listed := all.below(c.folder).list(); !listed || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, %v; want %q", name, got, listed, c.want)
		}
	}
	if (toJudge{}).below("svc").list != nil {
		t.Error("a list that was never opened is opened by the folder")
	}
}

func filesToJudge(paths ...string) toJudge {
	return toJudge{list: func() ([]string, bool) { return paths, true }}
}

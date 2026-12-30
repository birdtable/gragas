package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// atBase is a history whose merge base holds these files.
type atBase struct {
	port.History
	head, base fstest.MapFS
	broken     error
	linked     string // a file the base has as a link
}

func (h atBase) Base(context.Context, model.Root, string, string) (string, error) {
	return "base", nil
}

func (h atBase) Files(_ context.Context, _ model.Root, rev string) ([]model.Entry, error) {
	files := h.head
	if rev == "base" {
		files = h.base
	}
	var out []model.Entry
	for name := range files {
		out = append(out, model.Entry{Path: name})
	}
	return out, nil
}

func (h atBase) Blob(_ context.Context, _ model.Root, _, name string) ([]byte, error) {
	if h.broken != nil {
		return nil, h.broken
	}
	if name == h.linked {
		return nil, port.ErrLinked
	}
	f, ok := h.base[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return f.Data, nil
}

// TestACommandTheMergeBaseRanIsNotLetOffAsCannotBeTold: held at the base and
// then only behind a task is a finding, which a waiver clears; behind a task on
// both sides is listed; held on both is nothing; a base that cannot be read is
// said. Risk: a change takes a tool out of CI and the answer gets milder.
func TestACommandTheMergeBaseRanIsNotLetOffAsCannotBeTold(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	line := "{tool} run"
	tree := func(run string) fstest.MapFS {
		return fstest.MapFS{
			flow:           {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + run + "\n")},
			"Makefile":     {Data: []byte(".PHONY: lint\nlint:\n\tlint run\n")},
			"Taskfile.yml": {Data: []byte("tasks:\n  lint:\n    cmds: [lint run]\n")},
			"x.sh":         {Data: []byte("lint run\n")},
		}
	}
	check := func(h atBase, waived string, lines ...func(model.Skip) model.Skip) model.ProjectCheck {
		skip := skipAt("a.b.1", waived, "2099-01-01")
		for _, change := range lines {
			skip = change(skip)
		}
		c := ciTools{
			book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
			inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
			manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
			waived:    func(string) (string, bool) { return "", false },
			skips:     []model.Skip{skip},
			today:     "2026-12-24",
		}
		in := wiredProject{repo: h.head, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			BaseRef:     "main",
			OpenHistory: func() (port.History, error) { return h, nil },
		}}
		return c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	}
	task := tree("task lint")
	for _, before := range []string{"lint run", "make lint"} {
		got := check(atBase{head: task, base: tree(before)}, "none")
		if len(got.Findings) != 1 || len(got.NotChecked) != 0 || !strings.Contains(got.Findings[0].Msg, `ran "lint run"`) ||
			!strings.Contains(got.Findings[0].Msg, flow) {
			t.Errorf("%q then a task: %+v", before, got)
		}
		if got := check(atBase{head: task, base: tree(before)}, "x.sh"); len(got.Findings) != 0 || len(got.Exempt) != 1 {
			t.Errorf("%q then a task, waived: %+v", before, got)
		}
		if got := check(atBase{head: task, base: tree(before)}, "x.sh", forGood); len(got.Findings) != 1 {
			t.Errorf("%q then a task, under a line with no until: %+v", before, got)
		}
	}
	if got := check(atBase{head: task, base: task}, "none"); len(got.Findings) != 0 || len(got.NotChecked) != 1 {
		t.Errorf("a task on both sides: %+v", got)
	}
	ran := tree("lint run")
	if got := check(atBase{head: ran, base: ran}, "none"); len(got.Findings) != 0 || len(got.NotChecked) != 0 || len(got.Wiring) != 1 {
		t.Errorf("held on both: %+v", got)
	}
	got := check(atBase{head: task, base: ran, broken: errors.New("no object")}, "none")
	if len(got.Findings) != 0 || len(got.NotChecked) != 2 || !strings.Contains(got.NotChecked[1].Msg, "no object") {
		t.Errorf("a base that cannot be read: %+v", got)
	}
	// a file a step calls, not the workflow, that the base read cannot take
	long := tree("make lint")
	long["Makefile"] = &fstest.MapFile{Data: make([]byte, maxRead+1)}
	for name, h := range map[string]atBase{
		"past the cap": {head: task, base: long},
		"a link":       {head: task, base: tree("make lint"), linked: "Makefile"},
	} {
		got := check(h, "none")
		if len(got.Findings) != 0 || len(got.NotChecked) != 2 || !strings.Contains(got.NotChecked[1].Msg, "Makefile") {
			t.Errorf("a called file %s: %+v", name, got)
		}
	}
	// a workflow of the base that does not parse, or calls what is not read
	for text, want := range map[string]string{
		"- a\n": "cannot be read as a mapping",
		"on: [push]\njobs:\n  b:\n    uses: a/b/.github/workflows/x.yml@v1\n": "which gragas does not read",
	} {
		unread := tree("lint run")
		unread[flow] = &fstest.MapFile{Data: []byte(text)}
		got := check(atBase{head: task, base: unread}, "none")
		if len(got.Findings) != 0 || len(got.NotChecked) != 2 || !strings.Contains(got.NotChecked[1].Msg, want) {
			t.Errorf("a base workflow that %s: %+v", want, got)
		}
	}
}

// TestAStepTheMergeBaseRanIsNotLetOffByACIFileThatCannotBeFollowed: the
// workflow is gone and another system's file is there.
//
// Risk: a change moves a tool out of every CI that is read and stays green.
func TestAStepTheMergeBaseRanIsNotLetOffByACIFileThatCannotBeFollowed(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	line := "{tool} run"
	ran := fstest.MapFS{flow: {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: lint run\n")}}
	other := fstest.MapFS{"Jenkinsfile": {Data: []byte("x\n")}}
	called := fstest.MapFS{
		flow:       {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make lint\n")},
		"Makefile": {Data: []byte(".PHONY: lint\nlint:\n\tlint run\n")},
	}
	c := ciTools{
		book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
		manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
		waived:    func(string) (string, bool) { return "", false },
		today:     "2026-12-24",
	}
	for name, h := range map[string]struct {
		base     fstest.MapFS
		findings int
		listed   int
	}{
		"ran at the base":  {ran, 1, 0},
		"never a workflow": {other, 0, 1},
		"ran by a call":    {called, 1, 0},
		"cannot be read":   {ran, 0, 2},
	} {
		history := atBase{head: other, base: h.base}
		if name == "cannot be read" {
			history.broken = errors.New("no object")
		}
		in := wiredProject{repo: other, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			BaseRef:     "main",
			OpenHistory: func() (port.History, error) { return history, nil },
		}}
		got := c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
		if len(got.Findings) != h.findings || len(got.NotChecked) != h.listed {
			t.Errorf("%s: %+v", name, got)
		}
		if h.findings > 0 && !strings.Contains(got.Findings[0].Msg, "cannot follow Jenkinsfile") {
			t.Errorf("%s: %s", name, got.Findings[0].Msg)
		}
	}
}

// TestTheTablesLineGoneSinceTheMergeBaseIsNotJudged: the tool whose line holds
// {table} is judged as any other where no workflow is left.
//
// Risk: the step is taken out and the answer is advice, or the project of
// another CI is told to add a workflow.
func TestTheTablesLineGoneSinceTheMergeBaseIsNotJudged(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	ran := fstest.MapFS{flow: {Data: []byte(safeCI)}}
	other := fstest.MapFS{"Jenkinsfile": {Data: []byte("x\n")}}
	c := ciTools{
		book:        model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay:      []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
		manifests:   map[string]plugin.Tool{"lint": tabled()},
		waived:      func(string) (string, bool) { return "", false },
		today:       "2026-12-24",
		words:       runWords{Table: "sha256:22", Package: publishedAs("@example/rules")},
		notHeldRuns: func([]string) []model.GateFinding { return nil },
	}
	check := func(head, base fstest.MapFS) model.ProjectCheck {
		in := wiredProject{repo: head, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			BaseRef:     "main",
			OpenHistory: func() (port.History, error) { return atBase{head: head, base: base}, nil },
		}}
		return c.gatheredCheck(t.Context(), in, strings.Clone, model.ProjectCheck{})
	}
	if got := check(fstest.MapFS{}, ran); !missingWith(got, "a.b.1", "at the merge base "+flow+" ran it", tabledLine) {
		t.Errorf("ran at the base and gone: %+v", got)
	}
	got := check(other, fstest.MapFS{})
	if len(got.Findings) != 0 || !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "cannot follow Jenkinsfile") }) {
		t.Errorf("a CI that cannot be followed alone: %+v", got)
	}
}

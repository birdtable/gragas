package coreapi_test

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	prePush  = "hooks/pre-push"
	vitest   = `{"scripts":{"test":"vitest run"}}`
	npmTest  = "#!sh\nset -eu\nnpm test\n"
	byScript = "#!sh\nset -eu\nnode tools/gate.mjs\n"
)

// gatesSaid is what the four keys say of a project of files whose merge base
// held before, each key bound by a rule of level.
func gatesSaid(t *testing.T, before, files map[string]string, must bool) coreapi.RepoFindings {
	t.Helper()
	return gatesBeside(t, before, files, nil, must)
}

// gatesBeside is gatesSaid with files in the folder that git does not track.
func gatesBeside(t *testing.T, before, files, untracked map[string]string, must bool) coreapi.RepoFindings {
	t.Helper()
	return coreapi.CheckRepo(context.Background(), gatesAsk(t, before, files, untracked, must))
}

// gatesAsk is the audit gatesBeside runs.
func gatesAsk(t *testing.T, before, files, untracked map[string]string, must bool) coreapi.RepoAudit {
	t.Helper()
	repo := porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: before, Links: map[string]string{}}}}
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"x": "y"})
	w.SeedRepo(root, repo)
	work := fstest.MapFS{}
	for p, s := range files {
		work[p] = &fstest.MapFile{Data: []byte(s)}
	}
	for p, s := range untracked {
		work[p] = &fstest.MapFile{Data: []byte(s)}
	}
	a := coreapi.RepoAudit{History: w.Ports().History, FileNames: w.Ports().FileNames, Root: root, Src: work, Today: "2026-06-01",
		Words: coreapi.ShippedWords(),
		Rules: map[string]string{audit.KeyCached: "t.cached", audit.KeySelected: "t.selected"}}
	if must {
		a.Must = []string{audit.KeyCached, audit.KeySelected}
		a.MustRules = map[string][]model.RuleID{audit.KeyCached: {"t.cached"}, audit.KeySelected: {"t.selected"}}
	}
	return a
}

// TestWithoutTheWordsNoKeyOfTheGatesIsJudged: with no words a `node` step reads
// as any program, and the whole test run after it would pass the keys. Risk: a
// build that cannot read its words file says green of what it did not read.
func TestWithoutTheWordsNoKeyOfTheGatesIsJudged(t *testing.T) {
	t.Parallel()
	files := map[string]string{prePush: byScript + "go test -count=1 ./...\n", "go.mod": "module m\n"}
	keys := []string{audit.KeyCached, audit.KeySelected, audit.KeyGolden, audit.KeyOwnScripts}
	for name, must := range map[string]bool{"a must rule": true, "a should rule": false} {
		a := gatesAsk(t, files, files, nil, must)
		a.Words, a.Rules, a.MustRules = coreapi.CIWords{}, map[string]string{}, map[string][]model.RuleID{}
		for _, key := range keys {
			a.Rules[key] = "t." + key
			if must {
				a.MustRules[key] = []model.RuleID{model.RuleID("t." + key)}
			}
		}
		if must {
			a.Must = keys
		}
		got := coreapi.CheckRepo(context.Background(), a)
		said := 0
		for _, n := range got.Unjudged {
			if strings.Contains(n.Msg, a.Words.Missing()) {
				said++
			}
		}
		want := 0
		if must {
			want = 4
		}
		if red, halting, _ := counts(got); red != 0 || said != 4 || halting != want {
			t.Errorf("%s: red %d, rows that say why %d, halting %d: %+v", name, red, said, halting, got)
		}
	}
}

// counts are the findings, the rows that end the run and the rows that do not
// of the gate keys.
func counts(got coreapi.RepoFindings) (red, halting, counted int) {
	for _, f := range got.Findings {
		if strings.HasPrefix(f.Rule, "t.") {
			red++
		}
	}
	for _, n := range got.Unjudged {
		switch {
		case n.Tool != "":
			halting++
		case n.Counted:
			counted++
		}
	}
	return red, halting, counted
}

func plus(files map[string]string, more ...string) map[string]string {
	out := maps.Clone(files)
	for i := 0; i+1 < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}

func TestTheGateKeysEndARunByWhatKeepsThemFromBeingJudged(t *testing.T) {
	t.Parallel()
	// a TypeScript project, with no go.mod
	ts := map[string]string{prePush: npmTest, "package.json": vitest, "a.ts": "export {}\n"}
	moved := plus(ts, prePush, byScript, "tools/gate.mjs", "1\n")
	flow := plus(ts, ".github/workflows/c.yml", "jobs:\n  t:\n    steps:\n      - run: go test ./...\n")
	for name, c := range map[string]struct {
		before, files         map[string]string
		must                  bool
		red, halting, counted int
	}{
		"green":                          {ts, ts, true, 0, 0, 0},
		"a red from a workflow":          {ts, flow, true, 1, 0, 0},
		"moved into a script":            {ts, moved, true, 2, 0, 0},
		"in a script at the base too":    {moved, moved, true, 0, 0, 2},
		"a script, no must rule":         {ts, moved, false, 0, 0, 0},
		"a script beside a missing file": {ts, plus(moved, prePush, byScript+"./bin/gate\n"), true, 0, 2, 0},
		"no test run":                    {ts, plus(ts, prePush, "#!sh\nset -eu\necho ok\n"), true, 0, 2, 0},
	} {
		red, halting, counted := counts(gatesSaid(t, c.before, c.files, c.must))
		if red != c.red || halting != c.halting || counted != c.counted {
			t.Errorf("%s: %d findings, %d rows that end the run, %d counted; want %d, %d, %d", name, red, halting, counted, c.red, c.halting, c.counted)
		}
	}
}

func TestTheGatesReadTrackedFilesAlone(t *testing.T) {
	t.Parallel()
	files := map[string]string{prePush: "#!sh\nset -eu\n./build/gate.sh\n", "a.ts": "export {}\n"}
	untracked := map[string]string{"build/gate.sh": "#!sh\nnpx vitest run\n"}
	if red, halting, _ := counts(gatesBeside(t, files, files, untracked, true)); red != 0 || halting != 2 {
		t.Errorf("%d findings, %d rows that end the run", red, halting)
	}
}

// TestAMakeTargetKeepsItsRedsAndIsHeldToItsVariables: a GOFLAGS before make
// reaches the recipe, and a Makefile read in part still shows what is red in it.
// Risk: a red our own check gives is lost.
func TestAMakeTargetKeepsItsRedsAndIsHeldToItsVariables(t *testing.T) {
	t.Parallel()
	data, err := fs.ReadFile(os.DirFS("../../host/assets/audit"), "ci_words.json")
	if err != nil {
		t.Fatal(err)
	}
	words, err := project.ParseWords(data)
	if err != nil {
		t.Fatal(err)
	}
	const whole = ".PHONY: test\ntest:\n\tgo test -count=1 ./...\n"
	for name, c := range map[string]struct{ hook, makefile, red string }{
		"as it is":       {"make test", whole, ""},
		"GOFLAGS before": {"GOFLAGS=-run=X make test", whole, audit.KeySelected},
		"read in part":   {"make test", "V ?= 1\n.PHONY: test\ntest:\n\tgo test ./...\n", audit.KeyCached},
		"not .PHONY":     {"make test", "test:\n\tgo test ./...\n", audit.KeyCached},
	} {
		repo := fstest.MapFS{"Makefile": {Data: []byte(c.makefile)}}
		makes := func(target string) (string, []string, []string, string) {
			return words.MakeTarget(func(file string) ([]byte, error) { return fs.ReadFile(repo, file) }, target)
		}
		got := audit.Follow(audit.FollowInput{
			Gates:  []audit.GateText{{File: "hooks/pre-push", Text: c.hook, Errexit: true}},
			Read:   func(file string) (string, error) { data, err := repo.ReadFile(file); return string(data), err },
			Target: audit.GateTargets(audit.TierInput{Repo: repo}, makes),
		})
		found, _ := audit.CheckTestSteps(audit.RepoRules{audit.KeyCached: "a.b.1", audit.KeySelected: "a.b.2"}, got)
		var red []string
		for _, f := range found {
			red = append(red, f.Key)
		}
		if strings.Join(slices.Compact(red), " ") != c.red {
			t.Errorf("%s: found %q, want %q, lost %+v", name, red, c.red, got.Lost)
		}
	}
}

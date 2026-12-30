package root

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// newerInit is a run of init --kind project with args, by the build 1.2.3,
// where the source lineFrom holds release 1.0.0 of table files, which asks for
// gragas 9.9.9.
func newerInit(t *testing.T, files map[string]string, args ...string) *journalProcess {
	t.Helper()
	j := initProcess(t, files, append([]string{"--kind", "project", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0"}, args...)...)
	w := j.sc.out
	w.SeedAnnotatedRelease(lineFrom, "v1.0.0", "demo", newerTables())
	w.CommitTip(lineFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	w.SeedStore(porttest.StoreSeed{Fails: errors.New("no store")})
	j.p.Config.CacheDir = "/cache" // where the world places a release it fetches
	w.Seed(config.ReleasesDir(j.p.Config.CacheDir), nil)
	j.p.Contract = j.p.World.Schema
	return j
}

// newerTables is the release of newerInit's source.
func newerTables() map[string]string {
	return map[string]string{"rulebook.json": `{"contract":3,"made_up":true,"min_engine":"9.9.9","name":"demo","version":"1.0.0"}` + "\n"}
}

// TestInitNamesTheGragasToInstall: init over a release that asks for a newer
// gragas ends not ready on both versions and the one to install, with no line
// to add for a tool and no question on the parts, and writes nothing.
//
// Risk: a person is asked, or told to add lines, for a release this build
// cannot follow.
func TestInitNamesTheGragasToInstall(t *testing.T) {
	t.Parallel()
	const what, next = "this gragas is 1.2.3, below the 9.9.9 the release asks for", "install gragas 9.9.9 or later"
	for name, c := range map[string]struct {
		args  []string
		hash  bool // the content hash is given
		asked int  // the questions, at a terminal
	}{
		"planned":                {args: []string{"--tags", "part:base"}},
		"planned, its hash":      {args: []string{"--tags", "part:base"}, hash: true},
		"planned for a tool":     {args: []string{"--tags", "part:base", "--tools", "made-up-linter"}, hash: true},
		"applied":                {args: []string{"--tags", "part:base", "--apply"}, hash: true},
		"as json":                {args: []string{"--tags", "part:base", "--json"}, hash: true},
		"at a terminal":          {asked: 1},
		"at a terminal, applied": {args: []string{"--apply"}, asked: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := c.args
			if c.hash {
				args = append([]string{"--content-hash", porttest.TreeSum(newerTables())}, args...)
			}
			j := newerInit(t, nil, args...)
			if c.asked > 0 {
				j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{""}})
			}
			var out strings.Builder
			asJSON := slices.Contains(c.args, "--json")
			if asJSON {
				j.p.Stdout = &out
			}
			code := j.run()
			said := j.told() + sayOf(j) + out.String()
			if code != exit.NotReady || !strings.Contains(said, what) || !strings.Contains(said, next) {
				t.Errorf("exit %d, want %d, %q and %q\n%s", code, exit.NotReady, what, next, said)
			}
			if asked := j.sc.out.Asked; len(asked) != c.asked {
				t.Errorf("init asked %q, want %d questions", asked, c.asked)
			}
			if strings.Contains(said, coreapi.PointerLine) || strings.Contains(said, "gragas check") {
				t.Errorf("init says a line to add:\n%s", said)
			}
			if j.has(pinPath) || j.has(".gragas/lock.json") || j.has(".gragas/state.json") || j.has(".gragas/history.jsonl") || j.has(".gitignore") || len(j.runs()) != 0 {
				t.Errorf("init wrote into the project:\n%s", said)
			}
			if !asJSON {
				return
			}
			var r coreapi.Result
			if err := json.Unmarshal([]byte(out.String()), &r); err != nil || r.Ended != string(model.NotReady) || r.Next != next || r.Data != nil {
				t.Errorf("the document is %+v, %v; want it not ready, next %q and no data", r, err, next)
			}
		})
	}
}

// TestInitThatAsksForANewerGragasLeavesAnOpenRun: a run that a stopped process
// left open stays as it was.
//
// Risk: a refused init changes the project after all, and does not say so.
func TestInitThatAsksForANewerGragasLeavesAnOpenRun(t *testing.T) {
	t.Parallel()
	j := newerInit(t, map[string]string{"a.txt": "whole"}, "--tags", "part:base", "--apply")
	j.begin("r1", "", clock, put("a.txt", "half"))
	if code := j.run(); code != exit.NotReady || openRuns(j.runs()) != "r1" || j.file("a.txt") != "half" {
		t.Errorf("exit %d, open runs %q, a.txt %q; want %d and the run as it was\n%s", code, openRuns(j.runs()), j.file("a.txt"), exit.NotReady, j.told())
	}
}

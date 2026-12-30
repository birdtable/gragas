package journeys

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// waitingBound binds base.naming.1 to the standin alone, with an option only
// the project can fill, so the rule waits until its pin names the place.
func waitingBound(t *testing.T, s builtSource) {
	t.Helper()
	const naming, places = "core/base/rules/naming.jsonl", "places.jsonl"
	put(t, s.book, map[string]string{places: `{"example":["internal/**"],"line":"The folders of each layer.","place_id":"layers","shape":"paths"}` + "\n"})
	write(t, s.book, naming, replaced(t, read(t, s.book, naming), `{"id":"base.naming.1",`,
		`{"bindings":[{"tool":"standin","target":"source","entry":"forbidden","options":{"deny":[null]},"fills":{"/deny/0":"layers"},"severity":"error","rung":2,"run_point":"push"}],"id":"base.naming.1",`, 1))
	commitAll(t, s.book, s.env)
}

// TestTheListNamesEachWayARuleStandsOnceWithItsReason: a project with a rule
// skipped in the pin, a line of its own weaker than the release, a rule that
// waits for a place and parts it did not take. The text and --json say each
// once with its reason, and the rows add up to the holds file. It approves a
// plugin, so it runs hosted only. Risk: a rule that is not held, left out of
// the list or said with no reason.
func TestTheListNamesEachWayARuleStandsOnceWithItsReason(t *testing.T) {
	t.Parallel()
	dir, env := builtProject(t, func(t *testing.T, s builtSource) {
		t.Helper()
		standinBoundProviding(t, s, `"entries", "build", "compare"`)
	}, waitingBound)
	if !standinRuns(t, dir, env) {
		ends(t, "with no block", run(t, dir, env, "check", "--list"), 4, "standin rules were not checked")
		return
	}
	pin := read(t, dir, filepath.Join(".gragas", "pin.json"))
	write(t, dir, filepath.Join(".gragas", "pin.json"), strings.TrimSuffix(pin, "}\n")+`,"skip":[{"rule":"base.errors.2"}]}`+"\n")
	// The project's own lines: a config at the root is a finding of its own.
	put(t, dir, map[string]string{".gragas/presets/standin/project.conf": "errcheck info\n"})
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")

	wants := map[string]struct{ state, text string }{
		"base.errors.1": {"", "own line weaker than the release at .gragas/presets/standin/project.conf:1"},
		"base.errors.2": {"left_out", "left out; skipped in ."},
		"base.naming.1": {"waiting", "waiting, layers"},
		"go.errors.1":   {"not_taken", "not taken"},
	}
	plain := run(t, dir, env, "check").code
	text := run(t, dir, env, "check", "--list")
	if text.code != plain {
		t.Errorf("the list ends %d and check %d:\n%s%s", text.code, plain, text.stdout, text.stderr)
	}
	for rule, want := range wants {
		var said []string
		for line := range strings.Lines(text.stdout) {
			if strings.Contains(line, rule+" (") {
				said = append(said, line)
			}
		}
		if len(said) != 1 || !strings.Contains(said[0], want.text) {
			t.Errorf("%s is said %q, want once with %q:\n%s", rule, said, want.text, text.stdout)
		}
	}

	got := run(t, dir, env, "check", "--list", "--json")
	var doc struct {
		Rules []struct {
			Rule, State, Why string
			Differences      []struct{ Kind, Word, Path string }
		}
	}
	if err := json.Unmarshal([]byte(got.stdout), &doc); err != nil {
		t.Fatalf("the list under --json: %v\n%s%s", err, got.stdout, got.stderr)
	}
	named := map[string]int{}
	applying := 0
	for _, r := range doc.Rules {
		named[r.Rule]++
		if r.State != "left_out" && r.State != "not_taken" {
			applying++
		}
		want, ok := wants[r.Rule]
		if ok && want.state != "" && r.State != want.state {
			t.Errorf("%s is %q under --json, want %q", r.Rule, r.State, want.state)
		}
		switch r.Rule {
		case "base.errors.1":
			if len(r.Differences) != 1 || r.Differences[0].Kind != "own_line" || r.Differences[0].Word != "weaker" || r.Differences[0].Path != ".gragas/presets/standin/project.conf" {
				t.Errorf("base.errors.1 differs by %+v, want the weaker line of the project's own lines", r.Differences)
			}
		case "base.errors.2":
			if len(r.Differences) != 1 || r.Differences[0].Path != "." {
				t.Errorf("base.errors.2 differs by %+v, want the skip of the whole project", r.Differences)
			}
		case "base.naming.1":
			if r.Why != "layers" {
				t.Errorf("base.naming.1 waits for %q, want layers", r.Why)
			}
		}
	}
	for rule := range wants {
		if named[rule] != 1 {
			t.Errorf("%s has %d rows under --json, want 1:\n%s", rule, named[rule], got.stdout)
		}
	}

	var holds struct {
		Holds struct {
			Held, Half, Reader int
			Open               []struct{ Rule string }
		}
	}
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "holds.json"))), &holds); err != nil {
		t.Fatal(err)
	}
	c := holds.Holds
	if sum := c.Held + c.Half + c.Reader + len(c.Open); sum == 0 || applying != sum {
		t.Errorf("%d rows apply and the holds file counts %d:\n%s", applying, sum, got.stdout)
	}
}

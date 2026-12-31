package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestPlanSaysWhatAnEditAndANewReleaseWouldChange: plan puts each rule that
// differs under a heading, for a release named and for an edit of the pin, says
// nothing would change where nothing does, and writes nothing in the project.
func TestPlanSaysWhatAnEditAndANewReleaseWouldChange(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	shortFolders(t, env)
	old := parentFiles(t)
	source := upgradeRepo(t, env, map[string]map[string]string{"0.9.0": old, "1.0.0": nextRelease(t, old)})
	// no book beside the pin: a folder that is both says which moves
	dir := projectRepoOf(t, nil, bookPin, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	pinPath := filepath.Join(".gragas", "pin.json")
	write(t, dir, pinPath, onePin(`"name":"fixture-parent","source":`+strconv.Quote(source)+`,"version":"0.9.0"`, `"part:std"`))
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0)

	ends(t, "with no commit yet", run(t, dir, env, "plan"), 4, "not ready", "there is no committed pin to compare with")
	commitAll(t, dir, env)

	pin, lock := read(t, dir, pinPath), read(t, dir, filepath.Join(".gragas", "lock.json"))
	ends(t, "with nothing changed", run(t, dir, env, "plan"), 0, "nothing would change", "with the pin committed at HEAD")
	ends(t, "a new release", run(t, dir, env, "plan", "--to", "1.0.0"), 0,
		"Add (", "Drop (1)", "std.errors.3 (should, active): gone", "Tighten (1)", "std.errors.2 (must, active): should, now must",
		"Loosen (0)", "Changed (", "gragas upgrade --to 1.0.0 --apply")
	ends(t, "a new release as a document", run(t, dir, env, "plan", "--to", "1.0.0", "--json"), 0,
		`"rule:std.errors.2"`, `"strength"`)
	if read(t, dir, pinPath) != pin || read(t, dir, filepath.Join(".gragas", "lock.json")) != lock {
		t.Error("plan wrote in the project")
	}
	if out := gitIn(t, dir, env, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Errorf("plan left in the project:\n%s", out)
	}

	narrow := maps.Clone(env)
	narrow["COLUMNS"], narrow["GRAGAS_NAMES_FILE"] = "80", ""
	to := []string{"plan", "--to", "1.0.0"}
	goldenShown(t, "plan-to-80", strings.ReplaceAll(scrub(transcript(to, run(t, dir, narrow, to...)), dir), source, "<source>"))

	planned := planRules(t, run(t, dir, env, "plan", "--to", "1.0.0", "--json").stdout)
	ends(t, "upgrade --apply", run(t, dir, env, "upgrade", "--to", "1.0.0", "--apply"), 0, "done")
	differ := sinceRules(t, run(t, dir, env, "check", "--list", "--since", "HEAD", "--json").stdout)
	if len(planned) == 0 || !slices.Equal(planned, differ) {
		t.Errorf("the plan names %q, and after the build %q differ", planned, differ)
	}
	commitAll(t, dir, env)
	pin = read(t, dir, pinPath)

	write(t, dir, pinPath, strings.TrimSuffix(pin, "}\n")+`,"skip":[{"rule":"std.errors.2","reason":"r"}]}`+"\n")
	ends(t, "an edit of the pin", run(t, dir, env, "plan"), 0,
		"Loosen (1)", "std.errors.2 (must, active): now left out")
	planned = planRules(t, run(t, dir, env, "plan", "--json").stdout)
	differ = sinceRules(t, run(t, dir, env, "check", "--list", "--since", "HEAD", "--json").stdout)
	if len(planned) == 0 || !slices.Equal(planned, differ) {
		t.Errorf("the plan of an edit names %q, and %q differ", planned, differ)
	}
}

// planRules are the rules the answer of plan --json names, sorted.
func planRules(t *testing.T, answer string) []string {
	t.Helper()
	var doc struct {
		Data struct {
			Delta struct {
				Changes []struct{ Entity string }
			}
		}
	}
	if err := json.Unmarshal([]byte(answer), &doc); err != nil {
		t.Fatalf("%v\n%s", err, answer)
	}
	var out []string
	for _, c := range doc.Data.Delta.Changes {
		if id, ok := strings.CutPrefix(c.Entity, "rule:"); ok {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// sinceRules are the rules the answer of check --list --since --json names,
// sorted.
func sinceRules(t *testing.T, answer string) []string {
	t.Helper()
	var doc struct {
		Rules []struct{ Rule string }
	}
	if err := json.Unmarshal([]byte(answer), &doc); err != nil {
		t.Fatalf("%v\n%s", err, answer)
	}
	var out []string
	for _, r := range doc.Rules {
		out = append(out, r.Rule)
	}
	slices.Sort(out)
	return out
}

package journeys

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// TestStatusSaysWhatAppliesAndEndsDone: the built binary, run in a project
// that pins a folder of its repository, lists the book's one rule of the
// pin's part with its statement, says the pin names no release and that no
// fetch is recorded, and ends done; under --json it is one document with a
// schema number, the rule under its standing and the release null with why.
// Risk: a status that lists no rule, or a null with no reason.
func TestStatusSaysWhatAppliesAndEndsDone(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	ends(t, "status", run(t, dir, env, "status"), 0,
		"go.errors.1", "Hold the gate task.", "rulebook: example", "release: none: the pin names a folder of the repository",
		"last fetch: none: no fetch is recorded on this machine", "1 rule applies, 0 warnings")

	r := run(t, dir, env, "status", "--json")
	if r.code != 0 {
		t.Fatalf("status --json: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	var doc struct {
		Schema  int `json:"schema"`
		Release struct {
			Value  *string `json:"value"`
			Reason string  `json:"reason"`
		} `json:"release"`
		Standings []struct {
			Rules []struct {
				ID string `json:"id"`
			} `json:"rules"`
		} `json:"standings"`
		Warnings   []any    `json:"warnings"`
		NotChecked []string `json:"not_checked"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("status --json is not one document: %v\n%s", err, r.stdout)
	}
	if doc.Schema != 1 || doc.Release.Value != nil || doc.Release.Reason == "" || doc.Warnings == nil || doc.NotChecked == nil {
		t.Fatalf("status --json: %+v\n%s", doc, r.stdout)
	}
	if len(doc.Standings) != 1 || len(doc.Standings[0].Rules) != 1 || doc.Standings[0].Rules[0].ID != "go.errors.1" {
		t.Fatalf("status --json lists %+v, want go.errors.1 alone\n%s", doc.Standings, r.stdout)
	}
}

// TestStatusOfAReleaseSaysWithdrawnIsNotChecked: over a fetched release,
// status names the release and says the withdrawn list was not checked on
// this machine, and still ends done (until a build reads the list).
// Risk: a status that takes a state file's word that nothing is withdrawn.
func TestStatusOfAReleaseSaysWithdrawnIsNotChecked(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	source := releaseRepo(t, env)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, source, "")
	first := run(t, dir, env, "fetch", "--apply")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	releasePin(t, dir, source, m[1])
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0)
	ends(t, "status", run(t, dir, env, "status"), 0,
		"release: 1.0.0", "withdrawn: not checked on this machine", "go.errors.1")
}

// TestStatusWithNoPinEndsNotReadyOnInit: in a repository with no pin,
// status ends not ready, exit 4, and names gragas init as the line to type.
// Risk: a status that ends failed, or names no cure.
func TestStatusWithNoPinEndsNotReadyOnInit(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := t.TempDir()
	filestest.WriteFile(t, filepath.Join(dir, ".git"), []byte("gitdir: elsewhere\n"))
	ends(t, "status", run(t, dir, env, "status"), 4, "not ready", "gragas init")
}

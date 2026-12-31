package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// TestStatusSaysWhatAppliesAndEndsDone: the built binary, run in a project
// that pins a folder of its repository, counts the book's one rule of the
// pin's part, says that no check has told how many rules hold and which line
// does, that the pin names no release and that no fetch is recorded, and ends
// done; under --json it is one document with a schema number, the rule with
// its statement under its standing, and the counts and the release each left
// out with why.
// Risk: a status that lists no rule, a null with no reason, or a count no
// check has made.
func TestStatusSaysWhatAppliesAndEndsDone(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	ends(t, "status", run(t, dir, env, "status"), 0, neverChecked,
		"rulebook: example", "release: none: the pin names a folder of the repository",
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
				ID        string `json:"id"`
				Statement string `json:"statement"`
				Strength  string `json:"strength"`
			} `json:"rules"`
		} `json:"standings"`
		Holds struct {
			Counts any    `json:"counts"`
			Reason string `json:"reason"`
		} `json:"holds"`
		Warnings   []any    `json:"warnings"`
		NotChecked []string `json:"not_checked"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("status --json is not one document: %v\n%s", err, r.stdout)
	}
	if doc.Schema != 1 || doc.Release.Value != nil || doc.Release.Reason == "" || doc.Warnings == nil || doc.NotChecked == nil {
		t.Fatalf("status --json: %+v\n%s", doc, r.stdout)
	}
	if len(doc.Standings) != 1 || len(doc.Standings[0].Rules) != 1 || doc.Standings[0].Rules[0].ID != "go.errors.1" ||
		doc.Standings[0].Rules[0].Statement != "Hold the gate task." || doc.Standings[0].Rules[0].Strength == "" {
		t.Fatalf("status --json lists %+v, want go.errors.1 alone, with its statement\n%s", doc.Standings, r.stdout)
	}
	if doc.Holds.Counts != nil || doc.Holds.Reason == "" {
		t.Fatalf("status --json counts %+v before any check, want no counts and why\n%s", doc.Holds, r.stdout)
	}
}

// neverChecked is what status says of the rules in a project where no whole
// check has run.
const neverChecked = "How many rules hold is not compared: no gragas check has written it here. Run gragas check."

// releaseProject is a project in a git repository of its own that pins
// release 1.0.0 of a tagged bare repository and has fetched it, so that the
// state file is one git does not track. It answers the project and the source.
func releaseProject(t *testing.T, env map[string]string) (dir, source string) {
	t.Helper()
	source = releaseRepo(t, env)
	dir = projectRepo(t, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	releasePin(t, dir, source)
	lockExample(t, dir)
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0)
	return dir, source
}

// withdrawnAgeAtItsMost lets a state file dated long ago speak for this
// machine, so that a journey's date is fixed and not the day it runs.
func withdrawnAgeAtItsMost(t *testing.T, env map[string]string) {
	t.Helper()
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{"withdrawn-age": "9999d"})
}

// stateFileOf is a project's state file, written as it is given.
func stateFileOf(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, ".gragas", "state.json")
	filestest.WriteFile(t, p, []byte(body))
	return p
}

// stateRead is a state file (format 2) holding the list read at source on day,
// naming releases withdrawn.
func stateRead(source, day string, releases ...string) string {
	list := `"read":` + strconv.Quote(day)
	if len(releases) > 0 {
		list += `,"releases":["` + strings.Join(releases, `","`) + `"]`
	}
	return `{"format":2,"withdrawn":[{` + list + `,"source":` + strconv.Quote(source) + "}]}\n"
}

// withdrawAtSource adds a withdrawn list that names release 1.0.0 to the tip
// of the bare repository source.
func withdrawAtSource(t *testing.T, env map[string]string, source string) {
	t.Helper()
	work := testenv.TempDir(t)
	gitIn(t, work, env, "clone", "-q", source, ".")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	write(t, work, "withdrawn.json", `{"format": 1, "withdrawn": [{"release": "1.0.0", "reason": "`+withdrawReason+`", "date": "2026-11-20"}]}`)
	commitAll(t, work, env)
	gitIn(t, work, env, "push", "-q", "origin", "HEAD")
}

// filesBelow is every file below dir but git's own, by path, with its bytes.
func filesBelow(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range repotest.ListOrNone(t, dir, "") {
		if e.Dir || slices.Contains(strings.Split(path.Dir(e.Path), "/"), ".git") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Join(dir, filepath.FromSlash(e.Path))] = string(b)
	}
	return out
}

// TestStatusOfAReleaseThatAListWithdrawsWarnsAndEndsDone: over a fetched
// release whose state file, fetched recently enough, lists the release as
// withdrawn, status warns, says by which list, ends done, and leaves every
// file as it was: it reads nothing it needs to read again.
// Risk: a withdrawn release listed as clean, a warning that ends the run
// failed, or a write where the list was read nothing new.
func TestStatusOfAReleaseThatAListWithdrawsWarnsAndEndsDone(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	withdrawnAgeAtItsMost(t, env)
	dir, source := releaseProject(t, env)
	stateFileOf(t, dir, stateRead(source, "2026-12-01", "1.0.0"))
	before := filesBelow(t, dir)
	ends(t, "status", run(t, dir, env, "status"), 0,
		"warning: release 1.0.0 is withdrawn, as the list read on 2026-12-01 says", "last fetch: 2026-12-01", "1 warning")
	if after := filesBelow(t, dir); !maps.Equal(before, after) {
		t.Fatalf("status changed the project's files\nbefore %q\nafter  %q", before, after)
	}
}

// TestStatusReadsTheListAgainWhenTheLastFetchIsOldAndWritesOnlyTheStateFile:
// over a fetched release whose source has since withdrawn it, and whose state
// file dates the last fetch long ago, status reads the list at the source,
// warns, ends done, and writes the state file and no other: it keeps the
// release withdrawn and today as the last fetch. A second run finds nothing
// new and leaves it as it is.
// Risk: a stale file taken for the list, a write beside the state file, or a
// write where nothing is new.
func TestStatusReadsTheListAgainWhenTheLastFetchIsOldAndWritesOnlyTheStateFile(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir, source := releaseProject(t, env)
	withdrawAtSource(t, env, source)
	state := stateFileOf(t, dir, stateRead(source, "2020-01-01"))
	before := filesBelow(t, dir)
	ends(t, "status", run(t, dir, env, "status"), 0, "warning: release 1.0.0 is withdrawn, as the list read on ", "1 warning")
	after := filesBelow(t, dir)
	for p, was := range before {
		if p != state && after[p] != was {
			t.Errorf("status changed %s, which is not the state file", p)
		}
	}
	if len(after) != len(before) {
		t.Errorf("status left %d files, there were %d", len(after), len(before))
	}
	written := after[state]
	if strings.Contains(written, "2020-01-01") || !strings.Contains(written, `"releases":["1.0.0"]`) {
		t.Fatalf("the state file = %q; want today as the last fetch and 1.0.0 withdrawn", written)
	}
	ends(t, "a second status", run(t, dir, env, "status"), 0, "warning: release 1.0.0 is withdrawn", "1 warning")
	if again := filesBelow(t, dir)[state]; again != written {
		t.Errorf("a second status wrote the state file %q; want it as it was, %q", again, written)
	}
}

// TestStatusOfAReleaseWhoseSourceIsOutOfReachSaysWithdrawnIsNotChecked: over
// a fetched release whose source is gone and whose last fetch is old, status
// says the withdrawn list was not checked on this machine, warns of nothing,
// and still ends done; under --json it lists the release's rule all the same.
// Risk: a status that takes a state file's word that nothing is withdrawn, or
// ends failed, or lists no rule, for want of the network.
func TestStatusOfAReleaseWhoseSourceIsOutOfReachSaysWithdrawnIsNotChecked(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir, source := releaseProject(t, env)
	stateFileOf(t, dir, stateRead(source, "2020-01-01"))
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	ends(t, "status", run(t, dir, env, "status"), 0,
		"release: 1.0.0", "withdrawn: not checked on this machine", "0 warnings", "1 rule applies", neverChecked)
	ends(t, "status --json", run(t, dir, env, "status", "--json"), 0, "go.errors.1")
}

// TestStatusWithNoPinEndsNotReadyOnInit: in a repository with no pin,
// status ends not ready, exit 4, and names gragas init as the line to type.
// Risk: a status that ends failed, or names no cure.
func TestStatusWithNoPinEndsNotReadyOnInit(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := testenv.TempDir(t)
	filestest.WriteFile(t, filepath.Join(dir, ".git"), []byte("gitdir: elsewhere\n"))
	ends(t, "status", run(t, dir, env, "status"), 4, "not ready", "gragas init")
}

// TestStatusDoesNotTakeTheWordOfAStateFileGitTracks: a state file that git's
// index holds, with a fresh date and an empty list, is not this machine's own,
// so the list is read at the source's tip and the file is left as it was.
// Risk: a status that trusts a file anyone could have committed, and says
// nothing of a withdrawn release.
func TestStatusDoesNotTakeTheWordOfAStateFileGitTracks(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	withdrawnAgeAtItsMost(t, env)
	dir, source := releaseProject(t, env)
	withdrawAtSource(t, env, source)
	body := stateRead(source, "2026-12-01")
	state := stateFileOf(t, dir, body)
	gitIn(t, dir, env, "add", ".gragas/state.json")
	ends(t, "status", run(t, dir, env, "status"), 0, "warning: release 1.0.0 is withdrawn", "1 warning")
	if got := filesBelow(t, dir)[state]; got != body {
		t.Errorf("status wrote a state file git tracks: %q, want %q", got, body)
	}
}

// TestStatusOfAListThatTakesAWithdrawalBackIsNotCheckedAndWritesNothing: a
// list at the source that drops a release the state file keeps is refused:
// status says the list was not checked, warns of nothing, and leaves the file.
// Risk: a status that records a list that un-withdraws a release.
func TestStatusOfAListThatTakesAWithdrawalBackIsNotCheckedAndWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir, source := releaseProject(t, env)
	withdrawAtSource(t, env, source)
	body := stateRead(source, "2020-01-01", "0.9.0")
	state := stateFileOf(t, dir, body)
	r := run(t, dir, env, "status")
	ends(t, "status", r, 0, "withdrawn: not checked on this machine", "refused", "0 warnings")
	if strings.Contains(r.stdout, "is withdrawn") {
		t.Errorf("status warned of a withdrawal from a refused list\n%s", r.stdout)
	}
	if got := filesBelow(t, dir)[state]; got != body {
		t.Errorf("status wrote after a refused list: %q, want %q", got, body)
	}
}

// TestStatusGivesNoCountForAHoldsFileWithNoLeftOut: the built binary reads a
// holds file as a contract before 3.2 wrote it, which says nothing of the
// rules left out, and says it cannot be read; the same file with left_out is
// read, and set aside for its release.
// Risk: a file that does not say what is left out gives a count, as if none
// were.
func TestStatusGivesNoCountForAHoldsFileWithNoLeftOut(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	const record = `{"contract":"3.1","format":3,"holds":{"held":1,"half":0,"reader":0,"open":[]},"lock_digest":"",` +
		`"made_over":[],"own_unexplained":null,"pin":{"rulebook":"other","version":"1.0.0"},"suppressed":null,` +
		`"unjudged":[],"waivers":[]}` + "\n"
	for body, want := range map[string]string{
		record: "not compared: it cannot be read",
		strings.Replace(record, `"made_over"`, `"left_out":[],"made_over"`, 1): "not compared: it was made over another release than the pin names",
	} {
		if err := os.WriteFile(filepath.Join(dir, ".gragas", "holds.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		ends(t, "status", run(t, dir, env, "status"), 0, "How many rules hold is "+want+".")
	}
}

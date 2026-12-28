package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// approvalRun runs the binary in dir at 200 columns, so a digest is on one line,
// and answers the transcript of it scrubbed of the folder.
func approvalRun(t *testing.T, dir string, env map[string]string, args ...string) (result, string) {
	t.Helper()
	e := map[string]string{"COLUMNS": "200"}
	maps.Copy(e, env)
	r := run(t, dir, e, args...)
	return r, scrub(transcript(args, r), dir)
}

// onePlugin is a rulebook that holds one locked plugin, lint-a at 1.0.0, and
// the state folders of a machine that approved nothing.
func onePlugin(t *testing.T) (dir string, env map[string]string, d string) {
	t.Helper()
	dir, ds := pluginRulebook(t, lockRow{name: "lint-a", version: "1.0.0", source: "../lint-a"})
	env, _ = folders(t)
	return dir, env, ds["lint-a@1.0.0"]
}

// TestPluginApproveShowsWhatItCoversAndWritesOnlyWithApply: the dry run shows
// the name and version, the digest, the tool and its range, every grant, the
// preset path, resolve_from and the install words, and ends on the line to
// type; --json is one document on stdout; --apply with the digest shown
// records it and a second dry run says it is recorded. Each is held by a
// golden. Risk: a screen that hides a grant, or a dry run that records.
func TestPluginApproveShowsWhatItCoversAndWritesOnlyWithApply(t *testing.T) {
	t.Parallel()
	dir, env, d := onePlugin(t)
	steps := []struct {
		name string
		args []string
		code int
	}{
		{"json-plugin-approve-dry-run", []string{"plugin", "approve", "lint-a", "--json"}, 0},
		{"plugin-list-before-the-yes", []string{"plugin", "list"}, 0},
		{"plugin-approve-apply", []string{"plugin", "approve", "lint-a@1.0.0", "--digest", d, "--apply"}, 0},
		{"plugin-list-after-the-yes", []string{"plugin", "list"}, 0},
		{"json-plugin-approve-apply", []string{"plugin", "approve", "lint-a", "--digest", d, "--apply", "--json"}, 0},
		{"json-plugin-list-after-the-yes", []string{"plugin", "list", "--json"}, 0},
	}
	for _, s := range steps {
		r, tr := approvalRun(t, dir, env, s.args...)
		if r.code != s.code {
			t.Fatalf("%s: exit %d, want %d\n%s", s.name, r.code, s.code, tr)
		}
		uitest.Golden(t, s.name, strings.ReplaceAll(tr, d, "<digest>"))
	}
}

// lockLine is the line a plan of the lock's approval ends on, with its digest.
var lockLine = regexp.MustCompile(`gragas plugin approve --from-lock --digest (sha256:[0-9a-f]{64}) --apply`)

// lockDigest reads that digest where it stands, after its label or its flag,
// on the same line or the next.
var lockDigest = regexp.MustCompile(`digest (sha256:[0-9a-f]{64})`)

// TestPluginApproveFromLockCoversTheLockAndWritesOnlyWithApply: --from-lock
// takes the place of a name, the dry run shows each plugin the lock names,
// records nothing and ends on the line with the one digest over them, and
// --apply with that digest records every one, so a list after it says yes.
// Each is held by a golden. Risk: a lock-wide approval that
// records on a dry run, or one that leaves a plugin of the lock unapproved.
func TestPluginApproveFromLockCoversTheLockAndWritesOnlyWithApply(t *testing.T) {
	t.Parallel()
	dir, env, d := onePlugin(t)
	const wanted = "ROWS"
	var rows string
	steps := []struct {
		name string
		args []string
	}{
		{"plugin-approve-from-lock-dry-run", []string{"plugin", "approve", "--from-lock"}},
		{"plugin-list-after-the-dry-run-from-lock", []string{"plugin", "list"}},
		{"plugin-approve-from-lock-apply", []string{"plugin", "approve", "--from-lock", "--digest", wanted, "--apply"}},
		{"plugin-list-after-the-yes-from-lock", []string{"plugin", "list"}},
	}
	for _, s := range steps {
		if i := slices.Index(s.args, wanted); i >= 0 {
			s.args[i] = rows
		}
		r, tr := approvalRun(t, dir, env, s.args...)
		if r.code != 0 {
			t.Fatalf("%s: exit %d, want 0\n%s", s.name, r.code, tr)
		}
		if rows == "" {
			// the screen breaks the line at its width, so its words are joined
			found := lockLine.FindStringSubmatch(strings.Join(strings.Fields(tr), " "))
			if found == nil {
				t.Fatalf("%s: no line with the digest of the lock's plugins\n%s", s.name, tr)
			}
			rows = found[1]
		}
		uitest.Golden(t, s.name, strings.NewReplacer(d, "<digest>", rows, "<rows>").Replace(tr))
	}
}

// TestPluginApproveOfAReleaseThatIsNotHereRecordsNothing: --from, --version and
// --content-hash name a release, which is read from the releases cache and never
// fetched, so one that is not there ends not ready with what to type, held by a
// golden. Risk: an approval that goes to the network, or one of a release nobody
// was shown.
func TestPluginApproveOfAReleaseThatIsNotHereRecordsNothing(t *testing.T) {
	t.Parallel()
	dir, env, _ := onePlugin(t)
	// the releases cache is read through git: a run with none ends on that
	env["GRAGAS_CONFIG"], _ = settingsFile(t, "version: 1\nprograms:\n  git: "+strconv.Quote(journeyGit(t))+"\n")
	r, tr := approvalRun(t, dir, env, "plugin", "approve", "--from", "https://example.test/demo.git", "--version", "1.0.0",
		"--content-hash", "t2:"+strings.Repeat("0", 64))
	if r.code != 4 {
		t.Fatalf("exit %d, want 4\n%s", r.code, tr)
	}
	uitest.Golden(t, "plugin-approve-from-a-release-not-here", tr)
}

// TestPluginApproveOfOneVersionLeavesTheNextUnapproved: a new version of an
// approved plugin is unapproved until it is approved itself, a bare name that
// two versions hold is refused with the versions named, and a bundle changed
// since it was locked, its grants alone or its module alone, is listed with a
// note, never shown for a yes. Risk: an approval that carries to bytes it did
// not show.
func TestPluginApproveOfOneVersionLeavesTheNextUnapproved(t *testing.T) {
	t.Parallel()
	dir, ds := pluginRulebook(t,
		lockRow{name: "lint-a", version: "1.0.0", source: "../lint-a"},
		lockRow{name: "lint-a", version: "1.1.0", source: "../lint-a"},
		lockRow{name: "lint-b", version: "1.0.0", source: "../lint-b"},
		lockRow{name: "lint-c", version: "1.0.0", source: "../lint-c"})
	env, _ := folders(t)
	d := ds["lint-a@1.0.0"]
	// lint-b's grants change and its module does not; lint-c's module changes.
	b := filepath.Join(dir, "plugins", "lint-b", "1.0.0", "plugin.json")
	body, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, b, []byte(strings.Replace(string(body), `"warning": true`, `"warning": false`, 1)))
	filestest.WriteFile(t, filepath.Join(dir, "plugins", "lint-c", "1.0.0", "plugin.wasm"), []byte("another module"))
	steps := []struct {
		name string
		args []string
		fail bool
	}{
		{"plugin-approve-one-version", []string{"plugin", "approve", "lint-a@1.0.0", "--digest", d, "--apply"}, false},
		{"plugin-list-a-new-version-is-unapproved", []string{"plugin", "list"}, false},
		{"json-plugin-list-a-new-version-is-unapproved", []string{"plugin", "list", "--json"}, false},
	}
	for _, s := range steps {
		r, tr := approvalRun(t, dir, env, s.args...)
		if (r.code != 0) != s.fail {
			t.Fatalf("%s: exit %d, want failing %v\n%s", s.name, r.code, s.fail, tr)
		}
		for k, v := range ds {
			tr = strings.ReplaceAll(tr, v, "<"+k+">")
		}
		uitest.Golden(t, s.name, tr)
	}
}

// TestPluginListInAFolderWithNoLockAndInAClone: a rulebook with no plugin lock
// lists none and ends done, and a plugin a clone carries, locked and not
// approved on this machine, is listed no, as is any other. Risk: a clone's
// plugin that reads as approved, or an absent lock read as an error. The
// clone's golden equals plugin-list-before-the-yes.golden on purpose: both are
// a machine with no approval record at all, and a clone is exactly that, so
// the two pin that one screen from two stories, not a duplicate by accident.
func TestPluginListInAFolderWithNoLockAndInAClone(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	bare := rulebookFrom(t, fixtureCopy(t, "base"))
	clone, _, d := onePlugin(t)
	for _, s := range []struct {
		name, dir string
		args      []string
	}{
		{"plugin-list-none", bare, []string{"plugin", "list"}},
		{"json-plugin-list-none", bare, []string{"plugin", "list", "--json"}},
		{"plugin-list-a-clone", clone, []string{"plugin", "list"}},
	} {
		r, tr := approvalRun(t, s.dir, env, s.args...)
		if r.code != 0 {
			t.Fatalf("%s: exit %d\n%s", s.name, r.code, tr)
		}
		uitest.Golden(t, s.name, strings.ReplaceAll(tr, d, "<digest>"))
	}
}

// TestPluginListOfOneFieldPrintsTheDigestAtAnyWidth: the digest of one locked
// plugin is one line on stdout and nothing else, the same at a narrow and a
// wide terminal, and a name the lock does not hold ends refused with no digest
// printed. Risk: a release script that reads a digest a narrow terminal cut.
func TestPluginListOfOneFieldPrintsTheDigestAtAnyWidth(t *testing.T) {
	t.Parallel()
	dir, env, d := onePlugin(t)
	args := []string{"plugin", "list", "lint-a", "--field", "digest"}
	for _, width := range []string{"20", "200"} {
		e := map[string]string{"COLUMNS": width}
		maps.Copy(e, env)
		r := run(t, dir, e, args...)
		if r.code != 0 || r.stdout != d+"\n" || r.stderr != "" {
			t.Fatalf("at %s columns: exit %d, stdout %q, want the digest alone\n%s", width, r.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, "plugin-list-field-digest", strings.ReplaceAll(scrub(transcript(args, r), dir), d, "<digest>"))
	}
	r, tr := approvalRun(t, dir, env, "plugin", "list", "gamma", "--field", "digest")
	if r.code == 0 || strings.Contains(r.stdout, "sha256:") {
		t.Fatalf("a name the lock does not hold: exit %d, stdout %q, want a refusal and no digest\n%s", r.code, r.stdout, tr)
	}
}

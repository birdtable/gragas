package journeys

import (
	"maps"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"
)

// Each journey says what it exercises and the risk a cheaper test cannot
// see (tests.journeys.1, tests.journeys.4): the in-process tests never run
// the shipped binary, its flags, its environment or its exit status.

// TestEveryExitCodeIsTheOneTheTableNames: go-run/exit's codes, each reached
// the way a person reaches it. Risk: a code that drifts breaks every script
// that branches on it, and only the process's real status shows it.
func TestEveryExitCodeIsTheOneTheTableNames(t *testing.T) {
	t.Parallel()
	// The format 3 book check passes in, with the base its gate holds the
	// history to.
	repo, gate := gateRepo(t)
	unknownKey, _ := settingsFile(t, `{"version": 1, "colr": "never"}`)
	newer, _ := settingsFile(t, `{"version": 2}`)
	// The settings file's reader refuses each of these two before a byte is
	// parsed: one larger than the most it reads (host/trust's MaxOwned,
	// 1 MiB), and one every other account may write. That one is made so by
	// go-files' trusttest.Loosen when its row starts, and is put back when the
	// row ends: a mode bit on Unix, an access list entry on Windows. A volume
	// that keeps no access list skips that row alone.
	tooLarge, _ := settingsFile(t, `{"version": 1}`+strings.Repeat(" ", 1<<20))
	shared, _ := settingsFile(t, `{"version": 1}`)
	plants := map[string]func(t *testing.T){
		"a settings file others may write": func(t *testing.T) {
			t.Helper()
			trusttest.Loosen(t, shared, trusttest.OthersWrite)
		},
	}
	// Several rows end on exit 5, so a planted row also names its reason, in
	// go-files' words: "can be written by" a mode bit, or an access list
	// entry that "lets" an account "change it". The output is read with its
	// lines joined, since a refusal wraps at the terminal's width.
	reasons := map[string]*regexp.Regexp{
		"a settings file others may write": regexp.MustCompile(`can be written by|lets \S+ change it`),
	}
	twice, _ := settingsFile(t, `{"version": 1, "colour": "never", "colour": "always"}`)
	good, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}})) // the release is read through git, so the file names it
	tests := []struct {
		name string
		dir  string
		env  map[string]string
		args []string
		code int
		// usage is a command line that was not understood: stdout stays empty.
		usage bool
	}{
		{"check passes", repo, nil, []string{"check"}, 0, false},
		{"init in a rulebook is not ready", repo, nil, []string{"init"}, 4, false},
		{"a mistyped command", repo, nil, []string{"chek"}, 2, true},
		{"a mistyped flag", repo, nil, []string{"cache", "clear", "--aply"}, 2, true},
		{"an argument nobody takes", repo, nil, []string{"check", "extra", "more"}, 2, true},
		{"neither a rulebook nor a pin", testenv.TempDir(t), nil, []string{"check"}, 5, false},
		{"a settings file with an unknown key", repo, map[string]string{"GRAGAS_CONFIG": unknownKey}, []string{"check"}, 5, false},
		{"a settings file larger than gragas reads", repo, map[string]string{"GRAGAS_CONFIG": tooLarge}, []string{"check"}, 5, false},
		{"a settings file others may write", repo, map[string]string{"GRAGAS_CONFIG": shared}, []string{"check"}, 5, false},
		{"a settings file newer than this gragas", repo, map[string]string{"GRAGAS_CONFIG": newer}, []string{"check"}, 4, false},
		{"GRAGAS_CONFIG naming no file", repo, map[string]string{"GRAGAS_CONFIG": filepath.Join(testenv.TempDir(t), "none.json")}, []string{"check"}, 4, false},
		{"a settings file with a key written twice", repo, map[string]string{"GRAGAS_CONFIG": twice}, []string{"check"}, 5, false},
		{"--config naming a bad file", repo, nil, []string{"check", "--config", unknownKey}, 5, false},
		{"--config over a bad GRAGAS_CONFIG", repo, map[string]string{"GRAGAS_CONFIG": unknownKey}, []string{"check", "--config", good}, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if plant, ok := plants[tc.name]; ok {
				plant(t)
			}
			env := map[string]string{}
			if tc.dir == repo {
				maps.Copy(env, gate)
			}
			maps.Copy(env, tc.env)
			r := run(t, tc.dir, env, tc.args...)
			if r.code != tc.code {
				t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", r.code, tc.code, r.stdout, r.stderr)
			}
			if want, ok := reasons[tc.name]; ok && !want.MatchString(strings.Join(strings.Fields(r.stdout+r.stderr), " ")) {
				t.Errorf("the refusal does not say %q\nstdout:\n%s\nstderr:\n%s", want, r.stdout, r.stderr)
			}
			if tc.usage && r.stdout != "" {
				t.Errorf("a usage error printed on stdout:\n%s", r.stdout)
			}
		})
	}
}

// TestARunThatFindsTheLockHeldIsBusy: exit 3, refused by name. Risk: two
// writing runs in one root at once would interleave their writes.
func TestARunThatFindsTheLockHeldIsBusy(t *testing.T) {
	t.Parallel()
	repo := testenv.TempDir(t)
	// A first run in the folder leaves the run lock of its root in the state
	// folder, released: the file stays and its note goes. The test holds that
	// file, so it names no lock file of its own and reads none of gragas's
	// naming. The state folder is keyed by the test's name, so each run of
	// go test -count shares it, and a lock an earlier one left is there
	// before the first run: the run's own is the one it adds.
	runLocks := func() map[string]bool {
		t.Helper()
		found, err := filepath.Glob(filepath.Join(stateDir(t), "*.run.lock"))
		if err != nil {
			t.Fatal(err)
		}
		set := map[string]bool{}
		for _, f := range found {
			set[f] = true
		}
		return set
	}
	before := runLocks()
	if r := run(t, repo, nil, "cache", "clear", "--apply"); r.code != 0 {
		t.Fatalf("the first run: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	var added []string
	for f := range runLocks() {
		if !before[f] {
			added = append(added, f)
		}
	}
	if len(added) != 1 {
		t.Fatalf("the first run added run locks %q, want the one of its root", added)
	}
	// The holder writes its note, as gragas does, beside the lock.
	held := added[0]
	l, err := lock.Take(held, held+".holder")
	if err == nil {
		err = l.Note(nil)
	}
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}
	defer func() { _ = l.Release() }()
	r := run(t, repo, nil, "cache", "clear", "--apply")
	if r.code != 3 || !strings.Contains(r.stdout, "another gragas run is writing") {
		t.Fatalf("exit %d, want 3 with the refusal\n%s%s", r.code, r.stdout, r.stderr)
	}
}

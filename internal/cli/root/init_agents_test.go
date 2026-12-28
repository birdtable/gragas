package root

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

const (
	agentLockPath    = ".gragas/lock.json"
	agentHistoryPath = ".gragas/history.jsonl"
)

// optedIn is a pinned project whose lock holds the harness helper and the files
// gragas wrote through it, and no plugin is installed: RULES.md as written,
// go.md edited since, gone.md no longer there, dir.md a folder now, and
// notes.md a person's.
func optedIn(t *testing.T, args ...string) *journalProcess {
	t.Helper()
	j, hash := releasedInit(t, nil, args...)
	sum := func(text string) string { return digest.Prefixed([]byte(text)) }
	// written is one entry of the lock's list, which is in path order
	written := func(p, text string) string {
		return `{"digest":"` + sum(text) + `","path":"` + p + `","plugin":"helper"}`
	}
	lock := `{"commit":"","files":[],"fingerprint":"` + hash + `","format":4,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"package":"","plugins":[{"digest":"` + sum("bundle") +
		`","name":"helper","version":"1.0.0"}],"release":"demo","tools":[],"version":"1.0.0","written":[` +
		strings.Join([]string{
			written(".helper/RULES.md", "index\n"), written(".helper/dir.md", "a folder\n"),
			written(".helper/go.md", "go\n"), written(".helper/gone.md", "gone\n"),
		}, ",") + "]}\n"
	j.sc.out.Seed(".", map[string]string{
		pinPath: `{"format":1,"rulebook":"demo","source":"` + lineFrom +
			`","tags":["part:base"],"version":"1.0.0"}` + "\n",
		agentLockPath:      lock,
		".helper/RULES.md": "index\n", ".helper/go.md": "mine now\n",
		".helper/dir.md/kept": "x\n", ".helper/notes.md": "a person's\n",
	})
	// no plugin is installed
	j.sc.out.SeedBundles(string(j.root), map[model.PluginRef]model.PluginBundle{})
	return j
}

// TestInitTakesAHarnessOutFromTheLockAlone: with no plugin installed, the yes
// removes the files the lock lists for the harness that are as gragas wrote
// them, leaves an edited one, what is no plain file and what the lock does not list, takes the
// entry out of the lock, leaves the pin byte for byte and appends one history
// line.
// Risk: a harness that cannot be left once its plugin is gone, or a person's
// file removed without a word.
func TestInitTakesAHarnessOutFromTheLockAlone(t *testing.T) {
	t.Parallel()
	j := optedIn(t, "--no-agents", "helper", "--apply", "--confirm", "helper")
	pin := j.file(pinPath)
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, want done\n%s", code, j.told()+sayOf(j))
	}
	if j.has(".helper/RULES.md") {
		t.Error(".helper/RULES.md is still there")
	}
	for _, p := range []string{".helper/go.md", ".helper/dir.md/kept", ".helper/notes.md"} {
		if !j.has(p) {
			t.Errorf("%s was removed", p)
		}
	}
	var lock model.LockRecord
	err := json.Unmarshal([]byte(j.file(agentLockPath)), &lock)
	if err != nil || len(lock.Plugins) > 0 || len(lock.Written) > 0 {
		t.Errorf("the lock is %+v, %v; want no plugin and no file written", lock, err)
	}
	if j.file(pinPath) != pin {
		t.Error("the pin changed")
	}
	if n := strings.Count(j.file(agentHistoryPath), "\n"); n != 1 {
		t.Errorf("%d history lines, want 1", n)
	}
}

// TestInitNamesAnEditedFileBeforeTheYes: the plan of an opt-out names the
// edited file and what is left, writes nothing, and ends on the line that
// applies it, with the name in it.
func TestInitNamesAnEditedFileBeforeTheYes(t *testing.T) {
	t.Parallel()
	j := optedIn(t, "--no-agents", "helper")
	lock := j.file(agentLockPath)
	if code := j.run(); code != exit.Declined || j.file(agentLockPath) != lock || !j.has(".helper/RULES.md") {
		t.Fatalf("exit %d, want the plan declined and nothing written\n%s", code, j.told())
	}
	said := j.told() + sayOf(j)
	for _, want := range []string{
		".helper/go.md, edited since gragas wrote it: it is left as it is", ".helper/dir.md is a folder",
		"it is no longer in gragas's list and is yours to keep or delete",
		"remove .helper/RULES.md, which the plugin helper is not here to confirm",
		"gragas init --kind project --no-agents helper --apply --confirm helper",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the run does not say %q\n%s", want, said)
		}
	}
}

// TestInitAsksTheHarnessNameAgain: a yes with no --confirm, or one that names
// another, and a harness the lock does not hold, each write nothing.
func TestInitAsksTheHarnessNameAgain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args []string
		code int
		says string
	}{
		"no name":         {[]string{"--no-agents", "helper", "--apply"}, exit.Declined, "--confirm did not name"},
		"another name":    {[]string{"--no-agents", "helper", "--apply", "--confirm", "other"}, exit.Declined, "--confirm named other"},
		"not in the lock": {[]string{"--no-agents", "other", "--apply", "--confirm", "other"}, exit.Refused, "the lock holds helper"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := optedIn(t, tc.args...)
			lock := j.file(agentLockPath)
			code := j.run()
			if said := j.told() + sayOf(j); code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exit %d, want %d and %q said\n%s", code, tc.code, tc.says, said)
			}
			if j.file(agentLockPath) != lock || !j.has(".helper/RULES.md") || j.has(agentHistoryPath) {
				t.Error("a run that ended without a yes wrote into the project")
			}
		})
	}
}

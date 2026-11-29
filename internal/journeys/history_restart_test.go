package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// notTheBooks writes files into the folder of the book at dir, the
// repository's root, that are none of the book's: one git ignores, which a
// commit never holds, and one it does not track yet.
func notTheBooks(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "rulebook.yaml")); err != nil {
		t.Fatalf("the book is not at the repository's root: %v", err)
	}
	exclude := filepath.Join(dir, ".git", "info", "exclude")
	ignored, err := os.ReadFile(exclude)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		exclude:                         string(ignored) + "local.txt\n",
		filepath.Join(dir, "local.txt"): "a person's own file, which git ignores\n",
		filepath.Join(dir, "notes.md"):  "a note git does not track yet\n",
	} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// restartArgs is gragas history restart with its reason and a new decision.
func restartArgs(more ...string) []string {
	return append([]string{"history", "restart", "--reason", "the book goes public",
		"--decision-slug", "go-public", "--decision-title", "Go public", "--decision-text", "The history begins again at one line."}, more...)
}

// historyLines are the lines of dir's history.jsonl, each decoded.
func historyLines(t *testing.T, dir string) (string, []map[string]any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a line of history.jsonl is not JSON: %v\n%s", err, line)
		}
		out = append(out, m)
	}
	return string(b), out
}

// TestARestartedHistoryGoesPublicAndABranchMadeBeforeItIsRefused (gragas#2603):
// a book with a history of its own restarts, through the built binary over a
// real repository. The restarted history.jsonl is one restart line that holds
// no word of the old lines: the names gate, given a list of the old lines'
// plans, finds them before the restart and nothing after it, and the file
// holds nothing public text refuses (a home path, a session link, a tracker
// reference). guard staged allows the staged restart, though the book's
// folder holds a file git ignores and one it did not track, validate and
// check end done over it, a second restart changes nothing, and a branch made
// before the restart is the one check finding that says to make it again.
// Risk: a public history that still carries the private one, a restart that
// digests files that are none of the book's and is refused at its own commit,
// or a branch made before the restart merged back over it.
func TestARestartedHistoryGoesPublicAndABranchMadeBeforeItIsRefused(t *testing.T) {
	t.Parallel()
	dir, env := gateRepo(t)
	promoteApplied(t, dir, env, "go.errors.2")
	commitAll(t, dir, env)
	// the base ref holds the history the restart replaces, as main would
	gitIn(t, dir, env, "branch", "--force", gateBase)
	oldText, old := historyLines(t, dir)
	if len(old) < 1 {
		t.Fatalf("the history before the restart has %d lines:\n%s", len(old), oldText)
	}

	// the names list is the old lines' plans, words only the old history holds:
	// a prefix of each, since a line of 64 hex digits is a hashed name
	var plans []string
	for _, l := range old {
		p, _ := l["plan"].(string)
		_, hex, _ := strings.Cut(p, ":")
		if len(hex) < 24 {
			t.Fatalf("an old line has no plan: %v", l)
		}
		plans = append(plans, hex[:24])
	}
	names := filepath.Join(filestest.Private(t), "names")
	if err := os.WriteFile(names, []byte(strings.Join(plans, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{"GRAGAS_NAMES_FILE": names}
	withNames := func() map[string]string {
		e := map[string]string{}
		maps.Copy(e, env)
		maps.Copy(e, listed)
		return e
	}
	if r := gateCheck(t, dir, withNames()); r.code != 1 || !strings.Contains(flat(r.stdout), "history.jsonl") {
		t.Fatalf("the control: check with the old plans listed exits %d, want a names finding in history.jsonl (1)\n%s%s", r.code, r.stdout, r.stderr)
	}

	notTheBooks(t, dir)
	if r := run(t, dir, env, restartArgs("--apply")...); r.code != 0 {
		t.Fatalf("history restart: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	nowText, now := historyLines(t, dir)
	if len(now) != 1 || now[0]["kind"] != "restart" || now[0]["number"] != float64(1) || now[0]["reason"] != "the book goes public" {
		t.Fatalf("the history after the restart:\n%s", nowText)
	}
	for _, p := range plans {
		if strings.Contains(nowText, p) {
			t.Errorf("the restarted history holds the old plan %s:\n%s", p, nowText)
		}
	}
	if strings.Contains(nowText, "rule:go.errors") {
		t.Errorf("the restarted history names an entity of the old lines:\n%s", nowText)
	}
	// the public-text rules, over the one file the restart wrote
	for what, re := range map[string]*regexp.Regexp{
		"a home path":         regexp.MustCompile(regexp.QuoteMeta(env[homeKey])),
		"a session link":      regexp.MustCompile(`claude\.ai/code|session_[0-9A-Za-z]`),
		"a tracker reference": regexp.MustCompile(`[A-Za-z0-9_.-]+#[0-9]+`),
	} {
		if m := re.FindString(nowText); m != "" {
			t.Errorf("the restarted history holds %s, %q:\n%s", what, m, nowText)
		}
	}

	gitIn(t, dir, env, "add", "-A")
	if r := staged(t, dir, env); r.code != 0 {
		t.Fatalf("guard staged over the restart: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	commitAll(t, dir, env)
	if r := run(t, dir, env, "validate"); r.code != 0 {
		t.Fatalf("validate after the restart: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := gateCheck(t, dir, withNames()); r.code != 0 {
		t.Fatalf("check after the restart, the old plans listed: exit %d, want done (0)\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "history", "restart", "--reason", "the book goes public", "--decision", "go-public", "--apply"); r.code != 0 {
		t.Fatalf("a second restart: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if again, _ := historyLines(t, dir); again != nowText {
		t.Errorf("a second restart changed the history:\n%s\nwant\n%s", again, nowText)
	}

	// a branch made before the restart, with a change of its own
	gitIn(t, dir, env, "branch", "public")
	gitIn(t, dir, env, "switch", "--quiet", "--create", "late", gateBase)
	promoteApplied(t, dir, env, "go.errors.1")
	commitAll(t, dir, env)
	late := withNames()
	late["GRAGAS_BASE_REF"], late["GRAGAS_NAMES_FILE"] = "public", ""
	r := gateCheck(t, dir, late)
	if r.code != 1 {
		t.Fatalf("a branch made before the restart: exit %d, want findings (1)\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"branch made before a restart", "git switch --create <branch>-2 public", "gragas rule promote go.errors.1"} {
		if !strings.Contains(flat(r.stdout), flat(w)) {
			t.Errorf("the finding does not name %q:\n%s%s", w, r.stdout, r.stderr)
		}
	}
	if strings.Contains(flat(r.stdout), "history rewritten") {
		t.Errorf("the branch's old lines are listed as rewritten as well:\n%s", r.stdout)
	}
}

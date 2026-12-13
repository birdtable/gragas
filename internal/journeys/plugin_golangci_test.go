package journeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// golangciBundle is the installed golangci-lint bundle of the version the repository
// carries: the folder plugin add is given, below plugins/ of this tree.
func golangciBundle(version string) string {
	return filepath.Join(moduleRoot(), "plugins", "golangci-lint", version)
}

// toolsPin is the digest tools.yaml pins for name@version, read from the line
// as a person reads it.
func toolsPin(t *testing.T, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleRoot(), "tools.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(key) + `: \{.*digest: "(sha256:[0-9a-f]{64})"\}`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatalf("tools.yaml pins no %s", key)
	}
	return m[1]
}

// contract1Held says whether gate/exemptions.yaml holds the row
// plugin-contract-2-pins for its path and exit, read from the
// text, since a journey imports none of gragas (tests.journeys.2). While it
// stands, tools.yaml pins plugins of contract 1, which this gragas refuses,
// so a journey over a real plugin asserts that refusal in place of its run;
// the change that re-pins the plugins to their contract 2 tags removes the
// row, and each runs in full. The row's expiry is the gate's and the held
// members', which go red once it lapses.
func contract1Held(t *testing.T) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleRoot(), "gate", "exemptions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(string(b), "\n  - id: ")[1:] {
		if !strings.HasPrefix(row, "plugin-contract-2-pins\n") || !strings.Contains(row, "\n    path: cmd/gragas-dev/\n") || !strings.Contains(row, "\n    exit: tools.yaml\n") {
			continue
		}
		return true
	}
	return false
}

// refusedAsContract1 asserts that plugin add of the real bundle of key ends
// in exit 1, refused as a plugin of contract 1, and adds nothing.
func refusedAsContract1(t *testing.T, dir string, env map[string]string, key, bundle string) {
	t.Helper()
	name, version, _ := strings.Cut(key, "@")
	r := run(t, dir, env, "plugin", "add", bundle, "--apply")
	said := strings.Join(strings.Fields(r.stdout), " ")
	want := "manifest.json of " + name + " " + version + " is of contract 1, and this gragas reads contract 3"
	if r.code != 1 || !strings.Contains(said, want) {
		t.Errorf("plugin add %s while plugin-contract-2-pins stands: exit %d, want 1 saying %q\n%s%s", key, r.code, want, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "plugins", name, version)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("plugin add %s refused, yet its folder is there: %v", key, err)
	}
}

// TestInstallingTheRealGolangciLintPluginAddsLocksApprovesAndListsIt: the
// install commands the final run gives, run on the bundle this tree carries: plugin add
// (dry run, then --apply) writes the folder and a lock row whose digest is the
// one tools.yaml pins; plugin list says it is not approved; plugin approve
// with that digest records it; plugin list says it is. Each screen is a
// golden. Risk: a bundle that locks to another digest than its pin, or an
// add that approves.
func TestInstallingTheRealGolangciLintPluginAddsLocksApprovesAndListsIt(t *testing.T) {
	t.Parallel()
	const key = "golangci-lint@1.0.2"
	pin := toolsPin(t, key)
	dir := longName(t, rulebookFrom(t, fixtureCopy(t, "base")))
	env := ruleEnv(t)
	if contract1Held(t) {
		refusedAsContract1(t, dir, env, key, golangciBundle("1.0.2"))
		return
	}
	// The bundle is added from a copy below a test folder, as the other add
	// journeys' bundles are: the closing hint breaks the path by its length,
	// so a path that is long on every system breaks the same way everywhere.
	bundle := filepath.Join(longName(t, t.TempDir()), "golangci-lint", "1.0.2")
	copyTree(t, golangciBundle("1.0.2"), bundle)
	for _, s := range []struct {
		name string
		args []string
		code int
	}{
		{"plugin-add-golangci-dry-run", []string{"plugin", "add", filepath.ToSlash(bundle)}, 6},
		{"plugin-add-golangci-apply", []string{"plugin", "add", filepath.ToSlash(bundle), "--apply"}, 0},
		{"plugin-list-golangci-before-the-yes", []string{"plugin", "list"}, 0},
		{"plugin-approve-golangci-apply", []string{"plugin", "approve", key, "--digest", pin, "--apply"}, 0},
		{"plugin-list-golangci-after-the-yes", []string{"plugin", "list"}, 0},
	} {
		r, tr := approvalRun(t, dir, env, s.args...)
		if r.code != s.code {
			t.Fatalf("%s: exit %d, want %d\n%s", s.name, r.code, s.code, tr)
		}
		tr = addScrub(tr, dir, filepath.Dir(filepath.Dir(bundle)))
		tr = strings.ReplaceAll(tr, pin, "<pin>")
		uitest.Golden(t, s.name, tr)
	}
	body, err := os.ReadFile(filepath.Join(dir, "plugins", "lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\"digest\": \""+pin+"\"") {
		t.Errorf("the lock does not hold the pin %s:\n%s", pin, body)
	}
	for _, p := range []string{"manifest.json", "plugin.wasm", "testdata/recordings/2.15.0/0-0.stdout"} {
		if _, err := os.Stat(filepath.Join(dir, "plugins", "golangci-lint", "1.0.2", filepath.FromSlash(p))); err != nil {
			t.Errorf("the add left no %s: %v", p, err)
		}
	}
}

// TestTheLocksDigestOfEachInstalledPluginIsTheToolsFilesPin: for every
// plugin the lock holds, plugin list --json gives the digest the lock holds
// and tools.yaml pins. Risk: a lock or a pin edited alone.
func TestTheLocksDigestOfEachInstalledPluginIsTheToolsFilesPin(t *testing.T) {
	t.Parallel()
	dir := rulebookFrom(t, fixtureCopy(t, "base"))
	copyTree(t, filepath.Join(moduleRoot(), "plugins"), filepath.Join(dir, "plugins"))
	env, _ := folders(t)
	r := run(t, dir, env, "plugin", "list", "--json")
	var l struct {
		Rows []struct{ Name, Version, Digest string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &l); err != nil || len(l.Rows) == 0 {
		t.Fatalf("plugin list --json: %v\n%s%s", err, r.stdout, r.stderr)
	}
	for _, row := range l.Rows {
		if got := toolsPin(t, row.Name+"@"+row.Version); got != row.Digest {
			t.Errorf("%s@%s: the lock reads %s, tools.yaml pins %s", row.Name, row.Version, row.Digest, got)
		}
	}
}

// TestAFreshCloneWithTheRealPluginsInstalledListsNoneApproved:
// a rulebook repository that carries the installed plugins, locked and
// pinned, on a machine that approved nothing: plugin list says none is
// approved. That a project check below such a clone ends not ready, naming
// the tool and the approval, is check's own test
// (internal/cli/cmd/check, the unapproved plugin). Risk: a plugin that
// reads as approved from the clone alone, which would let a clone choose
// what runs.
func TestAFreshCloneWithTheRealPluginsInstalledListsNoneApproved(t *testing.T) {
	t.Parallel()
	repo := rulebookFrom(t, fixtureCopy(t, "base"))
	copyTree(t, filepath.Join(moduleRoot(), "plugins"), filepath.Join(repo, "plugins"))
	env := ruleEnv(t)
	l := run(t, repo, env, "plugin", "list", "--json")
	approved, err := approvedRows(l.stdout)
	if err != nil {
		t.Fatalf("plugin list --json: %v\n%s%s", err, l.stdout, l.stderr)
	}
	for _, name := range approved {
		t.Errorf("%s reads as approved on a machine that approved nothing", name)
	}
	t.Run("a listing that reads a plugin approved is caught", func(t *testing.T) {
		t.Parallel()
		got, err := approvedRows(`{"rows":[{"name":"golangci-lint","approved":true}]}`)
		if err != nil || len(got) != 1 {
			t.Errorf("approvedRows of a planted approved row = %v, %v, want that one row", got, err)
		}
	})
}

// approvedRows is the name of each plugin a plugin list --json answer reads
// as approved; an answer with no row is an error, so an empty list cannot pass.
func approvedRows(answer string) ([]string, error) {
	var list struct {
		Rows []struct {
			Name     string
			Approved bool
		}
	}
	if err := json.Unmarshal([]byte(answer), &list); err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}
	if len(list.Rows) == 0 {
		return nil, errors.New("the answer lists no plugin")
	}
	var out []string
	for _, row := range list.Rows {
		if row.Approved {
			out = append(out, row.Name)
		}
	}
	return out, nil
}

// TestInstallingTheOtherThreeRealPluginsAddsLocksApprovesAndListsEach:
// ast-grep 1.1.1, eslint 1.0.1 and tsc 1.0.1, from the folders
// this tree carries, with golangci-lint 1.0.2: each is added by plugin add
// and locked at the digest tools.yaml pins, is listed not approved, and is
// listed approved after plugin approve with that digest; the screen of the
// four approved is a golden. Risk: a bundle that does not install, or one
// version that reads as another's.
func TestInstallingTheOtherThreeRealPluginsAddsLocksApprovesAndListsEach(t *testing.T) {
	t.Parallel()
	keys := []string{"ast-grep@1.1.1", "eslint@1.0.1", "golangci-lint@1.0.2", "tsc@1.0.1"}
	dir := rulebookFrom(t, fixtureCopy(t, "base"))
	env := ruleEnv(t)
	listed := func() map[string]bool {
		r := run(t, dir, env, "plugin", "list", "--json")
		var l struct {
			Rows []struct {
				Name, Version string
				Approved      bool
			}
		}
		if err := json.Unmarshal([]byte(r.stdout), &l); err != nil {
			t.Fatalf("plugin list --json: %v\n%s%s", err, r.stdout, r.stderr)
		}
		m := map[string]bool{}
		for _, row := range l.Rows {
			m[row.Name+"@"+row.Version] = row.Approved
		}
		return m
	}
	if contract1Held(t) {
		for _, key := range keys {
			name, version, _ := strings.Cut(key, "@")
			refusedAsContract1(t, dir, env, key, filepath.Join(moduleRoot(), "plugins", name, version))
		}
		return
	}
	for _, key := range keys {
		name, version, _ := strings.Cut(key, "@")
		r := run(t, dir, env, "plugin", "add", filepath.Join(moduleRoot(), "plugins", name, version), "--apply")
		if r.code != 0 {
			t.Fatalf("plugin add %s: exit %d\n%s%s", key, r.code, r.stdout, r.stderr)
		}
	}
	got := listed()
	for _, key := range keys {
		if approved, ok := got[key]; !ok || approved {
			t.Errorf("%s after the add: listed %v, approved %v, want listed and not approved", key, ok, approved)
		}
	}
	body, err := os.ReadFile(filepath.Join(dir, "plugins", "lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		pin := toolsPin(t, key)
		if !strings.Contains(string(body), "\"digest\": \""+pin+"\"") {
			t.Errorf("the lock does not hold the pin of %s, %s:\n%s", key, pin, body)
		}
		r := run(t, dir, env, "plugin", "approve", key, "--digest", pin, "--apply")
		if r.code != 0 {
			t.Fatalf("plugin approve %s: exit %d\n%s%s", key, r.code, r.stdout, r.stderr)
		}
	}
	got = listed()
	for _, key := range keys {
		if !got[key] {
			t.Errorf("%s after the yes: not approved", key)
		}
	}
	r, tr := approvalRun(t, dir, env, "plugin", "list")
	if r.code != 0 {
		t.Fatalf("plugin list: exit %d\n%s", r.code, tr)
	}
	uitest.Golden(t, "plugin-list-the-four-after-the-yes", tr)
}

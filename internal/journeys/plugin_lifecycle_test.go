package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestAPluginOfContract3IsAddedListedApprovedAndUpgraded: one stand-in plugin
// goes through the plugin commands of the built binary: add writes 1.0.0, list
// shows it not approved, approve records it, upgrade takes 1.1.0 from the same
// folder and leaves it not approved, and approve records that one. Each state
// is read from plugin list --json. Risk: a command that ends in exit 0 and
// leaves the lock or the approval as it was, or an upgrade that carries the
// old version's approval to the new bytes.
func TestAPluginOfContract3IsAddedListedApprovedAndUpgraded(t *testing.T) {
	t.Parallel()
	dir := rulebookFrom(t, fixtureCopy(t, "base"))
	// ruleEnv names git, and folders the state the approvals are kept in.
	env := ruleEnv(t)
	state, _ := folders(t)
	maps.Copy(env, state)
	first, source := bundleFolder(t, "lint-a", "1.0.0", nil)
	_, next := bundleFolder(t, "lint-a", "1.1.0", nil)
	said := func(args ...string) string {
		t.Helper()
		r := run(t, dir, env, args...)
		if r.code != 0 {
			t.Fatalf("%q: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
		return r.stdout
	}
	type row struct {
		Name, Version, Digest string
		Approved              bool
	}
	listed := func(version string, approved bool) row {
		t.Helper()
		var l struct{ Rows []row }
		out := said("plugin", "list", "--json")
		if err := json.Unmarshal([]byte(out), &l); err != nil || len(l.Rows) != 1 {
			t.Fatalf("plugin list --json: want one row, %v\n%s", err, out)
		}
		got := l.Rows[0]
		if got.Name != "lint-a" || got.Version != version || got.Approved != approved {
			t.Fatalf("plugin list holds %+v; want lint-a %s, approved %v", got, version, approved)
		}
		return got
	}

	said("plugin", "add", first, "--apply")
	old := listed("1.0.0", false)
	said("plugin", "approve", "lint-a@1.0.0", "--digest", old.Digest, "--apply")
	listed("1.0.0", true)

	// The new version's folder, beside the one added.
	if err := os.Rename(filepath.Join(next, "lint-a", "1.1.0"), filepath.Join(source, "lint-a", "1.1.0")); err != nil {
		t.Fatal(err)
	}
	said("plugin", "upgrade", source, "lint-a", "--apply")
	upgraded := listed("1.1.0", false)
	if slices.Contains([]string{"", old.Digest}, upgraded.Digest) {
		t.Fatalf("the upgraded row's digest is %q, the old one %q", upgraded.Digest, old.Digest)
	}
	said("plugin", "approve", "lint-a@1.1.0", "--digest", upgraded.Digest, "--apply")
	listed("1.1.0", true)
}

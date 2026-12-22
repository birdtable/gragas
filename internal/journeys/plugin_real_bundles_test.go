package journeys

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTheRealPluginsOfThisTreeAreOfContract2AndPluginAddRefusesEach: the
// folders named here are of contract 2, with a plugin.yaml, until the tree
// takes the bundles of contract 3; plugin add of each ends in exit
// 1, saying it is of contract 2 and what to do, and adds nothing. The
// journeys that install them, lock them and list them returns with those
// bundles, and this test goes with them. Risk: a bundle of the old contract
// that is read as the new one, or refused with a digest line that hides why.
func TestTheRealPluginsOfThisTreeAreOfContract2AndPluginAddRefusesEach(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"ast-grep@2.0.0", "eslint@2.0.1", "golangci-lint@2.0.0", "tsc@2.0.0"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			name, version, _ := strings.Cut(key, "@")
			dir := rulebookFrom(t, fixtureCopy(t, "base"))
			r := run(t, dir, ruleEnv(t), "plugin", "add", filepath.Join(moduleRoot(), "plugins", name, version), "--apply")
			said := strings.Join(strings.Fields(r.stdout), " ")
			want := "is of contract 2, with a plugin.yaml, and this gragas reads contract 3, with a manifest.json"
			if r.code != 1 || !strings.Contains(said, want) {
				t.Errorf("plugin add %s: exit %d, want 1 saying %q\n%s%s", key, r.code, want, r.stdout, r.stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, "plugins", name, version)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("plugin add %s refused, yet its folder is there: %v", key, err)
			}
		})
	}
}

// TestTheInstallLegsPluginIsAddedAndApprovedAtThePinnedDigest: the install
// leg (.github/scripts/install-leg.sh) adds the golangci-lint folder of the
// version tools.yaml pins and approves it by the pinned digest. Risk: a tree
// whose folder is not the pinned bundle is found only by a release's run.
func TestTheInstallLegsPluginIsAddedAndApprovedAtThePinnedDigest(t *testing.T) {
	t.Parallel()
	tools := read(t, moduleRoot(), "tools.yaml")
	pins := regexp.MustCompile(`(?m)^  golangci-lint@([0-9.]+): \{.*digest: "(sha256:[0-9a-f]{64})"\}`).FindAllStringSubmatch(tools, -1)
	if len(pins) != 1 {
		t.Fatalf("tools.yaml pins %d golangci-lint plugins, want 1", len(pins))
	}
	version, digest := pins[0][1], pins[0][2]
	dir := rulebookFrom(t, fixtureCopy(t, "base"))
	env := ruleEnv(t)
	for _, args := range [][]string{
		{"plugin", "add", filepath.Join(moduleRoot(), "plugins", "golangci-lint", version), "--apply"},
		{"plugin", "approve", "golangci-lint@" + version, "--digest", digest, "--apply"},
	} {
		if r := run(t, dir, env, args...); r.code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
}

package journeys

import (
	"path/filepath"
	"regexp"
	"testing"
)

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

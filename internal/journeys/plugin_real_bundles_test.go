package journeys

import (
	"path/filepath"
	"regexp"
	"testing"
)

// treeDigest is the digest of the tree's folder of the version tools.yaml pins.
// 2026-12-23: its manifest is named plugin.json and the published tag's is not,
// so it is not the pinned digest. The pin's tag, commit and digest move
// together once the bundle is published, and the test below goes back to the
// pin then; until then the install leg, which holds the folder to the pin, ends
// red.
const treeDigest = "sha256:cd3c12545ef3d85283f9a595347a0eeb36e80df5c3cb49ac9c91cce1efa3743f"

// TestTheInstallLegsPluginIsAddedAndApprovedAtItsDigest: the install leg
// (.github/scripts/install-leg.sh) adds the golangci-lint folder of the
// version tools.yaml pins and approves it by a digest. Risk: a change to that
// folder that nothing names until a release's run.
func TestTheInstallLegsPluginIsAddedAndApprovedAtItsDigest(t *testing.T) {
	t.Parallel()
	tools := read(t, moduleRoot(), "tools.yaml")
	pins := regexp.MustCompile(`(?m)^  golangci-lint@([0-9.]+): \{`).FindAllStringSubmatch(tools, -1)
	if len(pins) != 1 {
		t.Fatalf("tools.yaml pins %d golangci-lint plugins, want 1", len(pins))
	}
	version := pins[0][1]
	dir := rulebookFrom(t, fixtureCopy(t, "base"))
	env := ruleEnv(t)
	for _, args := range [][]string{
		{"plugin", "add", filepath.Join(moduleRoot(), "plugins", "golangci-lint", version), "--apply"},
		{"plugin", "approve", "golangci-lint@" + version, "--digest", treeDigest, "--apply"},
	} {
		if r := run(t, dir, env, args...); r.code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
}

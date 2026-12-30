package root

import (
	"os"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// auditFiles is a world's assets with the audit files as they ship.
type auditFiles struct{ port.Assets }

func (a auditFiles) Read(name string) ([]byte, error) {
	if strings.HasPrefix(name, "audit/") {
		return os.ReadFile("../../host/assets/" + name)
	}
	return a.Assets.Read(name)
}

// TestAWorkflowPastALimitIsNotSaidToLackTheLine: init, and the upgrade that gives
// the lock its first gragas row, each say that a workflow past a YAML limit is not
// read and by which limit, and upgrade gives the CI line as a condition. Risk: a
// project whose workflow runs the check, in a file gragas does not read, is told
// that no workflow of it does.
func TestAWorkflowPastALimitIsNotSaidToLackTheLine(t *testing.T) {
	t.Parallel()
	const workflow = ".github/workflows/test.yml"
	text := strings.Repeat("%TAG !a! tag:example.test,2026:\n", 17) +
		"---\non: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n"
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	j.p.Stamped = "v9.0.0"
	j.p.World.Assets = auditFiles{j.p.World.Assets}
	j.p.Readers, j.p.Tiers = coreapi.LoadReaders(j.p.World.Assets), coreapi.LoadTiers(j.p.World.Assets)
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", workflow: text})
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	said := map[string]string{"init": j.told()}

	sums := ""
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		sums += strings.Repeat("a", 64) + "  gragas_9.0.0_" + system + ".tar.gz\n"
	}
	next := releaseFile(strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "1.1.0"`, 1))
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: next})
	// a Seed replaces the folder: all the upgrade reads goes in at once
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", workflow: text, "checksums.txt": sums,
		pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
	j.p.Args = []string{"upgrade", "--gragas-checksums", "checksums.txt"}
	before := len(j.told())
	if code := j.run(); code != exit.Declined {
		t.Fatalf("upgrade ends %d, want a plan declined\n%s", code, j.told())
	}
	said["upgrade"] = j.told()[min(before, len(j.told())):]
	if want := "Where your CI does not run gragas check --ci yet, "; !strings.Contains(said["upgrade"], want) {
		t.Errorf("upgrade does not say %q:\n%s", want, said["upgrade"])
	}
	for command, got := range said {
		if want := workflow + " is not read: "; !strings.Contains(got, want) || !strings.Contains(got, "more than 16 %TAG lines") {
			t.Errorf("%s does not say %q and the limit:\n%s", command, want, got)
		}
		if strings.Contains(got, "No workflow here runs") {
			t.Errorf("%s says that no workflow runs the line, and one was not read:\n%s", command, got)
		}
	}
}

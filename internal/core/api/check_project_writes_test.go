package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAStepThatWritesThePathIsNamedWithTheWayOut: the CI line stands in a
// workflow and an earlier step spoils it, so the finding names that step, its
// line and the way out, and its fix offers no new file.
// Risk: a user adds a second workflow and keeps the first. Planted failure: the
// reason with no step in it, and the fix of a missing line.
func TestAStepThatWritesThePathIsNamedWithTheWayOut(t *testing.T) {
	t.Parallel()
	const write = `echo "$t" >> "$GITHUB_PATH"`
	files := wired()
	files[wiredCI] = ciFile("      - name: Install the linter\n        run: " + write + "\n      - run: " + wiredCILine + "\n")
	for _, f := range ofKind(wiringOf(t, files), model.GateWiringMissing) {
		if f.Entity != "the CI line" {
			continue
		}
		for _, want := range []string{wiredCI, `step "Install the linter"`, "`" + write + "`", "into $RUNNER_TEMP/gragas-bin", `echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`} {
			if !strings.Contains(f.Msg, want) {
				t.Errorf("the finding does not say %q: %s", want, f.Msg)
			}
		}
		if !strings.Contains(f.Fix, `step "Install the linter"`) || !strings.Contains(f.Fix, wiredCI) || strings.Contains(f.Fix, "gragas.yml") {
			t.Errorf("the fix = %q", f.Fix)
		}
		return
	}
	t.Error("no finding of the CI line")
}

// TestAStepThatWritesThePathIsNotAskedForAgainBesideAFileNotRead: a second CI
// file is not read, and the line stands in the first after a step that writes.
// Risk: a fix that says to add the line a second time.
func TestAStepThatWritesThePathIsNotAskedForAgainBesideAFileNotRead(t *testing.T) {
	t.Parallel()
	now, without := wired(), wired()
	now[wiredCI] = ciFile("      - run: echo x >> \"$GITHUB_PATH\"\n      - run: " + wiredCILine + "\n")
	now[".github/workflows/large.yml"] = strings.Repeat("a\n", 5<<20)
	delete(without, wiredCI)
	got := ofKind(sinceIndexed(t, now, now, without, false, true), model.GateWiringMissing)
	if len(got) != 1 || !strings.Contains(got[0].Fix, "change step 1") || strings.Contains(got[0].Fix, "add to ") {
		t.Errorf("findings = %+v", got)
	}
}

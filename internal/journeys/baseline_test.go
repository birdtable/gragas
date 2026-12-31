package journeys

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBaselineWithNoReleaseWritesNothing: the built binary in a project that
// pins a folder of rules. baseline says there is no rule a finding can be
// counted for, with or without --apply, and writes no record.
// Risk: a record made with no rule to hold it to.
func TestBaselineWithNoReleaseWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	dir := projectRepo(t, "gate")
	write(t, dir, "report.json", "{}\n")
	for _, args := range [][]string{{"baseline", "report.json"}, {"baseline", "report.json", "--apply"}} {
		ends(t, "baseline with no release", run(t, dir, env, args...), 5, "no rule a finding can be counted for")
		if _, err := os.Stat(filepath.Join(dir, ".gragas", "baseline.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("%v wrote the record (%v)", args, err)
		}
	}
}

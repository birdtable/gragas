package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// TestTwoBranchesThatTookOneNumberAreListedByValidate: the merge of two
// branches that each excluded a rule holds its key twice; validate lists the
// second record with the line of the first.
func TestTwoBranchesThatTookOneNumberAreListedByValidate(t *testing.T) {
	t.Parallel()
	dir, env := overlayRepo(t), ruleEnv(t)
	second := "  - overlay: fixture-base\n    rule: std.errors.2\n    number: 1\n    decision: house-call\n    who: alex\n    when: \"2026-10-23T09:00:00Z\"\n"
	filestest.WriteFile(t, filepath.Join(dir, "exclusions.yaml"), []byte(read(t, dir, "exclusions.yaml")+second))
	r := run(t, dir, env, "validate")
	if r.code != 1 || !strings.Contains(r.stdout, "exclusions.yaml:19  the exclusion fixture-base/std.errors.2/1 is written twice\n") || !strings.Contains(r.stdout, "(first on line 3)") {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

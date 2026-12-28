package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestATagIsAddedAndRemovedAndThePinKeepsItsBytes: with a tag of a dimension of
// the rulebook's own, the dry run names the rule
// that begins to apply and writes nothing, --apply adds the tag alone, check
// then judges that rule, and removing the tag gives the first bytes back. A tag
// that needs no change is said and ends done, and one the rulebook does not
// declare is refused with the nearest.
// Planted failure: the tag is put before the ones the pin holds.
func TestATagIsAddedAndRemovedAndThePinKeepsItsBytes(t *testing.T) {
	t.Parallel()
	const before = `{"format":1,"rulebook":"my-rules","source":"book","tags":["part:base"]}` + "\n"
	const after = `{"format":1,"rulebook":"my-rules","source":"book","tags":["part:base","language:go"]}` + "\n"
	cfg, dir := languageProject(t, before)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	step := func(code int, pin string, says []string, args ...string) {
		t.Helper()
		got, said := gragasIn(t.Context(), t, cfg, dir, args...)
		if got != code {
			t.Errorf("gragas %v: exit %d, want %d\n%s", args, got, code, said)
		}
		for _, want := range says {
			if !strings.Contains(said, want) {
				t.Errorf("gragas %v does not say %q:\n%s", args, want, said)
			}
		}
		b, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json"))
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != pin {
			t.Errorf("gragas %v: the pin is %q, want %q", args, b, pin)
		}
	}
	step(6, before, []string{"begin to apply: base.general.1", "cease to apply: none", "gragas tags add language:go --apply"}, "tags", "add", "language:go")
	step(5, before, []string{"declares no tag language:gp", "nearest: language:go"}, "tags", "add", "language:gp")
	step(5, before, []string{"nearest: language:go"}, "tags", "add", "go")
	step(5, before, []string{"declares no tag library:none"}, "tags", "remove", "library:none")
	step(0, before, []string{"does not hold the tag language:go"}, "tags", "remove", "language:go")
	step(0, after, nil, "tags", "add", "language:go", "--apply")
	step(0, after, []string{"holds the tag language:go already"}, "tags", "add", "language:go", "--apply")
	if _, said := gragasIn(t.Context(), t, cfg, dir, "check"); !strings.Contains(said, "base.general.1") {
		t.Errorf("check does not judge the rule the dry run named:\n%s", said)
	}
	step(6, after, []string{"cease to apply: base.general.1"}, "tags", "remove", "language:go")
	step(0, before, nil, "tags", "remove", "language:go", "--apply")
}

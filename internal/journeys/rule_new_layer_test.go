package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestAPartsFirstRuleIsWrittenByCommand: in a rulebook init made, a part that
// has no rule file and whose tag implies no layer is refused with the command
// to paste, and with --layer its plan is shown, and applied its file is made and
// validate finds nothing wrong with it.
// Risk: the first rule of a part needs a file made by hand, or the file the
// command makes is one validate refuses.
func TestAPartsFirstRuleIsWrittenByCommand(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	if r := fixedClockRun(t, dir, "80", append([]string{"init"}, append(initFlags(), "--part", "go", "--apply")...)...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	tags := filepath.Join(dir, "tags.jsonl")
	data, err := os.ReadFile(tags)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, `{"description":"Rust","dimension_id":"part","position":2,"tag_id":"rust"}`+"\n"...)
	if err := os.WriteFile(tags, data, 0o600); err != nil {
		t.Fatal(err)
	}
	rule := []string{"rule", "new", "--concern", "rust.errors", "--statement", "Wrap errors.", "--strength", "must"}
	layered := append(slices.Clip(rule), "--layer", "core")
	for _, tc := range []struct {
		name string
		code int
		args []string
	}{
		{"rule-new-no-layer-80", 5, rule},
		{"rule-new-layer-80", 6, layered},
		{"rule-new-layer-apply-80", 0, append(slices.Clip(layered), "--apply")},
	} {
		r := fixedClockRun(t, dir, "80", tc.args...)
		if r.code != tc.code {
			t.Fatalf("%v: exit %d, want %d\n%s%s", tc.args, r.code, tc.code, r.stdout, r.stderr)
		}
		// the apply's own text is not held
		if tc.code != 0 {
			uitest.Golden(t, tc.name, scrub(transcript(tc.args, r), dir))
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "core", "rust", "rules", "errors.jsonl")); err != nil {
		t.Error(err)
	}
	if r := fixedClockRun(t, dir, "80", "validate"); r.code != 0 {
		t.Errorf("validate: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

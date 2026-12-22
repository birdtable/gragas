package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradePlanNamesThePlacedFilesThatChange: over a project whose lock
// holds the file 1.0.0 placed, the plan of the move to 1.1.0 says what becomes
// of it, and holds it as an input; one someone changed, or that lies at its
// path and nobody placed, is refused by name before there is a plan. Risk: an
// upgrade that would overwrite a person's file, or a file that changes and
// that the plan is silent on.
func TestAnUpgradePlanNamesThePlacedFilesThatChange(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.0.0\n", "the lines of 1.1.0\n"
	for name, c := range map[string]struct {
		places  map[string]string // by version
		held    string            // what the lock holds of the file, "" for no row
		have    string            // what the project has, "" for no file
		line    string            // the plan's line, "" for no section
		refused string
	}{
		"the release changes it":        {map[string]string{"1.0.0": before, "1.1.0": after}, before, before, "replaced by the release's, for standin", ""},
		"the release leaves it":         {map[string]string{"1.0.0": before, "1.1.0": before}, before, before, "", ""},
		"the release places it no more": {map[string]string{"1.0.0": before}, before, before, "taken away: the release places it no more", ""},
		"the release places it first":   {map[string]string{"1.1.0": after}, "", "", "placed, for standin", ""},
		"it is gone":                    {map[string]string{"1.0.0": before, "1.1.0": after}, before, "", "gone, so it is written again, for standin", ""},
		"nobody placed the same bytes":  {map[string]string{"1.1.0": after}, "", after, "already there with the same bytes, so it is taken over", ""},
		"someone changed it":            {map[string]string{"1.0.0": before, "1.1.0": after}, before, "mine\n", "", `was changed after it was placed, and what it holds that would go is "mine"`},
		"nobody placed it":              {map[string]string{"1.1.0": after}, "", "mine\n", "", `is there and gragas did not place it, and what it holds that would go is "mine"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: c.places, files: map[string]string{}}
			if c.have != "" {
				u.files[placedAt] = c.have
			}
			if c.held != "" {
				r := u.release(t, "1.0.0")
				u.files[upLock] = strings.Replace(upLockOf("1.0.0", porttest.TreeSum(r), r), `"tools":[]`,
					`"tools":[{"digest":"`+digest.Prefixed([]byte(c.held))+`","path":"`+placedAt+`"}]`, 1)
			}
			_, plan, r, err := upgraded(t, u)
			if err != nil {
				t.Fatal(err)
			}
			if c.refused != "" {
				if r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), placedAt+" "+c.refused) || !strings.Contains(r.Hint(), placedAt) {
					t.Fatalf("refusal = %+v, want %s refused as %q", r, placedAt, c.refused)
				}
				return
			}
			if r != nil {
				t.Fatalf("refused: %s", r.Observed())
			}
			var lines []string
			for _, s := range plan.Sections {
				if s.Title == project.UpgradePlaced {
					lines = s.Lines
				}
			}
			var want []string
			if c.line != "" {
				want = []string{placedAt + ": " + c.line}
			}
			if !slices.Equal(lines, want) {
				t.Errorf("the plan says %q, want %q", lines, want)
			}
			if !slices.ContainsFunc(plan.Inputs, func(in model.Input) bool { return in.Path == placedAt }) {
				t.Errorf("the plan's inputs are %+v, want %s among them", plan.Inputs, placedAt)
			}
		})
	}
}

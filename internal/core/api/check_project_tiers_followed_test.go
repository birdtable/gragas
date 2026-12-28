package coreapi_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a project that does not follow gates, and has no Taskfile, ends its check on gates.command.1.
func TestNoTierFindingCitesARuleOfAPartThePinDoesNotFollow(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, tree := range []string{"bad", "clean", "nosystems", "notaskfile", "probe"} {
		for _, parts := range [][]string{{"gates", "go", "supply"}, {"gates"}, {"go"}, {"supply"}} {
			files := map[string]string{}
			for _, name := range []string{"Taskfile.yml", "go.mod"} {
				if data, err := os.ReadFile("testdata/tiers/" + tree + "/" + name); err == nil {
					files[name] = string(data)
				}
			}
			got := heldUnderParts(t, parts, files, nil)
			for _, f := range ofKind(got, model.GateTierContract) {
				part, _, _ := strings.Cut(f.Msg, ".")
				if !slices.Contains(parts, part) {
					t.Errorf("%s, following %v: a finding of an unfollowed part: %s", tree, parts, f.Msg)
				}
				if len(parts) > 1 {
					seen[part] = true
				}
			}
			said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.HasPrefix(n.Msg, "the tier contract belongs to gates")
			})
			if len(parts) > 1 && said {
				t.Errorf("%s: every part is followed, and a row says one is not: %+v", tree, got.NotChecked)
			}
		}
	}
	if len(seen) < 2 {
		t.Errorf("the trees find rules of %v alone, so the parts are not held apart", seen)
	}
}

// Planted failure: the finding of a Taskfile that is not there is dropped without a word, or also where gates is followed.
func TestAMissingTaskfileEndsTheCheckOnlyWhereGatesIsFollowed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		parts    []string
		findings int
		said     string
	}{
		"gates followed": {[]string{"gates", "go"}, 1, ""},
		"gates not followed": {[]string{"go"}, 0, "the tier contract belongs to gates, and what it found of the rules of gates ends no check: " +
			"the pin does not follow gates"},
	} {
		got := heldUnderParts(t, c.parts, map[string]string{"go.mod": "module example.org/p\n", ".gragas/systems": "linux/amd64 darwin/arm64\n"}, nil)
		if n := len(ofKind(got, model.GateTierContract)); n != c.findings {
			t.Errorf("%s: %d tier findings, want %d: %+v", name, n, c.findings, got.Findings)
		}
		rows := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.HasPrefix(n.Msg, "the tier contract belongs") })
		said := ""
		if len(rows) == 1 {
			said = rows[0].Msg
		}
		if said != c.said || len(rows) > 1 {
			t.Errorf("%s: rows = %+v, want %q", name, rows, c.said)
		}
	}
}

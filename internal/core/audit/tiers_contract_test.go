package audit

import (
	"strings"
	"testing"
	"testing/fstest"
)

// A project whose tiers a hook runs, with no Taskfile, is told that the
// contract's rule is not judged. It is no finding of that rule.
func TestTiersOutsideATaskfileAreNotJudged(t *testing.T) {
	t.Parallel()
	hook, taskfile := &fstest.MapFile{Data: []byte("#!/bin/sh\n")}, &fstest.MapFile{Data: []byte("version: '3'\ntasks: {}\n")}
	for name, c := range map[string]struct {
		repo fstest.MapFS
		said bool
	}{
		"a hook and no Taskfile": {fstest.MapFS{"hooks/pre-push": hook}, true},
		"a hook and a Taskfile":  {fstest.MapFS{"hooks/pre-push": hook, "Taskfile.yml": taskfile}, false},
		"no gate at all":         {fstest.MapFS{"a.sh": hook}, false},
	} {
		res := CheckTiers(TierInput{
			Repo: c.repo, Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers: Tiers{Tiers: []Tier{{Name: "pre-push"}}, Hook: []string{"hooks/pre-push"}, InPlay: []string{"go.mod"}, Rules: TierRules{Contract: "t.9"}},
		})
		said := false
		for _, n := range res.NotChecked {
			said = said || n.Partial && strings.HasPrefix(n.Why, "t.9: not judged: the tiers are not in a Taskfile")
		}
		if said != c.said || len(res.Findings) > 0 {
			t.Errorf("%s: said %v with %d findings, want %v and none", name, said, len(res.Findings), c.said)
		}
	}
}

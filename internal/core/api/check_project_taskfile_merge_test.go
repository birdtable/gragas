package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestATaskfileWithMergeKeysIsJudgedOrNotReady: a merge go-task takes is read
// and the tiers are judged. One it does not take ends the run not ready, with
// the line, what to write, and a Next line of its own. Risk: a Taskfile gragas
// cannot read passes, or a tier nobody judged is said to hold.
func TestATaskfileWithMergeKeysIsJudgedOrNotReady(t *testing.T) {
	t.Parallel()
	const head = "version: '3'\nx-a: &a\n  cmds: [make tiers]\n"
	for _, c := range []struct {
		name, task string
		says       string
	}{
		{"a task merged", "tasks:\n  pre-push:\n    <<: *a\n", ""},
		{"under vars", "vars:\n  <<: *a\ntasks: {}\n", "line 5: go-task does not merge << under vars; write the keys out"},
		{"tasks merged by an alias", "x:\n  matrix: &m\n    tasks:\n      <<: *a\n<<: *m\n", "line 7: go-task does not merge << under tasks; write the keys out"},
	} {
		p := heldUnderTiers(t, map[string]string{"Taskfile.yml": head + c.task, "go.mod": "module example.com/m\n"}, "gates.command.1")
		i := slices.IndexFunc(p.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "cannot be read as a mapping") })
		if (i >= 0) != (c.says != "") {
			t.Errorf("%s: unread row %d in %+v", c.name, i, p.NotChecked)
			continue
		}
		if c.says == "" {
			continue
		}
		row := p.NotChecked[i]
		if p.Word() != model.NotReady || row.Cause != model.CauseTaskfile || !strings.Contains(row.Msg, c.says) {
			t.Errorf("%s: ends %q with %+v", c.name, p.Word(), row)
		}
	}
}

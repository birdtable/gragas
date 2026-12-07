package audit

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/ordered"
)

func forMissing(t *testing.T, taskfile string, member Member, systems ...string) []string {
	t.Helper()
	in := TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte(taskfile)}},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers: Tiers{
			Tiers: []Tier{{Name: "pre-push", Members: []Member{member}}},
			Rules: TierRules{Tier: "t.1", Runs: "t.2"},
			Known: []string{"linux", "windows"},
		},
	}
	for _, s := range systems {
		in.Systems = append(in.Systems, Declared{Name: s})
	}
	var out []string
	for _, f := range CheckTiers(in).Findings {
		out = append(out, f.Missing)
	}
	return out
}

// TestAForMatrixOfCommandsIsOneMemberPerItem: a for: on a command runs it once
// for each item, and a matrix of operating systems written into GOOS is the
// member for each of them, so it is not a finding and it covers a per_system
// member. A system the matrix leaves out is still missing, and a for: the audit
// cannot read is still a finding. Risk: a project that builds for each system
// in a loop is told it builds for none, or one that leaves a system out is not.
func TestAForMatrixOfCommandsIsOneMemberPerItem(t *testing.T) {
	t.Parallel()
	member := Member{ID: "build", Rule: "t.3", All: []string{"go build"}, PerSystem: true}
	file := func(loop string) string {
		return "version: '3'\ntasks:\n  pre-push:\n    cmds:\n      - for: " + loop + "\n        cmd: GOOS={{.ITEM.OS}} go build ./...\n"
	}
	for name, c := range map[string]struct {
		loop    string
		missing string
	}{
		"a matrix of both systems":        {"{matrix: {OS: [linux, windows]}}", ""},
		"a matrix that leaves one out":    {"{matrix: {OS: [linux]}}", "no build member for windows"},
		"a variable the audit can't read": {"{var: LIST}", "(for:)"},
	} {
		got := forMissing(t, file(c.loop), member, "linux", "windows")
		joined := strings.Join(got, "\n")
		if c.missing == "" && joined != "" {
			t.Errorf("%s: findings %q, want none", name, got)
		}
		if c.missing != "" && !strings.Contains(joined, c.missing) {
			t.Errorf("%s: findings %q, want one with %q", name, got, c.missing)
		}
	}
}

// TestAForOverTheTasksSourcesCountsOnlyWhereTheTaskListsThem: a for: over
// sources or generates runs the command once for each file the task lists, so
// a task that lists none runs it never and the member does not count. Risk: a
// member in a loop over nothing is counted, and a gate that never runs it is
// read as green.
func TestAForOverTheTasksSourcesCountsOnlyWhereTheTaskListsThem(t *testing.T) {
	t.Parallel()
	member := Member{ID: "fmt", Rule: "t.3", All: []string{"gofmt"}}
	file := func(lists string) string {
		return "version: '3'\ntasks:\n  pre-push:\n    cmds:\n      - task: fmt\n  fmt:\n" + lists + "    cmds:\n      - for: sources\n        cmd: gofmt -l {{.ITEM}}\n"
	}
	for name, c := range map[string]struct {
		lists string
		lack  bool
	}{
		"a task that lists its sources": {"    sources: [a.go]\n", false},
		"a task that lists none":        {"", true},
		"a task with an empty list":     {"    sources: []\n", true},
		"generates listed, not sources": {"    generates: [a.out]\n", true},
	} {
		got := strings.Join(forMissing(t, file(c.lists), member), "\n")
		if lacks := strings.Contains(got, "has no fmt member"); lacks != c.lack {
			t.Errorf("%s: lacks the member = %v, want %v (findings %q)", name, lacks, c.lack, got)
		}
	}
}

// TestAMatrixOfMaxForSystemsItemsIsReadAndOneMoreIsNot (boundary: maxForSystems):
// a matrix of exactly maxForSystems items names its systems, and one item more
// names none. Risk: a loop of any length is expanded without end.
func TestAMatrixOfMaxForSystemsItemsIsReadAndOneMoreIsNot(t *testing.T) {
	t.Parallel()
	axis := func(n int) string {
		words := make([]string, n)
		for i := range words {
			words[i] = "os" + strconv.Itoa(i)
		}
		return "[" + strings.Join(words, ", ") + "]"
	}
	run := func(n int) []string {
		f := "version: '3'\ntasks:\n  pre-push:\n    cmds:\n      - for: {matrix: {OS: " + axis(n) + "}}\n        cmd: GOOS={{.ITEM.OS}} go build ./...\n"
		doc, err := ordered.ParseAliased([]byte(f))
		if err != nil {
			t.Fatal(err)
		}
		cmd := doc.(*ordered.Map).Sub("tasks").Sub("pre-push").List("cmds")[0].(*ordered.Map)
		return forSystems(cmd, cmd.Str("cmd"))
	}
	if got := run(maxForSystems); len(got) != maxForSystems {
		t.Errorf("a matrix of %d items names %d systems, want all", maxForSystems, len(got))
	}
	if got := run(maxForSystems + 1); len(got) != 0 {
		t.Errorf("a matrix of %d items names %d systems, want none", maxForSystems+1, len(got))
	}
}

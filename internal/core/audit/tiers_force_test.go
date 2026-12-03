package audit

import (
	"strings"
	"testing"
	"testing/fstest"
)

// forceFindings reads repo's push tier and says the findings that name CLI_FORCE.
func forceFindings(t *testing.T, repo fstest.MapFS) []Finding {
	t.Helper()
	in := TierInput{
		Repo:    repo,
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers:   Tiers{Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1", Runs: "t.2"}},
	}
	var out []Finding
	for _, f := range CheckTiers(in).Findings {
		if strings.Contains(f.Missing, "CLI_FORCE") {
			out = append(out, f)
		}
	}
	return out
}

// TestAVarNamedCLIForceIsAFindingWhereverItIsSet: a Taskfile var
// named CLI_FORCE outranks the value go-task sets for --force, so a guard whose first test is
// [ "{{.CLI_FORCE}}" != true ] reads the var's value and a member may skip in a run told to skip nothing. It is
// a finding wherever it is set: the root's vars:, an included file's top, a task's vars:, a call's vars: (in cmds,
// in deps, under defer) and an include entry's vars:. One plant each, and the controls: no such var, another
// name, and a guard that only reads CLI_FORCE.
func TestAVarNamedCLIForceIsAFindingWhereverItIsSet(t *testing.T) {
	t.Parallel()
	const guardRead = `[ "{{.CLI_FORCE}}" != true ] && [ "{{.QUICK}}" = 1 ]`
	file := func(top, tasks, includes string) fstest.MapFS {
		text := "version: '3'\n" + includes + "vars:\n  QUICK: \"0\"\n" + top + "tasks:\n" + tasks +
			"  vet:\n    status:\n      - '" + guardRead + "'\n    cmds: [go vet ./...]\n"
		return fstest.MapFS{"Taskfile.yml": {Data: []byte(text)}, "sub.yml": {Data: []byte("version: '3'\ntasks:\n  noop:\n    cmds: [echo]\n")}}
	}
	withSub := func(text string) fstest.MapFS {
		repo := file("", "  pre-push:\n    cmds:\n      - task: vet\n", "includes:\n  sub:\n    taskfile: sub.yml\n")
		repo["sub.yml"] = &fstest.MapFile{Data: []byte(text)}
		return repo
	}
	for name, c := range map[string]struct {
		repo fstest.MapFS
		want int
	}{
		"control: nothing sets it":       {file("", "  pre-push:\n    cmds:\n      - task: vet\n", ""), 0},
		"control: another name":          {file("  FORCE: x\n", "  pre-push:\n    cmds:\n      - task: vet\n", ""), 0},
		"control: a call passes QUICK":   {file("", "  pre-push:\n    cmds:\n      - {task: vet, vars: {QUICK: \"0\"}}\n", ""), 0},
		"the root's vars":                {file("  CLI_FORCE: x\n", "  pre-push:\n    cmds:\n      - task: vet\n", ""), 1},
		"a task's vars":                  {file("", "  pre-push:\n    vars:\n      CLI_FORCE: x\n    cmds:\n      - task: vet\n", ""), 1},
		"a call in cmds":                 {file("", "  pre-push:\n    cmds:\n      - {task: vet, vars: {CLI_FORCE: x}}\n", ""), 1},
		"a call in deps":                 {file("", "  pre-push:\n    deps:\n      - {task: vet, vars: {CLI_FORCE: x}}\n", ""), 1},
		"a call under defer":             {file("", "  pre-push:\n    cmds:\n      - defer: {task: vet, vars: {CLI_FORCE: x}}\n", ""), 1},
		"an include entry's vars":        {file("", "  pre-push:\n    cmds:\n      - task: vet\n", "includes:\n  sub:\n    taskfile: sub.yml\n    vars:\n      CLI_FORCE: x\n"), 1},
		"an included file's top":         {withSub("version: '3'\nvars:\n  CLI_FORCE: x\ntasks:\n  noop:\n    cmds: [echo]\n"), 1},
		"a task of an included file":     {withSub("version: '3'\ntasks:\n  noop:\n    vars:\n      CLI_FORCE: x\n    cmds: [echo]\n"), 1},
		"a call of an included file":     {withSub("version: '3'\ntasks:\n  noop:\n    cmds:\n      - {task: noop, vars: {CLI_FORCE: x}}\n"), 1},
		"a value that is a template":     {file("  CLI_FORCE: '{{.OTHER}}'\n", "  pre-push:\n    cmds:\n      - task: vet\n", ""), 1},
		"a value that is a sh: mapping":  {file("  CLI_FORCE: {sh: echo true}\n", "  pre-push:\n    cmds:\n      - task: vet\n", ""), 1},
		"the root's and a task's, twice": {file("  CLI_FORCE: x\n", "  pre-push:\n    vars:\n      CLI_FORCE: y\n    cmds:\n      - task: vet\n", ""), 2},
	} {
		if got := forceFindings(t, c.repo); len(got) != c.want {
			t.Errorf("%s: %d findings for CLI_FORCE, want %d: %v", name, len(got), c.want, got)
		}
	}
}

package internal

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// toolsCrossProblems is what is wrong with the proof of every system's go tool sums: the Taskfile's
// cross-tools builds each go tool for every system of TOOL_PLATFORMS and holds it to its pin, TOOL_PLATFORMS names every
// system tools.yaml pins a go tool's sha256 on, and test.yml's cross-tools job runs it on Linux, a job of its own beside the test legs.
func toolsCrossProblems(taskfile, member, pins, workflow string) []string {
	var out []string
	listed := regexp.MustCompile(`(?m)^  TOOL_PLATFORMS: \[([^\]]*)\]\s*$`).FindStringSubmatch(taskfile)
	if listed == nil {
		return []string{"the Taskfile has no TOOL_PLATFORMS list"}
	}
	var have []string
	for p := range strings.SplitSeq(listed[1], ",") {
		have = append(have, strings.TrimSpace(p))
	}
	pinned := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^      ([a-z0-9]+/[a-z0-9]+): \{sha256: [0-9a-f]{64}\}\s*$`).FindAllStringSubmatch(pins, -1) {
		pinned[m[1]] = true
	}
	if len(pinned) == 0 {
		out = append(out, "tools.yaml pins no go tool's sha256: the check read nothing")
	}
	for p := range pinned {
		if !slices.Contains(have, p) {
			out = append(out, "tools.yaml pins a go tool on "+p+" and TOOL_PLATFORMS does not name it, so no job proves that pin")
		}
	}
	for _, p := range have {
		if !pinned[p] {
			out = append(out, "TOOL_PLATFORMS names "+p+", which tools.yaml pins no go tool on")
		}
	}
	for _, want := range []string{
		"{{.GATE}} tools-cross --platforms {{join \",\" .TOOL_PLATFORMS}}",
		"--lock {{.LOCK_FILE}} --pins {{.PINS_FILE}}",
		"--bin .tools/cross ",
		"{{join \" \" .GO_TOOLS}}",
	} {
		if !strings.Contains(member, want) {
			out = append(out, "cross-tools does not hold "+want)
		}
	}
	if strings.Contains(member, "--bin {{.TOOLS}}") || strings.Contains(member, "--bin '{{.TOOLS}}'") {
		out = append(out, "cross-tools writes into .tools/bin, where the tools in use are")
	}
	job := regexp.MustCompile(`(?ms)^  cross-tools:\n(.*?)(?:^  [a-z-]+:\n|\z)`).FindStringSubmatch(workflow)
	if job == nil {
		out = append(out, "test.yml has no cross-tools job")
		return out
	}
	step := regexp.MustCompile(`(?m)^      - name: go tools on every system\n(        if: .*\n)?        run: (.*)\n`).FindStringSubmatch(job[1])
	switch {
	case step == nil:
		out = append(out, "test.yml's cross-tools job has no step go tools on every system")
	case step[1] != "":
		out = append(out, "the step go tools on every system is conditional ("+strings.TrimSpace(step[1])+"), so a run can skip it")
	case !strings.HasSuffix(step[2], "/task cross-tools"):
		out = append(out, "the step go tools on every system runs "+step[2]+", not task cross-tools")
	}
	if !strings.Contains(job[1], "needs: [decide, buildcache]") || !strings.Contains(job[1], "needs.decide.outputs.proved != 'true'") {
		out = append(out, "the cross-tools job does not run where the test legs run: it must need decide and buildcache and skip a tree decide found proved")
	}
	if strings.Contains(workflowTestJob(workflow), "task cross-tools") {
		out = append(out, "the test job runs task cross-tools too, which doubles its base shard")
	}
	return out
}

// workflowTestJob is the text of test.yml's test job, from its line to the blank line before the next
// line at the jobs' own indent, which is the next job's comment or its key.
func workflowTestJob(workflow string) string {
	m := regexp.MustCompile(`(?ms)^  test:\n(.*?)\n\n  [^ ]`).FindStringSubmatch(workflow)
	if m == nil {
		return ""
	}
	return m[1]
}

// TestEveryPlatformsGoToolSumIsProvedOnCI: a go tool's sha256 on a system no runner of a pull request is on
// (darwin/amd64, linux/arm64, darwin/arm64) was trusted on the builder's word. test.yml now builds each tool for every
// system tools.yaml pins and holds it to that pin. Risk: a pin bump that carries a wrong sum for a platform no job
// sees, which `task tools` then refuses on that platform's contributors' machines. Planted failures: each is judged
// unsound.
func TestEveryPlatformsGoToolSumIsProvedOnCI(t *testing.T) {
	t.Parallel()
	taskfile, member, pins, workflow := read(t, "Taskfile.yml"), taskSection(t, "cross-tools"), read(t, "tools.yaml"), read(t, ".github/workflows/test.yml")
	for _, p := range toolsCrossProblems(taskfile, member, pins, workflow) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, file, old, new string }{
		{"a system left out of the list", "taskfile", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64]", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, windows/amd64]"},
		{"a system the pins lack", "taskfile", "darwin/arm64, windows/amd64]\n  # CROSS in two", "darwin/arm64, windows/amd64, plan9/amd64]\n  # CROSS in two"},
		{"the build not for every system", "member", "{{join \",\" .TOOL_PLATFORMS}}", "linux/amd64"},
		{"the files not checked or built", "member", "{{.GATE}} tools-cross", "{{.GATE}} tools-go"},
		{"the files built into the tools in use", "member", "--bin .tools/cross ", "--bin {{.TOOLS}} "},
		{"the step left out", "workflow", "      - name: go tools on every system\n", "      - name: go tools somewhere\n"},
		{"the step conditional", "workflow", "      - name: go tools on every system\n", "      - name: go tools on every system\n        if: runner.os == 'Linux'\n"},
		{"the job left out", "workflow", "  cross-tools:\n", "  cross-tools-x:\n"},
		{"the job past decide's word", "workflow", " && needs.decide.outputs.proved != 'true' }}\n    runs-on: ubuntu-latest\n    timeout-minutes: 12", " }}\n    runs-on: ubuntu-latest\n    timeout-minutes: 12"},
		{"the step back in the test job", "workflow", "      # REPO-SPECIFIC STEP 2 of 2.", "      - name: go tools on every system\n        run: ./.tools/bin/task cross-tools\n      # REPO-SPECIFIC STEP 2 of 2."},
		{"the step run and ignored", "workflow", "cross-tools\n", "cross-tools || true\n"},
	} {
		args := map[string]string{"taskfile": taskfile, "member": member, "workflow": workflow}
		if !strings.Contains(args[plant.file], plant.old) {
			t.Errorf("plant %q: %s holds no %q", plant.name, plant.file, plant.old)
			continue
		}
		args[plant.file] = strings.Replace(args[plant.file], plant.old, plant.new, 1)
		if len(toolsCrossProblems(args["taskfile"], args["member"], pins, args["workflow"])) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

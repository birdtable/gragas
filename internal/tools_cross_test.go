package internal

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// toolsCrossProblems is what is wrong with the proof of every system's go tool sums: the Taskfile's
// cross-tools builds each go tool for every system of TOOL_PLATFORMS and holds it to its pin, TOOL_PLATFORMS names every
// system tools.yaml pins a go tool's sha256 on, and test.yml's extra-checks names the ci-cross-tools entry, which runs cross-tools
// on Linux in a job of its own beside the test shards (ciMember is the Taskfile's ci-cross-tools).
func toolsCrossProblems(taskfile, member, ciMember, pins, workflow string) []string {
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
	if !regexp.MustCompile(`\{"task": "ci-cross-tools"[^}]*\}`).MatchString(workflow) {
		out = append(out, "test.yml's extra-checks has no entry for ci-cross-tools, so no run proves the sums")
	}
	switch {
	case !strings.Contains(ciMember, "- task: cross-tools\n"):
		out = append(out, "the Taskfile's ci-cross-tools does not call cross-tools")
	case strings.Contains(ciMember, "ignore_error"):
		out = append(out, "the Taskfile's ci-cross-tools ignores the error of cross-tools, so a run can pass on a wrong sum")
	}
	return out
}

// TestEveryPlatformsGoToolSumIsProvedOnCI: a go tool's sha256 on a system no runner of a pull request is on
// (darwin/amd64, linux/arm64, darwin/arm64) was trusted on the builder's word. test.yml now builds each tool for every
// system tools.yaml pins and holds it to that pin. Risk: a pin bump that carries a wrong sum for a platform no job
// sees, which `task tools` then refuses on that platform's contributors' machines. Planted failures: each is judged
// unsound.
func TestEveryPlatformsGoToolSumIsProvedOnCI(t *testing.T) {
	t.Parallel()
	taskfile, member, ciMember, pins, workflow := read(t, "Taskfile.yml"), taskSection(t, "cross-tools"), taskSection(t, "ci-cross-tools"), read(t, "tools.yaml"), read(t, ".github/workflows/test.yml")
	for _, p := range toolsCrossProblems(taskfile, member, ciMember, pins, workflow) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, file, old, new string }{
		{"a system left out of the list", "taskfile", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64]", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, windows/amd64]"},
		{"a system the pins lack", "taskfile", "darwin/arm64, windows/amd64]\n  # CROSS in two", "darwin/arm64, windows/amd64, plan9/amd64]\n  # CROSS in two"},
		{"the build not for every system", "member", "{{join \",\" .TOOL_PLATFORMS}}", "linux/amd64"},
		{"the files not checked or built", "member", "{{.GATE}} tools-cross", "{{.GATE}} tools-go"},
		{"the files built into the tools in use", "member", "--bin .tools/cross ", "--bin {{.TOOLS}} "},
		{"the entry left out", "workflow", `{"task": "ci-cross-tools"`, `{"task": "ci-cross-tool"`},
		{"the ci target calls another member", "ci", "- task: cross-tools\n", "- task: gate-lists\n"},
		{"the ci target's call ignores its error", "ci", "- task: cross-tools\n", "- task: cross-tools\n        ignore_error: true\n"},
	} {
		args := map[string]string{"taskfile": taskfile, "member": member, "ci": ciMember, "workflow": workflow}
		if !strings.Contains(args[plant.file], plant.old) {
			t.Errorf("plant %q: %s holds no %q", plant.name, plant.file, plant.old)
			continue
		}
		args[plant.file] = strings.Replace(args[plant.file], plant.old, plant.new, 1)
		if len(toolsCrossProblems(args["taskfile"], args["member"], args["ci"], pins, args["workflow"])) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

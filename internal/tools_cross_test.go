package internal

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// toolsCrossProblems is what is wrong with the proof of every system's go tool sums: the Taskfile's
// tools-cross builds each go tool for every system of TOOL_PLATFORMS and holds it to its pin, TOOL_PLATFORMS names every
// system tools.yaml pins a go tool's sha256 on, and test.yml's test job runs it on Linux, once a leg.
func toolsCrossProblems(taskfile, member, pins, workflow string) []string {
	var out []string
	listed := regexp.MustCompile(`(?m)^  TOOL_PLATFORMS: \[([^\]]*)\]\s*$`).FindStringSubmatch(taskfile)
	if listed == nil {
		return []string{"the Taskfile has no TOOL_PLATFORMS list"}
	}
	var have []string
	for _, p := range strings.SplitSeq(listed[1], ",") {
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
		"for: {var: TOOL_PLATFORMS}",
		"env GOOS=$goos GOARCH=$goarch",
		"tools-go --platform \"$p\"",
		"tools-check --platform \"$p\"",
		"--bin \"$dir\"",
		"{{join \" \" .GO_TOOLS}}",
	} {
		if !strings.Contains(member, want) {
			out = append(out, "tools-cross does not hold "+want)
		}
	}
	if strings.Contains(member, "{{.TOOLS}}") && !strings.Contains(member, "{{.GATE}}") {
		out = append(out, "tools-cross builds into the folder of the tools in use")
	}
	if strings.Contains(member, "--bin '{{.TOOLS}}'") || strings.Contains(member, "--bin {{.TOOLS}}") {
		out = append(out, "tools-cross writes into .tools/bin, where the tools in use are")
	}
	step := regexp.MustCompile(`(?m)^      - name: go tools on every system\n        if: (.*)\n        run: (.*)\n`).FindStringSubmatch(workflow)
	switch {
	case step == nil:
		out = append(out, "test.yml's test job has no step go tools on every system")
	case step[1] != "runner.os == 'Linux' && (matrix.shard == 'base' || matrix.shard == 'all')":
		out = append(out, "the step go tools on every system runs when "+step[1]+", not once a leg on Linux")
	case step[2] != "./.tools/bin/task tools-cross":
		out = append(out, "the step go tools on every system runs "+step[2]+", not task tools-cross")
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
	taskfile, member, pins, workflow := read(t, "Taskfile.yml"), taskSection(t, "tools-cross"), read(t, "tools.yaml"), read(t, ".github/workflows/test.yml")
	for _, p := range toolsCrossProblems(taskfile, member, pins, workflow) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, file, old, new string }{
		{"a system left out of the list", "taskfile", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64]", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, windows/amd64]"},
		{"a system the pins lack", "taskfile", "darwin/arm64, windows/amd64]\n  # CROSS in two", "darwin/arm64, windows/amd64, plan9/amd64]\n  # CROSS in two"},
		{"the build not for the system", "member", "env GOOS=$goos GOARCH=$goarch", "env"},
		{"the files not checked", "member", "tools-check --platform \"$p\"", "true --platform \"$p\""},
		{"the files built into the tools in use", "member", "--bin \"$dir\" \"$tool\"", "--bin {{.TOOLS}} \"$tool\""},
		{"the step left out", "workflow", "      - name: go tools on every system\n", "      - name: go tools somewhere\n"},
		{"the step on every shard", "workflow", "if: runner.os == 'Linux' && (matrix.shard == 'base' || matrix.shard == 'all')\n        run: ./.tools/bin/task tools-cross", "if: runner.os == 'Linux'\n        run: ./.tools/bin/task tools-cross"},
		{"the step run and ignored", "workflow", "run: ./.tools/bin/task tools-cross", "run: ./.tools/bin/task tools-cross || true"},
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

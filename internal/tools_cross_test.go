package internal

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// toolsCrossProblems is what is wrong with the proof of every system's go tool sums: the Taskfile's
// cross-tools builds each go tool for every system of TOOL_PLATFORMS and holds it to its pin, TOOL_PLATFORMS names every
// system tools.yaml pins a go tool's sha256 on, and test.yml's extra-checks names the three ci-cross-tools-N entries, which run cross-tools
// in three parts on Linux, a job each beside the test shards (toolsCrossPartsProblems holds the parts).
func toolsCrossProblems(taskfile, member, pins string) []string {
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
		"--module {{.TOOL_MODULES}} --pins {{.PINS_FILE}}",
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
	return out
}

// platformList is the systems of the Taskfile's variable name, a one-line list of goos/goarch.
func platformList(taskfile, name string) ([]string, bool) {
	listed := regexp.MustCompile(`(?m)^  ` + name + `: \[([^\]]*)\]\s*$`).FindStringSubmatch(taskfile)
	if listed == nil {
		return nil, false
	}
	var out []string
	for p := range strings.SplitSeq(listed[1], ",") {
		out = append(out, strings.TrimSpace(p))
	}
	return out, true
}

// toolsCrossPartsProblems is what is wrong with the three jobs that share the proof: TOOL_PLATFORMS_1 to _3 are each a
// part of TOOL_PLATFORMS, disjoint and between them all of it (so every system is built once, in one job, and none is left
// to no job), each cross-tools-N builds its own part with the one cross-tools-part (the same build, flags and folder as
// cross-tools), each ci-cross-tools-N calls its cross-tools-N and no other and keeps its error, and test.yml's extra-checks
// names the three and not the whole one.
func toolsCrossPartsProblems(taskfile, part string, members, cis map[int]string, workflow string) []string {
	var out []string
	whole, ok := platformList(taskfile, "TOOL_PLATFORMS")
	if !ok {
		return []string{"the Taskfile has no TOOL_PLATFORMS list"}
	}
	seen := map[string]int{}
	for n := 1; n <= 3; n++ {
		name := fmt.Sprintf("TOOL_PLATFORMS_%d", n)
		list, ok := platformList(taskfile, name)
		switch {
		case !ok:
			out = append(out, "the Taskfile has no "+name+" list")
			continue
		case len(list) == 0 || list[0] == "":
			out = append(out, name+" names no system, so its job proves nothing")
		}
		for _, p := range list {
			switch {
			case p == "":
			case !slices.Contains(whole, p):
				out = append(out, name+" names "+p+", which TOOL_PLATFORMS does not")
			case seen[p] != 0:
				out = append(out, name+" names "+p+", which TOOL_PLATFORMS_"+fmt.Sprint(seen[p])+" also names, so two jobs build it")
			default:
				seen[p] = n
			}
		}
	}
	for _, p := range whole {
		if seen[p] == 0 {
			out = append(out, "TOOL_PLATFORMS names "+p+", which no TOOL_PLATFORMS_N part names, so no job proves its pin")
		}
	}
	for _, want := range []string{
		"{{.GATE}} tools-cross --platforms {{.PLATFORMS}}",
		"--module {{.TOOL_MODULES}} --pins {{.PINS_FILE}}",
		"--bin .tools/cross ",
		"{{join \" \" .GO_TOOLS}}",
	} {
		if !strings.Contains(part, want) {
			out = append(out, "cross-tools-part does not hold "+want)
		}
	}
	if strings.Contains(part, "--bin {{.TOOLS}}") || strings.Contains(part, "--bin '{{.TOOLS}}'") {
		out = append(out, "cross-tools-part writes into .tools/bin, where the tools in use are")
	}
	for n := 1; n <= 3; n++ {
		member, ci := members[n], cis[n]
		if !strings.Contains(member, "- task: cross-tools-part\n") || !strings.Contains(member, fmt.Sprintf("{{join \",\" .TOOL_PLATFORMS_%d}}", n)) {
			out = append(out, fmt.Sprintf("the Taskfile's cross-tools-%d does not build TOOL_PLATFORMS_%d with cross-tools-part", n, n))
		}
		switch {
		case !strings.Contains(ci, fmt.Sprintf("- task: cross-tools-%d\n", n)):
			out = append(out, fmt.Sprintf("the Taskfile's ci-cross-tools-%d does not call cross-tools-%d", n, n))
		case strings.Contains(ci, "ignore_error") || strings.Contains(member, "ignore_error"):
			out = append(out, fmt.Sprintf("the Taskfile's ci-cross-tools-%d or cross-tools-%d ignores an error, so a run can pass on a wrong sum", n, n))
		}
		if !regexp.MustCompile(fmt.Sprintf(`\{"task": "ci-cross-tools-%d"[^}]*\}`, n)).MatchString(workflow) {
			out = append(out, fmt.Sprintf("test.yml's extra-checks has no entry for ci-cross-tools-%d, so no run proves its part of the sums", n))
		}
	}
	if strings.Contains(workflow, `{"task": "ci-cross-tools"`) {
		out = append(out, "test.yml's extra-checks still names ci-cross-tools, the one job the three parts replace")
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
	taskfile, member, pins := read(t, "Taskfile.yml"), taskSection(t, "cross-tools"), read(t, "tools.yaml")
	for _, p := range toolsCrossProblems(taskfile, member, pins) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, file, old, new string }{
		{"a system left out of the list", "taskfile", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64]", "TOOL_PLATFORMS: [linux/amd64, linux/arm64, darwin/amd64, windows/amd64]"},
		{"a system the pins lack", "taskfile", "darwin/arm64, windows/amd64]\n  # TOOL_PLATFORMS in three", "darwin/arm64, windows/amd64, plan9/amd64]\n  # TOOL_PLATFORMS in three"},
		{"the build not for every system", "member", "{{join \",\" .TOOL_PLATFORMS}}", "linux/amd64"},
		{"the files not checked or built", "member", "{{.GATE}} tools-cross", "{{.GATE}} tools-go"},
		{"the files built into the tools in use", "member", "--bin .tools/cross ", "--bin {{.TOOLS}} "},
		{"the sums read from another folder", "member", "--module {{.TOOL_MODULES}} ", "--module elsewhere "},
	} {
		args := map[string]string{"taskfile": taskfile, "member": member}
		if !strings.Contains(args[plant.file], plant.old) {
			t.Errorf("plant %q: %s holds no %q", plant.name, plant.file, plant.old)
			continue
		}
		args[plant.file] = strings.Replace(args[plant.file], plant.old, plant.new, 1)
		if len(toolsCrossProblems(args["taskfile"], args["member"], pins)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// TestTheThreeCrossToolsJobsShareTheProofOnce: cross-tools took seven minutes on one runner, so test.yml runs it as
// ci-cross-tools-1 to -3, a part of TOOL_PLATFORMS each. Risk: a part that names a system twice (a job's time spent twice),
// or a system no part names (a pin no job proves, the case the proof was made for). Planted failures: each is judged unsound.
func TestTheThreeCrossToolsJobsShareTheProofOnce(t *testing.T) {
	t.Parallel()
	files := map[string]string{"taskfile": read(t, "Taskfile.yml"), "part": taskSection(t, "cross-tools-part"), "workflow": read(t, ".github/workflows/test.yml")}
	for n := 1; n <= 3; n++ {
		files[fmt.Sprintf("member%d", n)] = taskSection(t, fmt.Sprintf("cross-tools-%d", n))
		files[fmt.Sprintf("ci%d", n)] = taskSection(t, fmt.Sprintf("ci-cross-tools-%d", n))
	}
	problems := func(f map[string]string) []string {
		members := map[int]string{1: f["member1"], 2: f["member2"], 3: f["member3"]}
		cis := map[int]string{1: f["ci1"], 2: f["ci2"], 3: f["ci3"]}
		return toolsCrossPartsProblems(f["taskfile"], f["part"], members, cis, f["workflow"])
	}
	for _, p := range problems(files) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, file, old, new string }{
		{"a system in two parts", "taskfile", "TOOL_PLATFORMS_3: [windows/amd64]", "TOOL_PLATFORMS_3: [windows/amd64, linux/arm64]"},
		{"a system in no part", "taskfile", "TOOL_PLATFORMS_3: [windows/amd64]", "TOOL_PLATFORMS_3: []"},
		{"a system the whole list lacks", "taskfile", "TOOL_PLATFORMS_2: [darwin/amd64, darwin/arm64]", "TOOL_PLATFORMS_2: [darwin/amd64, darwin/arm64, plan9/amd64]"},
		{"a part left out", "taskfile", "  TOOL_PLATFORMS_3: [windows/amd64]\n", ""},
		{"the part's build not for its systems", "part", "--platforms {{.PLATFORMS}}", "--platforms linux/amd64"},
		{"the part's files built into the tools in use", "part", "--bin .tools/cross ", "--bin {{.TOOLS}} "},
		{"the part's sums read from another folder", "part", "--module {{.TOOL_MODULES}} ", "--module elsewhere "},
		{"a part built from another part's systems", "member2", ".TOOL_PLATFORMS_2", ".TOOL_PLATFORMS_1"},
		{"a ci target calls another part", "ci3", "- task: cross-tools-3\n", "- task: cross-tools-1\n"},
		{"a ci target's call ignores its error", "ci1", "- task: cross-tools-1\n", "- task: cross-tools-1\n        ignore_error: true\n"},
		{"an entry left out", "workflow", `{"task": "ci-cross-tools-2"`, `{"task": "ci-cross-tool-2"`},
		{"the whole job still run", "workflow", `{"task": "ci-cross-tools-1"`, `{"task": "ci-cross-tools", "timeout": 8}, {"task": "ci-cross-tools-1"`},
	} {
		f := maps.Clone(files)
		if !strings.Contains(f[plant.file], plant.old) {
			t.Errorf("plant %q: %s holds no %q", plant.name, plant.file, plant.old)
			continue
		}
		f[plant.file] = strings.Replace(f[plant.file], plant.old, plant.new, 1)
		if len(problems(f)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

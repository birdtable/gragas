package internal

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// taskLockProblems is what is wrong with tools.lock's release lines of task against the version tools/go.mod holds it at: a
// release line is `task <goos> <goarch> <sha256> <url>` and its url names the release (/download/v3.54.0/) of the module
// version, so a bump of one without the other is red, and there is at least one such line.
func taskLockProblems(lock, gomod string) []string {
	m := regexp.MustCompile(`(?m)^\s*github\.com/go-task/task/v3 (v\S+)`).FindStringSubmatch(gomod)
	if m == nil {
		return []string{"tools/go.mod holds no github.com/go-task/task/v3"}
	}
	var out []string
	lines := 0
	for line := range strings.SplitSeq(lock, "\n") {
		w := strings.Fields(line)
		if len(w) != 5 || w[0] != "task" || w[1] == "build" {
			continue
		}
		lines++
		if !strings.Contains(w[4], "/releases/download/"+m[1]+"/") {
			out = append(out, "tools.lock's task line for "+w[1]+"/"+w[2]+" names "+w[4]+", not the release "+m[1]+" that tools/go.mod holds task at")
		}
	}
	if lines == 0 {
		out = append(out, "tools.lock has no release line of task")
	}
	return out
}

// TestTheTaskReleaseLinesOfToolsLockAreTheVersionOfToolsGoMod: task comes from go-task's release binaries (tools.lock) and
// from tools/go.mod's module (the build `task tools` makes over it), and nothing but this test ties the two versions.
// Risk: a bump of one that leaves the other, so the job's task is not the one the module pins. Planted failures: each is red.
func TestTheTaskReleaseLinesOfToolsLockAreTheVersionOfToolsGoMod(t *testing.T) {
	t.Parallel()
	lock, gomod := read(t, "tools.lock"), read(t, "tools/go.mod")
	for _, p := range taskLockProblems(lock, gomod) {
		t.Error(p)
	}
	m := regexp.MustCompile(`github\.com/go-task/task/v3 (v\S+)`).FindStringSubmatch(gomod)
	if m == nil {
		t.Fatal("tools/go.mod holds no github.com/go-task/task/v3")
	}
	for name, planted := range map[string][2]string{
		"the module bumped": {lock, strings.Replace(gomod, "github.com/go-task/task/v3 "+m[1], "github.com/go-task/task/v3 v9.9.9", 1)},
		"the lock bumped":   {strings.ReplaceAll(lock, "/download/"+m[1]+"/", "/download/v9.9.9/"), gomod},
		"no release line":   {regexp.MustCompile(`(?m)^task .*$`).ReplaceAllString(lock, "# gone"), gomod},
		"no module of task": {lock, strings.ReplaceAll(gomod, "github.com/go-task/task/v3", "github.com/go-task/other")},
		"one system's line": {strings.Replace(lock, "/download/"+m[1]+"/", "/download/v9.9.9/", 1), gomod},
	} {
		if len(taskLockProblems(planted[0], planted[1])) == 0 {
			t.Errorf("%s: tools.lock is judged current", name)
		}
	}
}

// toolsKeyFiles is the lines of the `tools-key-files: |` block of a caller workflow's text, in order; none when it holds none.
func toolsKeyFiles(text string) []string {
	var out []string
	in := false
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "tools-key-files:"):
			in = true
		case in && trimmed != "" && !strings.HasPrefix(trimmed, "#") && strings.HasPrefix(line, strings.Repeat(" ", 8)) && !strings.Contains(trimmed, ":"):
			out = append(out, trimmed)
		case in:
			return out
		}
	}
	return out
}

// TestThePullRequestsAndTheNightlyHoldTheSharedToolsFolderToTheSameFiles: the nightly writes the shared tools entry under a key of
// the files long-runs.yml names and the pull requests read it under a key of the files test.yml names. Risk: the two lists drift,
// so no pull request's key is the nightly's and every run quietly misses and rebuilds, with no error. Planted failures: each is
// judged different.
func TestThePullRequestsAndTheNightlyHoldTheSharedToolsFolderToTheSameFiles(t *testing.T) {
	t.Parallel()
	pr, night := read(t, ".github/workflows/test.yml"), read(t, ".github/workflows/long-runs.yml")
	a, b := toolsKeyFiles(pr), toolsKeyFiles(night)
	if len(a) == 0 {
		t.Fatal("test.yml names no tools-key-files")
	}
	same := func(x, y []string) bool {
		return slices.Equal(slices.Sorted(slices.Values(x)), slices.Sorted(slices.Values(y)))
	}
	if !same(a, b) {
		t.Errorf("test.yml holds the tools to %v and long-runs.yml to %v: no pull request would hit the nightly's entry", a, b)
	}
	for name, planted := range map[string][2]string{
		"a file dropped from the nightly":  {pr, strings.Replace(night, "        tools.lock\n", "", 1)},
		"a file added to the pull request": {strings.Replace(pr, "        tools.lock\n", "        tools.lock\n        Taskfile.yml\n", 1), night},
		"a file renamed":                   {pr, strings.Replace(night, "tools/go.sum", "tools/go.mod", 1)},
		"no list in the nightly":           {pr, strings.Replace(night, "tools-key-files:", "tools-other:", 1)},
	} {
		if same(toolsKeyFiles(planted[0]), toolsKeyFiles(planted[1])) {
			t.Errorf("%s: the two lists are judged the same", name)
		}
	}
}

package internal

import (
	"regexp"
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

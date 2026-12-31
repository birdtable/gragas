package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// A crashCut is one test of the crash injection that is cut into parts: the
// file that declares how many, in the constant, and one test for each part,
// which calls the function with its index.
type crashCut struct{ file, constant, call string }

// crashPartsProblems is what keeps the parts of a cut from being the whole of
// it: source declares the constant and one test for each part, and task crash's
// -run pattern, by which that run takes its tests, names each of them. A test
// the pattern leaves out runs no points there and nothing else says so.
func crashPartsProblems(cut crashCut, source, taskfile string) []string {
	n := 0
	if m := regexp.MustCompile(`(?m)^(?:const|\s)\s*` + cut.constant + ` = (\d+)$`).FindStringSubmatch(source); m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	if n < 2 {
		return []string{fmt.Sprintf("%s declares no %s of 2 or more", cut.file, cut.constant)}
	}
	run := regexp.MustCompile(`(?m)^  crash:\n(?:    .*\n)*?      - cmd: go test [^\n]*-run '([^'\n]+)' \./internal/journeys\n`).FindStringSubmatch(taskfile)
	if run == nil {
		return []string{"task crash runs no go test -run over ./internal/journeys"}
	}
	pattern, err := regexp.Compile(run[1])
	if err != nil {
		return []string{fmt.Sprintf("task crash's -run does not compile: %v", err)}
	}
	var problems []string
	tests := map[int][]string{}
	for _, m := range regexp.MustCompile(`(?m)^func (Test\w+)\(t \*testing\.T\) \{\n\tt\.Parallel\(\)\n\t`+cut.call+`\(t, (\d+)\)\n\}`).FindAllStringSubmatch(source, -1) {
		part, _ := strconv.Atoi(m[2])
		tests[part] = append(tests[part], m[1])
		if part >= n {
			problems = append(problems, fmt.Sprintf("%s runs part %d of %d", m[1], part, n))
		}
		if !pattern.MatchString(m[1]) {
			problems = append(problems, "task crash's -run does not name "+m[1])
		}
	}
	for part := range n {
		if len(tests[part]) != 1 {
			problems = append(problems, fmt.Sprintf("part %d is run by %d tests, want 1", part, len(tests[part])))
		}
	}
	return problems
}

// TestTheCrashPartsAreAllDeclaredAndAllRun holds the parts of each cut of the
// crash injection to one test each and to task crash's -run pattern. Plants: a
// part's test gone, two tests of one part, and a part the pattern does not
// name.
func TestTheCrashPartsAreAllDeclaredAndAllRun(t *testing.T) {
	t.Parallel()
	taskfile := read(t, "Taskfile.yml")
	for _, c := range []struct {
		cut          crashCut
		whole, short string
		leftOut      string
	}{
		{crashCut{"internal/journeys/crash_test.go", "crashParts", "crashAtPart"}, "ThePlanPart[1-2]", "ThePlanPart[1]", "ThePlanPart2"},
		{crashCut{"internal/journeys/crash_commands_test.go", "crashCommandParts", "commandsAtPart"}, "BeforeOrAfterPart[1-6]", "BeforeOrAfterPart[1-5]", "BeforeOrAfterPart6"},
	} {
		source := read(t, c.cut.file)
		for _, p := range crashPartsProblems(c.cut, source, taskfile) {
			t.Error(p)
		}
		second := "\t" + c.cut.call + "(t, 1)\n"
		for _, plant := range []struct{ name, source, taskfile, want string }{
			{"a part left out", strings.Replace(source, second, "\tt.Skip()\n", 1), taskfile, "part 1 is run by 0 tests"},
			{"a part run twice", strings.Replace(source, second, "\t"+c.cut.call+"(t, 0)\n", 1), taskfile, "part 0 is run by 2 tests"},
			{"a part task crash leaves out", source, strings.Replace(taskfile, c.whole, c.short, 1), c.leftOut},
		} {
			got := strings.Join(crashPartsProblems(c.cut, plant.source, plant.taskfile), "\n")
			if !strings.Contains(got, plant.want) {
				t.Errorf("%s, %s: judged %q, want %q", c.cut.call, plant.name, got, plant.want)
			}
		}
	}
}

// unitPrepareProblems is what gate/ci-prepare.sh gets wrong for go-lib's unit
// jobs: they install no explorer npm packages and no browser, no other job
// goes without them, no job sets the crash injection a seed or a count, so no
// crash test of the full run draws, and on ubuntu the unit jobs run the
// vacuous check, which runs nowhere else.
func unitPrepareProblems(script string) []string {
	var problems []string
	for what, block := range map[string]string{
		"only a unit job goes without the explorer":  "\nno_explorer=\nif [ \"${GITHUB_JOB:-}\" = unit ]; then\n  no_explorer=1\nfi\n",
		"the tools task is told so":                  "\n\"$task_run/task$exe\" tools NO_EXPLORER=\"$no_explorer\"\n",
		"the ubuntu unit jobs run the vacuous check": "\nif [ \"${GITHUB_JOB:-}\" = unit ] && [ \"$(uname -s)\" = Linux ] && [ -n \"${GITHUB_ENV:-}\" ]; then\n  echo \"" + vacuousCheckVar + "=here\" >> \"$GITHUB_ENV\"\nfi\n",
	} {
		if !strings.Contains(script, block) {
			problems = append(problems, "not so: "+what)
		}
	}
	for _, name := range []string{configtest.CrashSeedVar, configtest.CrashPointsVar} {
		if strings.Contains(script, name) {
			problems = append(problems, "it sets "+name+", so the full run's crash tests draw")
		}
	}
	return problems
}

// TestAUnitJobPreparesNoExplorerAndNoCrashDraw holds gate/ci-prepare.sh to
// unitPrepareProblems. Plants: every job without the explorer, a seed set,
// and the vacuous check told elsewhere.
func TestAUnitJobPreparesNoExplorerAndNoCrashDraw(t *testing.T) {
	t.Parallel()
	script := read(t, "gate/ci-prepare.sh")
	for _, p := range unitPrepareProblems(script) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	for _, planted := range []string{
		strings.Replace(script, "no_explorer=\n", "no_explorer=1\n", 1),
		script + "echo \"CRASH_SEED=$GITHUB_RUN_ID\" >> \"$GITHUB_ENV\"\n",
		strings.Replace(script, vacuousCheckVar+"=here", vacuousCheckVar+"=elsewhere", 1),
	} {
		if len(unitPrepareProblems(planted)) == 0 {
			t.Error("a planted ci-prepare.sh is judged sound: the test reads nothing")
		}
	}
}

// explorerLines is how many of task tools' three explorer commands a dry run
// names: the install of its npm packages, the browsers' install and their check.
func explorerLines(t *testing.T, dir string, env []string, args ...string) int {
	t.Helper()
	out, ok := taskWith(t, dir, env, append([]string{"--dry", "tools"}, args...)...)
	if !ok {
		t.Fatalf("task --dry tools:\n%s", out)
	}
	n := 0
	for _, command := range []string{
		`(?m)-C explorer .* -- install --frozen-lockfile`,
		`playwright/cli\.js install `,
		`(?m)^task: \[tools\] .* browsers --platform \S+ --unmeasured-ok$`,
	} {
		if regexp.MustCompile(command).MatchString(out) {
			n++
		}
	}
	return n
}

// TestTheEnvironmentCannotLeaveTheExplorerOut: with NO_EXPLORER=1 in the
// environment and in a .env, task tools still names its three explorer
// commands; on the command line, which is gate/ci-prepare.sh in a unit job, it
// names none. Plant: the declaration gone from the Taskfile's vars, and the
// environment leaves them out. Risk: a person's machine goes without the
// explorer and task tools ends green.
func TestTheEnvironmentCannotLeaveTheExplorerOut(t *testing.T) {
	t.Parallel()
	dir := skipRepo(t)
	appendTo(t, dir, ".env", "NO_EXPLORER=1\n")
	env := []string{"NO_EXPLORER=1"}
	if got := explorerLines(t, dir, env); got != 3 {
		t.Errorf("with NO_EXPLORER=1 in the environment and a .env, task tools names %d of its 3 explorer commands", got)
	}
	if got := explorerLines(t, dir, nil, "NO_EXPLORER=1"); got != 0 {
		t.Errorf("task tools NO_EXPLORER=1 names %d of the explorer's commands, want none", got)
	}
	taskfile := read(t, "Taskfile.yml")
	planted := strings.Replace(taskfile, "  NO_EXPLORER: \"0\"\n", "", 1)
	if planted == taskfile {
		t.Fatal("the plant changes nothing")
	}
	if err := os.WriteFile(filepath.Join(dir, "Taskfile.yml"), []byte(planted), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := explorerLines(t, dir, env); got != 0 {
		t.Errorf("with no declaration the environment leaves %d explorer commands in, want none: the test reads nothing", got)
	}
}

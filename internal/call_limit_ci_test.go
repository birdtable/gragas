package internal

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// callLimitClause is how a Taskfile entry gives the run's CALL_LIMIT to a gragas-dev command that builds gragas for a
// real preset check: with none set it gives none, and the product's limit holds.
const callLimitClause = "{{if .CALL_LIMIT}} -call-limit {{shellQuote .CALL_LIMIT}}{{end}}"

// callLimitForward is how a re-entry of task gives CALL_LIMIT to the child process that runs a tier: a variable of the
// command line reaches a child only when the line passes it on.
const callLimitForward = " CALL_LIMIT={{shellQuote .CALL_LIMIT}}"

// ciCallLimit is the call limit CI's landing calls set: the one the generated-presets member test holds its own run
// to, internal/repo/tools's memberCallLimit, which TestEveryRealPresetCheckCarriesTheCallLimit holds equal to it.
const ciCallLimit = "2m0s"

// memberCallLimitFile is the member test that declares memberCallLimit.
const memberCallLimitFile = "internal/repo/tools/preset_plugins_member_test.go"

// memberCallLimitDecl is memberCallLimit's declaration at CI's limit.
const memberCallLimitDecl = `const memberCallLimit = "` + ciCallLimit + `"`

// memberCallLimitProblem is what is wrong when the member test's source does not hold its limit at CI's.
func memberCallLimitProblem(src string) string {
	if strings.Contains(src, "\n"+memberCallLimitDecl+"\n") {
		return ""
	}
	return memberCallLimitFile + " does not declare " + memberCallLimitDecl + ": CI's landing calls and the member test's own run hold different limits"
}

var (
	// callLimitDirect is a run of gragas check or preset that is not built by gragas-dev, so no limit is stamped on it.
	callLimitDirect = regexp.MustCompile(`(?:\./cmd/gragas|bin/gragas|/gragas\{\{exeExt\}\})\s+(?:check|preset)\b`)
	// callLimitBuilds is a gragas-dev command that builds gragas for a real preset check, or runs members that do.
	callLimitBuilds = regexp.MustCompile(`\{\{\.GATE\}\} (run-gragas|preset-plugins|landing members)\b`)
	// callLimitReentry is a run of task in a child process, and the tier it runs.
	callLimitReentry = regexp.MustCompile(`\{\{\.TASK_EXE\}\} ([a-z][a-z-]*)`)
	callLimitTaskKey = regexp.MustCompile(`^  ([a-z][a-z-]*):$`)
	callLimitCall    = regexp.MustCompile(`(?:task: |\{\{\.TASK_EXE\}\} )([a-z][a-z-]*)`)
	callLimitDeps    = regexp.MustCompile(`deps: \[([^\]]*)\]`)
	// callLimitLanding is a workflow's call of task landing or task landing-group.
	callLimitLanding = regexp.MustCompile(`\.tools/bin/task(?:\.exe)?\s(?:.*\s)?(landing|landing-group)(?:\s|$)`)
)

// callLimitTasks are the tasks of a Taskfile's text, each as its lines with the comments left out.
func callLimitTasks(taskfile string) map[string][]string {
	_, body, _ := strings.Cut(taskfile, "\ntasks:\n")
	out := map[string][]string{}
	name := ""
	for line := range strings.SplitSeq(body, "\n") {
		if m := callLimitTaskKey.FindStringSubmatch(line); m != nil {
			name = m[1]
			continue
		}
		if name == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		out[name] = append(out[name], line)
	}
	return out
}

// callLimitTaskfileProblems is what is wrong with a Taskfile's text for the call limit: a task that runs gragas check or
// preset itself, with no limit stamped; a gragas-dev command that builds gragas for a real preset check, or runs members
// that do, without the run's CALL_LIMIT; and a re-entry of task into a tier that reaches such a check without passing
// CALL_LIMIT on. Risk: a CI landing sets CALL_LIMIT and a member's gragas holds each plugin call to the product's 5 s on
// a loaded runner, red over a correct rulebook, as a landing's rulebook member was.
func callLimitTaskfileProblems(taskfile string) []string {
	tasks := callLimitTasks(taskfile)
	var out []string
	calls := map[string][]string{}
	checks := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(tasks)) {
		for _, line := range tasks[name] {
			if callLimitDirect.MatchString(line) {
				out = append(out, "task "+name+" runs gragas check or preset itself, built with no call limit: run it through {{.GATE}} run-gragas"+callLimitClause+" -- ...")
			}
			if m := callLimitBuilds.FindStringSubmatch(line); m != nil {
				if !strings.Contains(line, callLimitClause) {
					out = append(out, "task "+name+"'s gragas-dev "+m[1]+" does not carry the run's CALL_LIMIT: "+callLimitClause)
				}
				if m[1] != "landing members" {
					checks[name] = true
				}
			}
			for _, m := range callLimitCall.FindAllStringSubmatch(line, -1) {
				calls[name] = append(calls[name], m[1])
			}
			for _, m := range callLimitDeps.FindAllStringSubmatch(line, -1) {
				for d := range strings.SplitSeq(m[1], ",") {
					calls[name] = append(calls[name], strings.TrimSpace(d))
				}
			}
		}
	}
	if len(checks) == 0 {
		return append(out, "no task builds gragas for a preset check through gragas-dev: the test reads nothing")
	}
	reaches := map[string]bool{}
	var reach func(name string, seen map[string]bool) bool
	reach = func(name string, seen map[string]bool) bool {
		if r, ok := reaches[name]; ok {
			return r
		}
		if seen[name] {
			return false
		}
		seen[name] = true
		r := checks[name] || slices.ContainsFunc(calls[name], func(c string) bool { return reach(c, seen) })
		reaches[name] = r
		return r
	}
	for name, lines := range tasks {
		for _, line := range lines {
			for _, m := range callLimitReentry.FindAllStringSubmatch(line, -1) {
				if reach(m[1], map[string]bool{}) && !strings.Contains(line, callLimitForward) {
					out = append(out, "task "+name+" runs "+m[1]+", which reaches a preset check, in a child process without"+callLimitForward+": the limit is lost there")
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// callLimitWorkflowProblems is what is wrong with the workflows' texts for the call limit: a call of task landing or
// landing-group, or of gragas-dev landing members, without CI's call limit, the one the member's test holds
// (ciCallLimit); or no call of task landing or landing-group at all, so the test reads nothing.
func callLimitWorkflowProblems(workflows map[string]string) []string {
	var out []string
	landings := 0
	for _, file := range slices.Sorted(maps.Keys(workflows)) {
		for line := range strings.SplitSeq(workflows[file], "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if m := callLimitLanding.FindStringSubmatch(line); m != nil {
				landings++
				if !strings.Contains(line, " CALL_LIMIT="+ciCallLimit) {
					out = append(out, file+": task "+m[1]+" is called without CALL_LIMIT="+ciCallLimit+": "+strings.TrimSpace(line))
				}
			}
			if strings.Contains(line, "gragas-dev landing members") && !strings.Contains(line, "landing members -call-limit "+ciCallLimit+" ") {
				out = append(out, file+": gragas-dev landing members is called without -call-limit "+ciCallLimit+": "+strings.TrimSpace(line))
			}
		}
	}
	if landings == 0 {
		out = append(out, "no workflow calls task landing or landing-group: the test reads nothing")
	}
	return out
}

// TestEveryRealPresetCheckCarriesTheCallLimit holds that every task building gragas for a real preset check passes the
// run's CALL_LIMIT, through gragas-dev's -X main.callLimit stamp, and that CI's every landing, landing-group and
// landing members call sets it to the member test's limit. The release's build never stamps one
// (TestNoReleaseBuildStampsACallLimit), so the stamp lives in gragas-dev alone. Each plant below is a way the limit is
// lost; the tree as it stands is the in-test control, and so are the re-entries of warm-members and pre-push-run, which
// reach no preset check and pass none.
func TestEveryRealPresetCheckCarriesTheCallLimit(t *testing.T) {
	t.Parallel()
	taskfile := read(t, "Taskfile.yml")
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	workflows := map[string]string{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".yml") || strings.HasSuffix(e.Name(), ".yaml") {
			workflows[e.Name()] = read(t, ".github/workflows/"+e.Name())
		}
	}
	for _, p := range callLimitTaskfileProblems(taskfile) {
		t.Error(p)
	}
	for _, p := range callLimitWorkflowProblems(workflows) {
		t.Error(p)
	}
	for _, control := range []string{"{{.TASK_EXE}} warm-members'", "{{.TASK_EXE}} pre-push-run SKIP_UNCHANGED={{.SKIP_UNCHANGED}}'"} {
		if !strings.Contains(taskfile, control) {
			t.Errorf("the re-entry %q, a control that passes no limit, is gone or changed: the reach is untested", control)
		}
	}
	member := read(t, memberCallLimitFile)
	if p := memberCallLimitProblem(member); p != "" {
		t.Error(p)
	}
	if memberCallLimitProblem(strings.Replace(member, memberCallLimitDecl, `const memberCallLimit = "1m0s"`, 1)) == "" {
		t.Error("a member test limit of 1m0s, unlike CI's, is not seen")
	}

	for _, p := range []struct{ name, from, to string }{
		{"rulebook back to go run", "{{.GATE}} run-gragas" + callLimitClause + " -- gragas check", "go run ./cmd/gragas check"},
		{"rulebook on a built gragas", "{{.GATE}} run-gragas" + callLimitClause + " -- gragas check", "{{.TOOLS}}/gragas{{exeExt}} check"},
		{"rulebook's clause dropped", "run-gragas" + callLimitClause, "run-gragas"},
		{"generated-presets's clause dropped", "{{shellQuote .PRESET_ROOT}}" + callLimitClause, "{{shellQuote .PRESET_ROOT}}"},
		{"landing members's clause dropped", "landing members" + callLimitClause, "landing members"},
		{"full-run's forward dropped", "SKIP_UNCHANGED={{.SKIP_UNCHANGED}}" + callLimitForward + "'\n        timeout: 56m", "SKIP_UNCHANGED={{.SKIP_UNCHANGED}}'\n        timeout: 56m"},
		{"the push tier given a preset check, its re-entry passing no limit", "\n  pre-push-members:\n    internal: true\n    deps:\n", "\n  pre-push-members:\n    internal: true\n    deps:\n      - task: generated-files\n"},
		{"release-body's forward dropped", `default ""}}` + callLimitForward, `default ""}}`},
	} {
		planted := strings.Replace(taskfile, p.from, p.to, 1)
		if planted == taskfile {
			t.Errorf("plant %q changes nothing: its text is gone from the Taskfile", p.name)
			continue
		}
		if len(callLimitTaskfileProblems(planted)) == 0 {
			t.Errorf("with %s, the Taskfile is not red", p.name)
		}
	}
	noChecks := strings.ReplaceAll(strings.ReplaceAll(taskfile, "{{.GATE}} run-gragas", "{{.GATE}} other"), "{{.GATE}} preset-plugins", "{{.GATE}} other")
	if got := callLimitTaskfileProblems(noChecks); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "reads nothing") }) {
		t.Errorf("with no preset check built through gragas-dev, the test does not say it reads nothing: %q", got)
	}

	test := workflows["test.yml"]
	for _, p := range []struct{ name, from, to string }{
		{"task landing-group's limit dropped", ` CALL_LIMIT=` + ciCallLimit, ""},
		{"task landing-group at another limit", ` CALL_LIMIT=` + ciCallLimit, " CALL_LIMIT=1m0s"},
		{"a task landing call without it", "      - name: task landing-group, the group's members\n", "      - name: a whole landing\n        run: ./.tools/bin/task landing LANDING_BASE=main\n      - name: task landing-group, the group's members\n"},
		{"the static job's limit dropped", "landing members -call-limit " + ciCallLimit + " ", "landing members "},
	} {
		planted := strings.Replace(test, p.from, p.to, 1)
		if planted == test {
			t.Errorf("plant %q changes nothing: its text is gone from test.yml", p.name)
			continue
		}
		if len(callLimitWorkflowProblems(map[string]string{"test.yml": planted})) == 0 {
			t.Errorf("with %s, the workflows are not red", p.name)
		}
	}
	if got := callLimitWorkflowProblems(map[string]string{"test.yml": strings.ReplaceAll(test, ".tools/bin/task", ".tools/bin/other")}); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "reads nothing") }) {
		t.Errorf("with no call of task landing or landing-group, the test does not say it reads nothing: %q", got)
	}
}

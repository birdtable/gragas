package internal

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// landingRun is the one run of test.yml's landing job: task landing-group with the group's members, which reach it by
// env, never as an expression in the script. landing-group refuses any member LANDING_FULL does not hold, and runs
// every member of the group whatever the one before it ended, red naming each red member, each plugin call held to
// CI's call limit (internal/call_limit_ci_test.go).
const landingRun = `./.tools/bin/task --output=prefixed landing-group LANDING_BASE="$BASE" MEMBERS="$MEMBERS" CALL_LIMIT=` + ciCallLimit

// landingGroupChecks are what landing-group's own text must hold: its first two commands, the LANDING_FULL check of
// each word of MEMBERS and the check that SKIP_UNCHANGED and STAGED_ONLY are 0, each refusing with exit 1; each word
// handed to landing members quoted, so the shell reads none of it; and the base handed to landing begin quoted.
func landingGroupChecks() []string {
	return []string{
		`    cmds:
      - cmd: '[ "{{$ok := true}}{{range splitList " " .MEMBERS}}{{if not (has (index (splitList ":" .) 0) (splitList " " $.LANDING_FULL))}}{{$ok = false}}{{end}}{{end}}{{$ok}}" = true ] || { echo "landing-group: a word of MEMBERS names no member of LANDING_FULL: {{.LANDING_FULL}}" >&2; exit 1; }'
        timeout: 1m
      - cmd: '[ "{{.SKIP_UNCHANGED}}" = 0 ] && [ "{{.STAGED_ONLY}}" = 0 ] || { echo "landing-group: a landing runs its members whole, so SKIP_UNCHANGED and STAGED_ONLY stay 0" >&2; exit 1; }'
        timeout: 1m
      - task: gate-build
`,
		`'{{.GATE}} landing members` + callLimitClause + `{{range splitList " " .MEMBERS}} {{shellQuote .}}{{end}}'`,
		`{{.GATE}} landing begin --base {{.LANDING_BASE | default "main" | shellQuote}}`,
	}
}

// landingGroupsAtMost is the most jobs the landing may take: each pays the whole setup, and a drain's run keeps
// within the hosted runners a public repository gets at once.
const landingGroupsAtMost = 5

// landingLeftOut are the members of full that CI's landing leaves out: the pull request's test legs run test, and
// landing-goldens runs the goldens afresh, which journeys-smoke and journeys-goldens would run from the test cache.
func landingLeftOut() []string { return []string{"test", "journeys-smoke", "journeys-goldens"} }

// landingFullProblems holds test.yml's landing groups to the Taskfile's LANDING_FULL, and LANDING_FULL to full's
// members but landingLeftOut, with landing-goldens: full's members are the deps of push-checks, full-checks and
// full-members, read from the Taskfile, so a member full gains is one the landing gains or this is red. The matrix
// is a list of groups alone, each a name and its members as task:timeout words, so no axis multiplies a job and no
// exclude drops one; at most landingGroupsAtMost of them, each named once; and the groups' union is LANDING_FULL, no
// member in two groups and none in none. Each member of LANDING_FULL is a task landing members can start from a
// command line, none internal, as go-task refuses one. Fail-fast is off, so one red group cancels none of the
// others; the job runs landingRun with the members from the matrix; and landing-group holds landingGroupChecks.
// taskfile and workflow are the two files' texts.
func landingFullProblems(t *testing.T, taskfile, workflow string) []string {
	t.Helper()
	var tf struct {
		Vars map[string]json.RawMessage `json:"vars"`
	}
	ciDocInto(t, taskfile, &tf)
	var wf struct {
		Jobs struct {
			Landing struct {
				Strategy struct {
					FailFast *bool                      `json:"fail-fast"`
					Matrix   map[string]json.RawMessage `json:"matrix"`
				} `json:"strategy"`
				Steps []ciStep `json:"steps"`
			} `json:"landing"`
		} `json:"jobs"`
	}
	ciDocInto(t, workflow, &wf)
	var out []string
	var full string
	if err := json.Unmarshal(tf.Vars["LANDING_FULL"], &full); err != nil {
		out = append(out, "the Taskfile has no LANDING_FULL list of names")
	}
	list := strings.Fields(full)
	job := wf.Jobs.Landing
	var groups []map[string]string
	include, ok := job.Strategy.Matrix["include"]
	switch {
	case !ok || len(job.Strategy.Matrix) != 1:
		out = append(out, fmt.Sprintf("landing's matrix has %d keys, want include alone: an axis multiplies the groups' jobs, and an exclude drops one", len(job.Strategy.Matrix)))
	default:
		if err := json.Unmarshal(include, &groups); err != nil {
			out = append(out, "landing's matrix include is not a list of groups: "+err.Error())
		}
	}
	if len(groups) > landingGroupsAtMost {
		out = append(out, fmt.Sprintf("landing has %d groups, want at most %d: each job pays the whole setup", len(groups), landingGroupsAtMost))
	}
	var names, grouped []string
	for i, g := range groups {
		if len(g) != 2 || g["group"] == "" || g["members"] == "" {
			out = append(out, fmt.Sprintf("landing's group %d is %v, want a group name and its members alone", i, g))
		}
		names = append(names, g["group"])
		for word := range strings.FieldsSeq(g["members"]) {
			name, limit, _ := strings.Cut(word, ":")
			if d, err := time.ParseDuration(limit); err != nil || d <= 0 {
				out = append(out, fmt.Sprintf("landing's group %s holds %q, want task:timeout, as landing members reads it", g["group"], word))
			}
			grouped = append(grouped, name)
		}
	}
	if job.Strategy.FailFast == nil || *job.Strategy.FailFast {
		out = append(out, "landing's fail-fast is not false: one red group would cancel the others, and the run would name one red")
	}
	var want []string
	for _, name := range slices.Concat(callsIn(sectionOf(t, taskfile, "push-checks")), callsIn(sectionOf(t, taskfile, "full-checks")), callsIn(sectionOf(t, taskfile, "full-members"))) {
		if name != "push-checks" && name != "full-checks" && !slices.Contains(landingLeftOut(), name) {
			want = append(want, name)
		}
	}
	want = append(want, "landing-goldens")
	for what, names := range map[string][]string{"landing's groups": grouped, "LANDING_FULL": list, "landing's group names": names} {
		sorted := slices.Sorted(slices.Values(names))
		if len(slices.Compact(slices.Clone(sorted))) != len(sorted) {
			out = append(out, what+" hold a name twice: a member in two groups runs twice")
		}
	}
	if !sameMembers(grouped, list) {
		out = append(out, fmt.Sprintf("landing's groups hold %v, not LANDING_FULL %v", grouped, list))
	}
	if !sameMembers(list, want) {
		out = append(out, fmt.Sprintf("LANDING_FULL %v is not full's members but %v, with landing-goldens: %v", list, landingLeftOut(), want))
	}
	var runs []string
	for _, s := range job.Steps {
		if strings.Contains(s.Run, "landing") {
			runs = append(runs, s.Run)
			if s.Env["MEMBERS"] != "${{ matrix.members }}" {
				out = append(out, fmt.Sprintf("landing's run step gives MEMBERS %q, want ${{ matrix.members }}", s.Env["MEMBERS"]))
			}
		}
	}
	if len(runs) != 1 || strings.TrimSpace(runs[0]) != landingRun {
		out = append(out, fmt.Sprintf("landing runs %q, want the one run\n%s", runs, landingRun))
	}
	out = append(out, unstartableMembers(taskfile, list)...)
	group := sectionOf(t, taskfile, "landing-group")
	for _, s := range landingGroupChecks() {
		if !strings.Contains(group, s) {
			out = append(out, fmt.Sprintf("task landing-group does not hold %s", s))
		}
	}
	return out
}

// sameMembers says a and b hold the same names, in any order.
func sameMembers(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// Landing leaves out test, and so the journeys, because the test job proves them: LANDING_FULL holds no test.
// TestTheLandingRunsLandingFullInAtMostFiveGroups holds CI's landing to at most five ubuntu jobs whose groups hold
// each member of LANDING_FULL once, and LANDING_FULL to full but test, journeys-smoke and journeys-goldens, with
// landing-goldens. Planted: a member gone from its group, one the list does not hold, one in two groups, a sixth
// group, an axis, fail-fast on, the members spliced into the script, a member with no timeout, test on both lists,
// vet gone from both, a member full gains that neither holds, a member internal, as commit-checks was, landing-group
// with no LANDING_FULL check, landing-group handing the members or the base to the shell unquoted, its LANDING_FULL
// check refusing nothing, its whole-run check made to pass, and a build before its checks. Risk: a drain lands with a
// member of full that no landing ran, or one red on every landing, or a matrix entry that starts a task of its own
// choosing.
func TestTheLandingRunsLandingFullInAtMostFiveGroups(t *testing.T) {
	t.Parallel()
	taskfile, workflow := read(t, "Taskfile.yml"), read(t, ".github/workflows/test.yml")
	for _, p := range landingFullProblems(t, taskfile, workflow) {
		t.Error(p)
	}
	const (
		axis  = "      fail-fast: false\n      matrix:\n        include:\n"
		vet   = "            members: vet:20m vuln:15m\n"
		build = "            members: build:20m subset-build:20m wide-packages:20m self-check:20m landing-goldens:15m\n"
		lint  = "            members: lint:30m explorer-typecheck:10m explorer-lint:10m\n"
	)
	group := sectionOf(t, taskfile, "landing-group")
	plants := []struct {
		name               string
		taskfile, workflow string
	}{
		{"a member gone from its group", taskfile, strings.Replace(workflow, vet, "            members: vet:20m\n", 1)},
		{"a member the list does not hold", taskfile, strings.Replace(workflow, build, strings.TrimSuffix(build, "\n")+" leak:5m\n", 1)},
		{"a member in two groups", taskfile, strings.Replace(workflow, lint, strings.TrimSuffix(lint, "\n")+" vet:20m\n", 1)},
		{"a sixth group", taskfile, strings.Replace(workflow, vet, "            members: vet:20m\n          - group: vuln\n            members: vuln:15m\n", 1)},
		{"an axis", taskfile, strings.Replace(workflow, axis, "      fail-fast: false\n      matrix:\n        os: [ubuntu-latest, ubuntu-24.04]\n        include:\n", 1)},
		{"fail-fast on", taskfile, strings.Replace(workflow, axis, "      fail-fast: true\n      matrix:\n        include:\n", 1)},
		{"the members spliced into the script", taskfile, strings.Replace(workflow, `MEMBERS="$MEMBERS"`, `MEMBERS="${{ matrix.members }}"`, 1)},
		{"a member with no timeout", taskfile, strings.Replace(workflow, vet, "            members: vet vuln:15m\n", 1)},
		{"test on both lists", strings.Replace(taskfile, "\n    landing-goldens\n", "\n    landing-goldens test\n", 1), strings.Replace(workflow, build, strings.TrimSuffix(build, "\n")+" test:30m\n", 1)},
		{"vet gone from both", strings.Replace(taskfile, " secrets vet gate-lists ", " secrets gate-lists ", 1), strings.Replace(workflow, vet, "            members: vuln:15m\n", 1)},
		{"a member full gains that neither holds", strings.Replace(taskfile, "  full-checks:\n    internal: true\n    deps:\n", "  full-checks:\n    internal: true\n    deps:\n      - task: names\n", 1), workflow},
		{"a member internal, as commit-checks was", strings.Replace(taskfile, "\n  commit-checks:\n", "\n  commit-checks:\n    internal: true\n", 1), workflow},
		{"landing-group with no LANDING_FULL check", strings.Replace(taskfile, `(splitList " " $.LANDING_FULL)`, `(splitList " " $.CROSS)`, 1), workflow},
		{"landing-group handing the shell its members", strings.Replace(taskfile, `{{range splitList " " .MEMBERS}} {{shellQuote .}}{{end}}'`, ` {{.MEMBERS}}'`, 1), workflow},
		{"landing-group handing the shell its base", strings.Replace(taskfile, group, strings.Replace(group, `default "main" | shellQuote}}`, `default "main"}}`, 1), 1), workflow},
		{"landing-group's LANDING_FULL check refusing nothing", strings.Replace(taskfile, group, strings.Replace(group, `{{.LANDING_FULL}}" >&2; exit 1; }'`, `{{.LANDING_FULL}}" >&2; }'`, 1), 1), workflow},
		{"landing-group's whole-run check gone", strings.Replace(taskfile, group, strings.Replace(group, "      - cmd: '[ \"{{.SKIP_UNCHANGED}}\" = 0 ]", "      - cmd: '[ \"{{.SKIP_UNCHANGED}}\" = 0 ] || [ 1 ]", 1), 1), workflow},
		{"landing-group building before its checks", strings.Replace(taskfile, group, strings.Replace(group, "    cmds:\n", "    cmds:\n      - task: gate-build\n        timeout: 5m\n", 1), 1), workflow},
	}
	for _, p := range plants {
		if p.taskfile == taskfile && p.workflow == workflow {
			t.Errorf("%s: the plant changed nothing; the files' text moved under it", p.name)
			continue
		}
		if len(landingFullProblems(t, p.taskfile, p.workflow)) == 0 {
			t.Errorf("%s: planted, and the check found nothing", p.name)
		}
	}
}

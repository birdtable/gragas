package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestACountOfOldFindingsEnds: a counted rule with no owner, ticket and end, one
// whose day or stage has come and an end put off since the merge base are
// findings of the rule that binds the baselines key, and of none without one.
// Risk: old findings are recorded once and stay for good.
func TestACountOfOldFindingsEnds(t *testing.T) {
	t.Parallel()
	const count = `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n" +
		`{"count":3,"file":"a.go","format":1,"kind":"findings","rule":"go.errors.9","tool":"standin"}` + "\n"
	exit := func(owner, zeroBy string) string {
		return `{"format":2,"kind":"findings-exit","owner":"` + owner + `","rule":"go.errors.9","ticket":"acme/app#1","tool":"standin","zero_by":"` + zeroBy + `"}` + "\n"
	}
	stages := func(now string, names ...string) string {
		return `{"format":2,"kind":"stages","names":["` + strings.Join(names, `","`) + `"],"now":"` + now + `"}` + "\n"
	}
	// today is 2026-11-22
	tomorrow := count + exit("ana", "2026-11-23")
	build := count + exit("ana", "v1") + stages("build", "build", "v1")
	for name, c := range map[string]struct {
		record, base, says string
		listed             bool
	}{
		"a day to come":           {record: tomorrow, base: tomorrow},
		"an old record":           {record: count, base: count, says: `add to .gragas/baseline.jsonl the line {"format":2,"kind":"findings-exit"`},
		"the exit taken out":      {record: count, base: tomorrow, says: "says no owner, ticket and end"},
		"due today":               {record: count + exit("ana", "2026-11-22"), base: count + exit("ana", "2026-11-22"), says: "which has come"},
		"a stage to come":         {record: build, base: build},
		"the stage reached":       {record: count + exit("ana", "v1") + stages("v1", "build", "v1"), base: build, says: "at or past"},
		"no such stage":           {record: count + exit("ana", "v2") + stages("build", "build", "v1"), base: "", says: "an end that is none"},
		"an earlier day":          {record: tomorrow, base: count + exit("ana", "2027-01-01")},
		"a later day":             {record: count + exit("ana", "2027-01-01"), base: tomorrow, says: "where the merge base said 2026-11-23"},
		"a later stage":           {record: count + exit("ana", "v2") + stages("build", "build", "v1", "v2"), base: build, says: "where the merge base said v1"},
		"a day for a stage":       {record: tomorrow + stages("build", "build", "v1"), base: build, says: "where the merge base said v1"},
		"the stage set back":      {record: build, base: count + exit("ana", "v1") + stages("v1", "build", "v1"), says: "before v1 of the merge base"},
		"a stage taken out":       {record: count + exit("ana", "v1") + stages("v1", "v1"), base: build, says: "no longer has the stage build"},
		"a stage put in":          {record: count + exit("ana", "v1") + stages("build", "build", "beta", "v1"), base: build},
		"another owner is listed": {record: count + exit("bo", "2026-11-23"), base: tomorrow, says: "is owned by bo", listed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := map[string]string{weakerFile: c.base}
			files := map[string]string{weakerFile: c.record, countsFlow: ciRunning("gragas baseline lint.json --tool standin --check")}
			got := weakerCheckedAsked(t, weakerRun{ask: namesCIFiles(t)}, files, base, bindsBaselines(t, "must"), []plugin.CompareLine{}...)
			var said []model.GateFinding
			for _, f := range got.Findings {
				if f.File == weakerFile {
					said = append(said, f)
				}
			}
			if c.says == "" {
				if len(said) > 0 {
					t.Fatalf("want no finding of the record, got %+v", said)
				}
				return
			}
			at := slices.IndexFunc(said, func(f model.GateFinding) bool { return strings.Contains(f.Msg+" "+f.Fix, c.says) })
			if at < 0 {
				t.Fatalf("no finding saying %q: %+v rows %+v", c.says, got.Findings, got.NotChecked)
			}
			if f := said[at]; f.Advisory != c.listed || !c.listed && (f.Rule != "go.ratchets.4" || !f.New) {
				t.Errorf("the finding %+v: listed %v wanted", f, c.listed)
			}
		})
	}
	t.Run("no rule binds the key", func(t *testing.T) {
		t.Parallel()
		got := weakerChecked(t, map[string]string{weakerFile: count}, map[string]string{weakerFile: count}, boundStandin(t), []plugin.CompareLine{}...)
		if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.File == weakerFile }) {
			t.Errorf("a finding of the record with no rule for it: %+v", got.Findings)
		}
	})
}

const countsFlow = ".github/workflows/ci.yml"

// namesCIFiles hands a run the shipped tier table, which names the CI files.
func namesCIFiles(t *testing.T) func(*coreapi.ProjectAsk) {
	t.Helper()
	tiers := coreapi.LoadTiers(embedded(t).Ports().Assets)
	return func(a *coreapi.ProjectAsk) { a.Tiers = tiers }
}

// ciRunning is a workflow of pull requests whose one step runs line.
func ciRunning(line string) string {
	return "on: pull_request\njobs:\n  ci:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + line + "\n"
}

// ciBlock is a workflow whose one step runs the lines.
func ciBlock(lines ...string) string {
	return strings.TrimSuffix(ciRunning("|"), "\n") + "\n          " + strings.Join(lines, "\n          ") + "\n"
}

// TestACountedToolHasItsReportHeldInCI: a record that counts a tool's old
// findings is a finding where no CI step runs gragas baseline --check for it,
// and a row where a call gragas does not read may run it.
// Risk: the counts are recorded and nothing ever holds a report to them.
func TestACountedToolHasItsReportHeldInCI(t *testing.T) {
	t.Parallel()
	const record = `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n"
	const check = "gragas baseline lint.json --check"
	for name, c := range map[string]struct {
		workflow, script string
		found, unsure    bool
		says             string
	}{
		"no CI at all":               {found: true},
		"the step":                   {workflow: ciRunning(check)},
		"a call over two lines":      {workflow: ciBlock(`gragas baseline lint.json \`, "  --tool standin --check")},
		"by a path, the tool named":  {workflow: ciRunning("./node_modules/.bin/gragas baseline lint.json --check --tool=standin")},
		"another tool's":             {workflow: ciRunning(check + " --tool other"), found: true},
		"with no --check":            {workflow: ciRunning("gragas baseline lint.json"), found: true},
		"printed only":               {workflow: ciRunning("echo " + check), found: true},
		"its failing piped away":     {workflow: ciRunning(check + " | tee log"), found: true},
		"its failing caught":         {workflow: ciRunning(check + " || true"), found: true},
		"a job that may be red":      {workflow: strings.Replace(ciRunning(check), "    steps:", "    continue-on-error: true\n    steps:", 1), found: true},
		"on a schedule alone":        {workflow: strings.Replace(ciRunning(check), "pull_request", "{schedule: [{cron: '0 0 * * *'}]}", 1), found: true},
		"a script that names it":     {workflow: ciRunning("./lint.sh"), script: check + "\n", unsure: true},
		"a script that does not":     {workflow: ciRunning("./lint.sh"), script: "lint\n", found: true},
		"another workflow is called": {workflow: "on: pull_request\njobs:\n  ci:\n    uses: acme/ci/.github/workflows/go.yml@main\n", unsure: true},
		"behind if":                  {workflow: ciRunning("if " + check + "; then echo ok; fi"), found: true, says: "at the start of a line"},
		"turned round with !":        {workflow: ciRunning("'! " + check + "'"), found: true, says: "at the start of a line"},
		"behind a condition":         {workflow: ciRunning("test -f lint.json && " + check), found: true, says: "at the start of a line"},
		"after set +e":               {workflow: ciBlock("set +e", check, "echo done"), found: true, says: "no set -e"},
		"a step with a condition":    {workflow: strings.Replace(ciRunning(check), "- run:", "- if: false\n        run:", 1), found: true, says: "its step has"},
		"filled in by the CI":        {workflow: ciRunning("gragas baseline ${{ runner.temp }}/lint.json --check"), unsure: true},
		"in a subshell":              {workflow: ciRunning("(cd web && " + check + ")"), unsure: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{weakerFile: record}
			if c.workflow != "" {
				files[countsFlow] = c.workflow
			}
			if c.script != "" {
				files["lint.sh"] = c.script
			}
			got := weakerCheckedAsked(t, weakerRun{ask: namesCIFiles(t)}, files, files, bindsBaselines(t, "must"), []plugin.CompareLine{}...)
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool {
				return strings.Contains(f.Msg, "no CI step runs gragas baseline --check")
			})
			if (at >= 0) != c.found {
				t.Errorf("a finding: %v, want %v: %+v rows %+v", at >= 0, c.found, got.Findings, got.NotChecked)
			} else if at >= 0 {
				if msg := got.Findings[at].Msg; !strings.Contains(msg, c.says) {
					t.Errorf("the finding says %q, want %q in it", msg, c.says)
				}
				if f := got.Findings[at]; f.Advisory || f.Rule != "go.ratchets.4" || !f.New {
					t.Errorf("the finding %+v: want it failing, of the rule", f)
				}
			}
			rows := rowsWith(got, "gragas baseline --check")
			if (len(rows) == 1 && rows[0].Counted) != c.unsure || !c.unsure && len(rows) > 0 {
				t.Errorf("rows %+v, want one: %v", rows, c.unsure)
			}
		})
	}
}

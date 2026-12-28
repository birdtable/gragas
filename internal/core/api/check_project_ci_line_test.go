package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ciFile is a workflow a push starts, whose one job has steps.
func ciFile(steps string) string {
	return "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n" + steps
}

// TestTheCILineIsAStepThatRunsIt: the line counts where a step of a workflow a
// change starts runs it so that its failing fails the job, and nowhere else.
// Risk: a lost CI line isn't said.
func TestTheCILineIsAStepThatRunsIt(t *testing.T) {
	t.Parallel()
	plain := "      - run: gragas check --ci\n"
	for name, c := range map[string]struct {
		files map[string]string
		held  bool
	}{
		"the plain step":            {map[string]string{wiredCI: ciFile(plain)}, true},
		"another command after &&":  {map[string]string{wiredCI: ciFile("      - run: gragas check --ci && echo done\n")}, true},
		"in a second workflow":      {map[string]string{wiredCI: ciFile("      - run: true\n"), ".github/workflows/z.yml": ciFile(plain)}, true},
		"a step's name":             {map[string]string{wiredCI: ciFile("      - name: gragas check --ci\n        run: true\n")}, false},
		"a failing let by":          {map[string]string{wiredCI: ciFile("      - run: gragas check --ci || true\n")}, false},
		"only said":                 {map[string]string{wiredCI: ciFile("      - run: echo \"gragas check --ci\"\n")}, false},
		"another command":           {map[string]string{wiredCI: ciFile("      - run: gragas check --ci --help\n")}, false},
		"without its option":        {map[string]string{wiredCI: ciFile("      - run: gragas check\n")}, false},
		"a job that never runs":     {map[string]string{wiredCI: "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    if: false\n    steps:\n" + plain}, false},
		"a job whose failing is ok": {map[string]string{wiredCI: "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    continue-on-error: true\n    steps:\n" + plain}, false},
		"no change starts it":       {map[string]string{wiredCI: "on: workflow_dispatch\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n" + plain}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := wired()
			maps.Copy(files, c.files)
			got := ofKind(wiringOf(t, files), model.GateWiringMissing)
			switch {
			case c.held && len(got) != 0:
				t.Errorf("findings = %+v, want the line there", got)
			case !c.held && (len(got) != 1 || !got[0].Fails() || !strings.HasSuffix(got[0].Fix, ": "+wiredCILine)):
				t.Errorf("findings = %+v, want one that fails, with the line to paste", got)
			}
		})
	}
}

// TestAnotherCIThanGitHubsIsNotReadForTheLine: a CI file that is no GitHub
// workflow is not judged by its text: a row names it, and it is never green.
// Risk: a comparison that wasn't made is read as green.
func TestAnotherCIThanGitHubsIsNotReadForTheLine(t *testing.T) {
	t.Parallel()
	files := wired()
	delete(files, wiredCI)
	files[".gitlab-ci.yml"] = "a:\n  script:\n    - gragas check --ci\n"
	got := wiringOf(t, files)
	rows := notKnown(got)
	if len(rows) != 1 || !strings.Contains(rows[0], ".gitlab-ci.yml") || len(ofKind(got, model.GateWiringMissing)) != 0 {
		t.Errorf("rows = %v, findings = %+v", rows, got.Findings)
	}
	for _, w := range got.Wiring {
		if w.Line == wiredCILine && w.Present && w.File == ".gitlab-ci.yml" {
			t.Errorf("the line is said there by its text: %+v", w)
		}
	}
}

// TestALineThatDoesNotCountIsSaidBesideAnUnreadCall: a job that calls another
// workflow may run the line, so the row is not red, and it still says why the
// job that names the line does not count.
func TestALineThatDoesNotCountIsSaidBesideAnUnreadCall(t *testing.T) {
	t.Parallel()
	files := wired()
	files[wiredCI] = ciFile("      - run: gragas check --ci || true\n") + "  b:\n    uses: o/r/.github/workflows/x.yml@v1\n"
	got := wiringOf(t, files)
	rows := notKnown(got)
	if len(rows) != 1 || !strings.Contains(rows[0], "another workflow") || !strings.Contains(rows[0], "so that its failing counts") ||
		len(ofKind(got, model.GateWiringMissing)) != 0 {
		t.Errorf("rows = %v, findings = %+v", rows, got.Findings)
	}
}

// sinceIndexed is sinceBase with what git tracks given apart from what is on
// disk, and with or without a history to ask.
func sinceIndexed(t *testing.T, now, index, base map[string]string, ci, history bool) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), now, "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: index, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	a.BaseRef, a.CI = "origin/main", ci
	if history {
		a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestACIFileThatCannotBeReadFailsWhereGitTracksIt: a line never there at the
// merge base and found nowhere fails where a CI file git tracks was not read,
// and is a row where the file is the person's own.
// Risk: a comparison that wasn't made is read as green.
func TestACIFileThatCannotBeReadFailsWhereGitTracksIt(t *testing.T) {
	t.Parallel()
	now, without := wired(), wired()
	now[wiredCI] = strings.Repeat("a\n", 5<<20)
	delete(without, wiredCI)
	got := ofKind(sinceIndexed(t, now, now, without, false, true), model.GateWiringMissing)
	if len(got) != 1 || !got[0].Fails() || !strings.Contains(got[0].Msg, wiredCI) || !strings.Contains(got[0].Fix, "make the CI file readable") {
		t.Errorf("tracked: %+v", got)
	}
	row := sinceIndexed(t, now, without, without, false, true)
	if len(ofKind(row, model.GateWiringMissing)) != 0 || len(notKnown(row)) != 1 {
		t.Errorf("untracked: %+v %+v", row.Findings, row.NotChecked)
	}
}

// TestACILineLostToAFileThatCannotBeReadNamesIt: the finding names the file and
// why, and does not say that there is none.
// Risk: a lost CI line isn't said.
func TestACILineLostToAFileThatCannotBeReadNamesIt(t *testing.T) {
	t.Parallel()
	now := wired()
	now[wiredCI] = strings.Repeat("a\n", 5<<20)
	got := ofKind(sinceIndexed(t, now, now, wired(), false, true), model.GateWiringMissing)
	if len(got) != 1 || !strings.Contains(got[0].Msg, wiredCI+" is larger than the read cap") || !strings.Contains(got[0].Fix, "make the CI file readable") {
		t.Errorf("findings = %+v", got)
	}
}

// TestNoHistoryInCIFails: a build that reads no history compares nothing, which
// in CI is a finding.
// Risk: a comparison that wasn't made is read as green.
func TestNoHistoryInCIFails(t *testing.T) {
	t.Parallel()
	got := ofKind(sinceIndexed(t, wired(), wired(), wired(), true, false), model.GateNotJudged)
	if len(got) != 1 || !got[0].Fails() || !strings.Contains(got[0].Msg, "reads no git history") {
		t.Errorf("findings = %+v", got)
	}
}

// TestAMergeBaseThatIsHEADIsSaid: nothing is compared there, and a row says so.
// Risk: a comparison that wasn't made is read as green.
func TestAMergeBaseThatIsHEADIsSaid(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), wired(), "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: wired(), Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: wired()}}})
	a := asked()
	a.BaseRef, a.CI = "origin/main", true
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(notCheckedWith(got, "the merge base is HEAD")) != 1 || len(ofKind(got, model.GateNotJudged)) != 0 {
		t.Errorf("rows = %+v, findings = %+v", got.NotChecked, got.Findings)
	}
}

// TestOnlyAMustRuleInForceEndsTheCheck: a finding of a should or may rule, of a
// rule on trial, or under another name of one, is listed; a must rule's and one
// of a rule the book does not have end the check.
// Risk: a rule that is advice fails a project, or a must rule is let by.
func TestOnlyAMustRuleInForceEndsTheCheck(t *testing.T) {
	t.Parallel()
	with := func(id, from, to string) string {
		return strings.Replace(rule(id, "active", "vet", "unread"), from, to, 1)
	}
	book := goRules(
		rule("go.errors.1", "active", "vet", "unread"),
		with("go.errors.2", "strength: must", "strength: should"),
		with("go.errors.3", "strength: must", "strength: may"),
		rule("go.errors.4", "trial", "vet", "unread"),
		with("go.errors.5", "strength: must\n", "strength: should\n    aliases: [go.faults.5]\n"),
	)
	want := map[string]bool{"go.errors.1": true, "go.errors.2": false, "go.errors.3": false, "go.errors.4": false,
		"go.faults.5": false, "go.nothing.9": true}
	var entries []string
	for id := range want {
		entries = append(entries, id+"|make "+id+"|Taskfile.yml|check")
	}
	got := heldOver(t, book, map[string]string{}, entries...)
	seen := map[string]bool{}
	for _, f := range ofKind(got, model.GateProjectCheckMissing) {
		seen[string(f.Rule)] = true
		if f.Fails() != want[string(f.Rule)] {
			t.Errorf("%s: fails %t, want %t", f.Rule, f.Fails(), want[string(f.Rule)])
		}
	}
	if len(seen) != len(want) {
		t.Errorf("findings of %v, want one of each rule: %+v %+v", seen, got.Findings, got.NotChecked)
	}
}

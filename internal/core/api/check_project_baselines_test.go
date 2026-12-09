package coreapi_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const baselinesFile = ".gragas/baselines.yaml"

// baselineRow is one baseline of the fixture file, with its id, count and
// zero-by.
func baselineRow(id string, count int, zeroBy string) string {
	return "  - id: " + id + "\n    rule: go.errors.1\n    tool: golangci-lint\n    count: " + strconv.Itoa(count) + "\n    owner: o\n" +
		"    zero_by: " + zeroBy + "\n    created: {who: o, when: 2026-01-01}\n    last_counted: {who: o, when: 2026-11-01}\n"
}

func baselinesOf(rows ...string) string { return "format: 1\nbaselines:\n" + strings.Join(rows, "") }

// baselinedCheck checks a project whose baselines file holds now, and whose
// merge base of origin/main and HEAD holds base ("" leaves the file out of
// the base), read the way CheckProjectAt reads it, with today the date of the
// run. git says whether the run has the history at all.
func baselinedCheck(t *testing.T, day, now, base string, git bool) model.ProjectCheck {
	t.Helper()
	files := map[string]string{baselinesFile: now, "Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	atBase := map[string]string{"Taskfile.yml": taskfileWith}
	if base != "" {
		atBase[baselinesFile] = base
	}
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: atBase}}})
	names := coreapi.ProjectNames{Baselines: baselinesFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the baselines file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	a.Today = func() string { return day }
	if git {
		a.BaseRef = "origin/main"
		a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// baselineFindings are the baseline findings of got, each as its kind and
// entity.
func baselineFindings(got model.ProjectCheck) []string {
	var out []string
	for _, f := range got.Findings {
		if f.Kind == model.GateBaselineGrown || f.Kind == model.GateBaselinePastZeroBy {
			if f.File != baselinesFile {
				out = append(out, "a finding in "+f.File)
			}
			out = append(out, string(f.Kind)+" "+f.Entity)
		}
	}
	return out
}

// growthRows are the rows of got that say the growth was not checked.
func growthRows(got model.ProjectCheck) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "whether a baseline grew") {
			out = append(out, n)
		}
	}
	return out
}

// TestCheckFindsAGrownBaselineAndOnePastItsZeroBy: each baseline fact has
// its plant and its clean control. A count above the one the merge base holds
// for the same id is grown; the same count, a smaller one, or an id the base
// does not hold is not, nor is a file the base lacks. A count past its zero-by
// is a finding; one on or before it, or a count of 0, is not. The check still
// ends done.
// Planted failure: a grown count or one past its zero-by is passed over, or a
// shrunk, new or cleared baseline is reported.
func TestCheckFindsAGrownBaselineAndOnePastItsZeroBy(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, now, base string
		want            []string
	}{
		{"grown", baselinesOf(baselineRow("b-1", 5, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")),
			[]string{"baseline-grown baseline b-1"}},
		{"the same", baselinesOf(baselineRow("b-1", 4, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")), nil},
		{"shrunk", baselinesOf(baselineRow("b-1", 3, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")), nil},
		{"new since the base", baselinesOf(baselineRow("b-2", 9, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")), nil},
		{"no file at the base", baselinesOf(baselineRow("b-1", 9, "2027-06-01")), "", nil},
		{"past its zero-by", baselinesOf(baselineRow("b-1", 2, "2026-11-21")), baselinesOf(baselineRow("b-1", 2, "2026-11-21")),
			[]string{"baseline-past-zero-by baseline b-1"}},
		{"zero-by today", baselinesOf(baselineRow("b-1", 2, "2026-11-22")), baselinesOf(baselineRow("b-1", 2, "2026-11-22")), nil},
		{"cleared past its zero-by", baselinesOf(baselineRow("b-1", 0, "2026-01-01")), baselinesOf(baselineRow("b-1", 0, "2026-01-01")), nil},
		{"grown and past its zero-by", baselinesOf(baselineRow("b-1", 3, "2026-01-01")), baselinesOf(baselineRow("b-1", 2, "2026-01-01")),
			[]string{"baseline-past-zero-by baseline b-1", "baseline-grown baseline b-1"}},
	} {
		got := baselinedCheck(t, "2026-11-22", c.now, c.base, true)
		if kinds := baselineFindings(got); !slices.Equal(kinds, c.want) {
			t.Errorf("%s: baseline findings %q, want %q", c.name, kinds, c.want)
		}
		if rows := growthRows(got); len(rows) != 0 {
			t.Errorf("%s: growth rows %+v, want none", c.name, rows)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
}

// TestAGrownBaselineNamesItsCounts: the finding names the id, the rule, the
// tool and both counts, and ends the run only when --fail-on names its kind.
func TestAGrownBaselineNamesItsCounts(t *testing.T) {
	t.Parallel()
	got := baselinedCheck(t, "2026-11-22", baselinesOf(baselineRow("b-1", 7, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")), true)
	f := ofKind(got, model.GateBaselineGrown)
	if len(f) != 1 {
		t.Fatalf("grown findings %+v", got.Findings)
	}
	for _, say := range []string{"b-1", "go.errors.1", "golangci-lint", "from 4", "to 7"} {
		if !strings.Contains(f[0].Msg, say) {
			t.Errorf("the finding %q does not say %q", f[0].Msg, say)
		}
	}
	if got.FailOn(nil) || !got.FailOn([]model.GateKind{model.GateBaselineGrown}) || got.FailOn([]model.GateKind{model.GateBaselinePastZeroBy}) {
		t.Error("a grown baseline ends the run other than when --fail-on names baseline-grown")
	}
}

// TestBaselineGrowthNotCheckedIsARow: with no git, no base ref, or a base
// file that the reader refuses, the growth is not judged; one row says why
// and names no tool, and the check still ends done. With no date, the zero-by
// is not judged, and a row says so.
// Planted failure: growth that could not be judged passes in silence, or
// ends the run not ready.
func TestBaselineGrowthNotCheckedIsARow(t *testing.T) {
	t.Parallel()
	grown, was := baselinesOf(baselineRow("b-1", 5, "2026-01-01")), baselinesOf(baselineRow("b-1", 4, "2026-01-01"))
	for _, c := range []struct {
		name, day, base string
		git             bool
		says            string
	}{
		{"no git", "2026-11-22", was, false, "this build reads no git history"},
		{"a refused base file", "2026-11-22", "format: 1\nbaselines: [{id: b-1}]\n", true, "at the merge base"},
	} {
		got := baselinedCheck(t, c.day, grown, c.base, c.git)
		rows := growthRows(got)
		if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, c.says) {
			t.Errorf("%s: growth rows %+v, want one saying %q", c.name, rows, c.says)
		}
		if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Kind == model.GateBaselineGrown }) {
			t.Errorf("%s: a growth finding with no base read", c.name)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
	got := baselinedCheck(t, "", grown, was, true)
	if kinds := baselineFindings(got); !slices.Equal(kinds, []string{"baseline-grown baseline b-1"}) {
		t.Errorf("with no date: findings %q, want the growth alone", kinds)
	}
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return n.Tool == "" && strings.Contains(n.Msg, "zero-by of 1 baseline was not checked")
	}) {
		t.Errorf("with no date: rows %+v lack the zero-by row", got.NotChecked)
	}
}

// TestCheckWritesNoBaselineFile: the check reads the baselines file and
// writes nothing, whatever it finds.
func TestCheckWritesNoBaselineFile(t *testing.T) {
	t.Parallel()
	files := map[string]string{baselinesFile: baselinesOf(baselineRow("b-1", 5, "2026-01-01")), "Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	names := coreapi.ProjectNames{Baselines: baselinesFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatal(err)
	}
	a := asked()
	a.Files = names
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the check wrote %d files", len(w.Writes))
	}
}

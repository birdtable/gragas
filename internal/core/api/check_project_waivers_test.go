package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const waiversFile = ".gragas/waivers.jsonl"

// waiverPath is the path each fixture waiver covers; no finding may say it.
const waiverPath = "internal/secret/plan.go"

// waiverRow is one waiver of the fixture file, with its id, state, expiry
// and suppression ("" leaves the field out).
func waiverRow(id, state, expiry, suppression string) string {
	r := "  - id: " + id + "\n    rule: go.errors.1\n    path: " + waiverPath + "\n    reason: Why.\n    kind: legacy\n    owner: o\n" +
		"    expiry: " + expiry + "\n    created: {who: o, when: 2026-01-01}\n    state: " + state + "\n"
	if suppression != "" {
		r += "    suppression: \"" + suppression + "\"\n"
	}
	if state == "closed" {
		r += "    closed: {who: o, when: 2026-11-01, why: by-hand}\n"
	}
	return r
}

// waivedCheck checks a project whose waivers file holds rows, read the way
// CheckProjectAt reads it, with today the date of the run.
func waivedCheck(t *testing.T, day string, rows ...string) model.ProjectCheck {
	t.Helper()
	var lines strings.Builder
	for _, row := range rows {
		lines.WriteString(jsonLine("format: 1\n" + strings.ReplaceAll(strings.TrimPrefix(row, "  - "), "\n    ", "\n")))
	}
	files := map[string]string{waiversFile: lines.String(), "Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	names := coreapi.ProjectNames{Waivers: waiversFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the waivers file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	a.Today = func() string { return day }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, waiverPath) || strings.Contains(f.Fix, waiverPath) || strings.Contains(f.Entity, waiverPath) {
			t.Errorf("a finding says the waiver's path: %+v", f)
		}
	}
	return got
}

// waiverKinds are the waiver findings of got, each as its kind and entity.
func waiverKinds(got model.ProjectCheck) []string {
	var out []string
	for _, f := range got.Findings {
		if slices.Contains([]model.GateKind{model.GateExpiredWaiver, model.GateOrphanedWaiver, model.GateWaiverSuppression}, f.Kind) {
			if f.File != waiversFile {
				out = append(out, "a finding in "+f.File)
			}
			out = append(out, string(f.Kind)+" "+f.Entity)
		}
	}
	return out
}

// TestCheckFindsWhatAWaiverSaysOfItself: each waiver fact has its plant and
// its clean control. An expiry before today, or the state expired, is an
// expired waiver; an expiry on or after today is none. An orphaned waiver is
// a finding of its own; a closed one is a record, whatever its expiry or its
// suppression. A suppression text without the waiver's id, or with it only
// inside a longer id, is a finding; one that carries it, or none at all, is
// not. No finding says the waiver's path.
// Planted failure: an expired, orphaned or untraceable waiver is passed over,
// or a closed or current one is reported.
func TestCheckFindsWhatAWaiverSaysOfItself(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, row string
		want      []string
	}{
		{"past its expiry", waiverRow("w-1", "active", "2026-11-21", ""), []string{"expired-waiver waiver w-1"}},
		{"expires today", waiverRow("w-1", "active", "2026-11-22", ""), nil},
		{"expires later", waiverRow("w-1", "active", "2027-01-01", ""), nil},
		{"written as expired", waiverRow("w-1", "expired", "2027-01-01", ""), []string{"expired-waiver waiver w-1"}},
		{"orphaned", waiverRow("w-1", "orphaned", "2027-01-01", ""), []string{"orphaned-waiver waiver w-1"}},
		{"closed, past its expiry, untraceable", waiverRow("w-1", "closed", "2026-01-01", "nolint:errcheck"), nil},
		{"a suppression without the id", waiverRow("w-1", "active", "2027-01-01", "nolint:errcheck // legacy"), []string{"waiver-suppression waiver w-1"}},
		{"the id only inside a longer one", waiverRow("w-1", "active", "2027-01-01", "nolint:errcheck // w-12"), []string{"waiver-suppression waiver w-1"}},
		{"a suppression that carries the id", waiverRow("w-1", "active", "2027-01-01", "nolint:errcheck // w-1"), nil},
		{"two facts of one waiver", waiverRow("w-1", "orphaned", "2027-01-01", "nolint:errcheck"),
			[]string{"orphaned-waiver waiver w-1", "waiver-suppression waiver w-1"}},
	} {
		got := waivedCheck(t, "2026-11-22", c.row)
		if kinds := waiverKinds(got); !slices.Equal(kinds, c.want) {
			t.Errorf("%s: waiver findings %q, want %q", c.name, kinds, c.want)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done: %+v", c.name, got.Word(), got.NotChecked)
		}
	}
}

// TestAnExpiredWaiverEndsTheRunOnlyWhenFailOnNamesIt: an expired waiver is a
// finding, and the check still ends done; only a --fail-on that names its kind
// makes it end the run, and one that names another kind leaves it done.
// Planted failure: an expired waiver ends the run on its own, or --fail-on
// expired-waiver passes it by.
func TestAnExpiredWaiverEndsTheRunOnlyWhenFailOnNamesIt(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "2026-11-22", waiverRow("w-1", "active", "2026-11-01", ""))
	if got.Word() != model.Done || got.FailOn(nil) {
		t.Fatalf("an expired waiver alone ends %q, failing %v; want done", got.Word(), got.FailOn(nil))
	}
	if !got.FailOn([]model.GateKind{model.GateExpiredWaiver}) {
		t.Error("--fail-on expired-waiver passes an expired waiver by")
	}
	if got.FailOn([]model.GateKind{model.GateOrphanedWaiver, model.GateWaiverSuppression}) {
		t.Error("--fail-on of the other waiver kinds ends the run on an expired waiver")
	}
	if f := ofKind(got, model.GateExpiredWaiver); len(f) != 1 || !strings.Contains(f[0].Msg, "go.errors.1") || !strings.Contains(f[0].Msg, "2026-11-01") {
		t.Errorf("the finding %+v does not name the rule and the expiry", f)
	}
}

// TestAWaiverExpiryWithNoDateIsARow: with no date for the run, the expiry of
// an active waiver is not judged; a row says so and names no tool, so the
// check still ends done. A waiver written as expired or orphaned is still a
// finding, since its state needs no date.
// Planted failure: with no date, every active waiver is called expired, or
// none is and nothing says the expiry went unchecked.
func TestAWaiverExpiryWithNoDateIsARow(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "", waiverRow("w-1", "active", "2026-01-01", ""), waiverRow("w-2", "active", "2026-01-01", ""),
		waiverRow("w-3", "expired", "2026-01-01", ""))
	if kinds := waiverKinds(got); !slices.Equal(kinds, []string{"expired-waiver waiver w-3"}) {
		t.Errorf("with no date: waiver findings %q", kinds)
	}
	rows := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.Contains(n.Msg, "active waiver") })
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, "2 active waivers") {
		t.Errorf("with no date: rows %+v, want one of the 2 active waivers naming no tool", got.NotChecked)
	}
	if got.Word() != model.Done {
		t.Errorf("with no date the check ends %q, want done", got.Word())
	}
}

// TestCheckWithNoWaiversFileSaysNothingOfWaivers: a project with no waivers
// file, or one asked of no waivers name, has no waiver finding.
func TestCheckWithNoWaiversFileSaysNothingOfWaivers(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{}, "go")
	a := asked()
	a.Files = coreapi.ProjectNames{Waivers: waiversFile}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if kinds := waiverKinds(got); len(kinds) != 0 {
		t.Errorf("no waivers file: findings %q", kinds)
	}
}

// TestTheWaiverFindingsAreAsCommitted: an orphaned waiver and one whose
// suppression text does not carry its id give the words committed for them.
// The golden is written only with -update by a person who reads the diff.
// Risk: the words a person acts on change and nobody reads the change.
func TestTheWaiverFindingsAreAsCommitted(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "2026-11-22", waiverRow("w-1", "orphaned", "2027-01-01", ""),
		waiverRow("w-2", "active", "2027-01-01", "nolint:errcheck // legacy"))
	var waivers model.ProjectCheck
	for _, f := range got.Findings {
		if f.File == waiversFile {
			waivers.Findings = append(waivers.Findings, f)
		}
	}
	configtest.Golden(t, "check-waivers.golden", []byte(listed(waivers)))
}

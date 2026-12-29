package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

const waiversFile = ".gragas/waivers.jsonl"

// waiverPath is the folder each fixture skip covers; no finding may say it.
const waiverPath = "internal/secret"

// skipAt is a skip of rule with its until, over path unless that is the whole
// project.
func skipAt(rule, path, until string) model.Skip {
	s := model.Skip{Rule: rule, Reason: "Why.", Owner: "o", Until: until}
	if path != "." {
		s.In = []string{path}
	}
	return s
}

// waivedCheck checks a project whose pin holds skips, each on its own line
// from line 3, with today the date of the run.
func waivedCheck(t *testing.T, day string, skips ...model.Skip) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint"), rule("go.errors.2", "retired", "task", "lint")),
		map[string]string{"Taskfile.yml": taskfileWith, waiverPath: "x\n"}, "go")
	for i, s := range skips {
		s.Line = 3 + i
		l.Pin.Skips = append(l.Pin.Skips, s)
	}
	a := asked()
	a.Today = func() string { return day }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, waiverPath) || strings.Contains(f.Fix, waiverPath) || strings.Contains(f.Entity, waiverPath) {
			t.Errorf("a finding says the skip's folder: %+v", f)
		}
	}
	return got
}

// waiverKinds are the waiver findings of got, each as its kind and entity.
func waiverKinds(got model.ProjectCheck) []string {
	var out []string
	for _, f := range got.Findings {
		if slices.Contains([]model.GateKind{model.GateExpiredWaiver, model.GateOrphanedWaiver, model.GateWaiverSuppression}, f.Kind) {
			if f.File != ".gragas/pin.json" || f.Line < 3 {
				out = append(out, "a finding in "+f.File)
			}
			out = append(out, string(f.Kind)+" "+f.Entity)
		}
	}
	return out
}

// TestCheckFindsWhatAWaiverSaysOfItself: each skip fact has its plant and its
// clean control. An until before today is an expired waiver; one on or after
// today is none, and neither is a skip with no until. A skip of a rule the
// release does not hold is orphaned, and one of a retired rule is none,
// whatever its until. No finding says the skip's folder.
// Planted failure: an expired or orphaned skip is passed over, or a current
// one is reported.
func TestCheckFindsWhatAWaiverSaysOfItself(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		skip model.Skip
		want []string
	}{
		{"past its until", skipAt("go.errors.1", waiverPath, "2026-11-21"), []string{"expired-waiver skip of go.errors.1"}},
		{"ends today", skipAt("go.errors.1", waiverPath, "2026-11-22"), nil},
		{"ends later", skipAt("go.errors.1", waiverPath, "2027-01-01"), nil},
		{"no until", skipAt("go.errors.1", waiverPath, ""), nil},
		{"a rule not held", skipAt("go.errors.9", waiverPath, "2027-01-01"), []string{"orphaned-waiver skip of go.errors.9"}},
		{"a retired rule, past its until", skipAt("go.errors.2", waiverPath, "2026-01-01"), nil},
	} {
		got := waivedCheck(t, "2026-11-22", c.skip)
		if kinds := waiverKinds(got); !slices.Equal(kinds, c.want) {
			t.Errorf("%s: waiver findings %q, want %q", c.name, kinds, c.want)
		}
		if word := endsOn(c.want); got.Word() != word {
			t.Errorf("%s: the check ends %q, want %q: %+v", c.name, got.Word(), word, got.NotChecked)
		}
	}
}

// TestAnExpiredWaiverFailsTheCheck: an expired waiver is a finding the check
// ends on. Planted failure: an expired waiver is listed and the check ends
// done.
func TestAnExpiredWaiverFailsTheCheck(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "2026-11-22", skipAt("go.errors.1", waiverPath, "2026-11-01"))
	if got.Word() != model.Findings || !failsOn(got, []model.GateKind{model.GateExpiredWaiver}) {
		t.Errorf("an expired waiver alone ends %q, want findings", got.Word())
	}
	if failsOn(got, []model.GateKind{model.GateOrphanedWaiver, model.GateWaiverSuppression}) {
		t.Error("the run ends on another waiver kind than the expired one")
	}
	if f := ofKind(got, model.GateExpiredWaiver); len(f) != 1 || !strings.Contains(f[0].Msg, "go.errors.1") || !strings.Contains(f[0].Msg, "2026-11-01") {
		t.Errorf("the finding %+v does not name the rule and the until", f)
	}
}

// TestAWaiverExpiryWithNoDateIsARow: with no date for the run, no until is
// judged; a row says so and names no tool, so the check still ends done. A
// skip of a rule not held is still a finding, since that needs no date.
// Planted failure: with no date, every skip with an until is called expired,
// or none is and nothing says the until went unchecked.
func TestAWaiverExpiryWithNoDateIsARow(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "", skipAt("go.errors.1", waiverPath, "2026-01-01"), skipAt("go.errors.1", ".", "2026-01-01"),
		skipAt("go.errors.9", waiverPath, "2026-01-01"))
	if kinds := waiverKinds(got); !slices.Equal(kinds, []string{"orphaned-waiver skip of go.errors.9"}) {
		t.Errorf("with no date: waiver findings %q", kinds)
	}
	rows := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.Contains(n.Msg, "the until of") })
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, "2 skips") {
		t.Errorf("with no date: rows %+v, want one of the 2 skips naming no tool", got.NotChecked)
	}
	if got.Word() != model.Findings {
		t.Errorf("with no date the check ends %q, want findings on the orphaned one", got.Word())
	}
}

// TestCheckWithNoWaiversFileSaysNothingOfWaivers: a project with no skip and no
// waivers file, asked of the waivers name, has no waiver finding and no finding
// of an unread record.
func TestCheckWithNoWaiversFileSaysNothingOfWaivers(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{}, "go")
	a := asked()
	a.Files = coreapi.ProjectNames{Waivers: waiversFile}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if kinds := waiverKinds(got); len(kinds) != 0 || len(ofKind(got, model.GateUnreadRecord)) != 0 {
		t.Errorf("no waivers file: findings %q, %+v", kinds, got.Findings)
	}
}

// TestAWaiversFileWaivesNothing: a project with a waivers file and no skip gets
// both the finding of the file that is not read and the rule's own finding.
// Planted failure: the file is passed over in silence, or a line of it still
// waives the rule.
func TestAWaiversFileWaivesNothing(t *testing.T) {
	t.Parallel()
	line := `{"expiry":"2027-01-01","format":1,"id":"w-1","path":".","reason":"Why.","rule":"go.errors.1","state":"active"}` + "\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")),
		map[string]string{"Taskfile.yml": taskfileWith, waiversFile: line}, "go")
	a := asked()
	a.Files = coreapi.ProjectNames{Waivers: waiversFile}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateUnreadRecord); len(f) != 1 || f[0].File != waiversFile || !strings.Contains(f[0].Fix, "skip in .gragas/pin.json") ||
		!strings.HasSuffix(f[0].Fix, ", and delete "+waiversFile) {
		t.Errorf("the unread file's findings are %+v", f)
	}
	if f := ofKind(got, model.GateToolConfig); len(f) != 1 || !strings.Contains(f[0].Msg, "no task gate") {
		t.Errorf("the rule's findings are %+v, want its own", f)
	}
}

// TestTheWaiverFindingsAreAsCommitted: a skip of a rule the release does not
// hold and one past its until give the words committed for them. The golden is
// written only with -update by a person who reads the diff.
// Risk: the words a person acts on change and nobody reads the change.
func TestTheWaiverFindingsAreAsCommitted(t *testing.T) {
	t.Parallel()
	got := waivedCheck(t, "2026-11-22", skipAt("go.errors.9", waiverPath, "2027-01-01"),
		skipAt("go.errors.1", waiverPath, "2026-11-01"))
	var waivers model.ProjectCheck
	for _, f := range got.Findings {
		if f.File == ".gragas/pin.json" {
			waivers.Findings = append(waivers.Findings, f)
		}
	}
	configtest.Golden(t, "check-waivers.golden", []byte(listed(waivers)))
}

// pinSkipping is pin with one line of skip: rule, left out in the folder or
// file in until that day.
func pinSkipping(pin, rule, in, until string) string {
	i := strings.LastIndex(pin, "}")
	return pin[:i] + fmt.Sprintf(`,"skip":[{"rule":%q,"in":[%q],"until":%q,"reason":"Why.","owner":"o"}]`, rule, in, until) + pin[i:]
}

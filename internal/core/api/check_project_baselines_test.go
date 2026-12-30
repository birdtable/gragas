package coreapi_test

import (
	"path"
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

const baselinesFile = ".gragas/baselines.json"

// baselineRow is one baseline of the fixture file, with its id, count and
// zero-by.
func baselineRow(id string, count int, zeroBy string) string {
	return baselineFor(id, "go.errors.1", "golangci-lint", count, zeroBy)
}

// baselineFor is one baseline of the fixture file for a rule and a tool.
func baselineFor(id, rule, tool string, count int, zeroBy string) string {
	return "  - id: " + id + "\n    rule: " + rule + "\n    tool: " + tool + "\n    count: " + strconv.Itoa(count) + "\n    owner: o\n" +
		"    zero_by: " + zeroBy + "\n    created: {who: o, when: 2026-01-01}\n    last_counted: {who: o, when: 2026-11-01}\n"
}

func baselinesOf(rows ...string) string {
	return jsonLine("format: 1\nbaselines:\n" + strings.Join(rows, ""))
}

// linkAtBase as base makes the baselines path a symbolic link at the base.
const linkAtBase = "a symbolic link"

// linkAboveBase as base makes the baselines file's folder a symbolic link at
// the base.
const linkAboveBase = "a symbolic link above"

// baselinedCheck checks a project whose baselines file holds now, and whose
// merge base of origin/main and HEAD holds base ("" leaves the file out of
// the base), read the way CheckProjectAt reads it, with today the date of the
// run. git says whether the run has the history at all.
func baselinedCheck(t *testing.T, day, now, base string, git bool) model.ProjectCheck {
	t.Helper()
	return baselinedUnder(t, nil, day, now, base, git)
}

// baselinedUnder is baselinedCheck with more rules in the book.
func baselinedUnder(t *testing.T, more []model.Rule, day, now, base string, git bool) model.ProjectCheck {
	t.Helper()
	files := map[string]string{baselinesFile: now, "Taskfile.yml": taskfileWith}
	w, l := projectOf(t, append(goRules(rule("go.errors.1", "active", "task", "lint")), more...), files, "go")
	atBase := map[string]string{"Taskfile.yml": taskfileWith}
	baseLinks := map[string]string{}
	switch base {
	case "":
	case linkAtBase:
		baseLinks[baselinesFile] = "elsewhere.yaml"
	case linkAboveBase:
		baseLinks[path.Dir(baselinesFile)] = "elsewhere"
	default:
		atBase[baselinesFile] = base
	}
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: atBase, Links: baseLinks}}})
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
// does not hold for a tool it held none for is not, nor is a file the base
// lacks. A count past its zero-by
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
		{"new since the base", baselinesOf(baselineFor("b-2", "go.errors.1", "staticcheck", 9, "2027-06-01")), baselinesOf(baselineRow("b-1", 4, "2027-06-01")), nil},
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
		// a base with no file at all is said, since no count was compared
		wantRows := 0
		if c.base == "" {
			wantRows = 1
		}
		if rows := growthRows(got); len(rows) != wantRows || wantRows == 1 && !strings.HasSuffix(rows[0].Msg, "the base has no baselines, so no count was compared") {
			t.Errorf("%s: growth rows %+v, want %d", c.name, rows, wantRows)
		}
		if word := endsOn(c.want); got.Word() != word {
			t.Errorf("%s: the check ends %q, want %q", c.name, got.Word(), word)
		}
	}
}

// TestAGrownBaselineNamesItsCounts: the finding names the id, the rule, the
// tool and both counts, and fails the check.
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
	if got.Word() != model.Findings || !failsOn(got, []model.GateKind{model.GateBaselineGrown}) || failsOn(got, []model.GateKind{model.GateBaselinePastZeroBy}) {
		t.Errorf("a grown baseline ends %q, want findings on baseline-grown alone", got.Word())
	}
}

// TestANewIDIsNoWayAroundTheRatchet: a baseline the merge base lacks is
// judged with the others of its rule and tool. The ids new at the head, taken
// together, are grown when they count more than the ids the base held for the
// same rule and tool that are gone at the head; an id both sides hold is
// judged by its own count and in neither sum. A new id with no gone one of its
// rule and tool is new.
// Planted failure: a baseline removed and written again, or split, at a
// higher count passes, or one written again at the same or a lower count, or
// for another rule or tool, is reported.
func TestANewIDIsNoWayAroundTheRatchet(t *testing.T) {
	t.Parallel()
	was := baselineRow("b-1", 10, "2027-06-01")
	for _, c := range []struct {
		name      string
		now, base []string
		want      []string
	}{
		{"written again higher", []string{baselineRow("b-2", 11, "2027-06-01")}, []string{was}, []string{"baseline-grown baseline b-2"}},
		{"written again the same", []string{baselineRow("b-2", 10, "2027-06-01")}, []string{was}, nil},
		{"written again lower", []string{baselineRow("b-2", 9, "2027-06-01")}, []string{was}, nil},
		{"split higher", []string{baselineRow("b-2", 6, "2027-06-01"), baselineRow("b-3", 6, "2027-06-01")}, []string{was},
			[]string{"baseline-grown baselines b-2, b-3"}},
		{"split the same", []string{baselineRow("b-2", 5, "2027-06-01"), baselineRow("b-3", 5, "2027-06-01")}, []string{was}, nil},
		{"two gone, one written again", []string{baselineRow("b-3", 12, "2027-06-01")},
			[]string{was, baselineRow("b-2", 2, "2027-06-01")}, nil},
		{"for another tool", []string{baselineFor("b-2", "go.errors.1", "staticcheck", 12, "2027-06-01")}, []string{was}, nil},
		{"for another rule", []string{baselineFor("b-2", "go.errors.2", "golangci-lint", 12, "2027-06-01")}, []string{was}, nil},
		{"a kept id is not new", []string{baselineRow("b-2", 4, "2027-06-01"), was},
			[]string{was, baselineRow("b-9", 5, "2027-06-01")}, nil},
		{"a kept id is not gone", []string{baselineRow("b-5", 7, "2027-06-01"), baselineRow("b-2", 6, "2027-06-01")},
			[]string{baselineRow("b-9", 3, "2027-06-01"), baselineRow("b-5", 7, "2027-06-01")}, []string{"baseline-grown baseline b-2"}},
	} {
		got := baselinedCheck(t, "2026-11-22", baselinesOf(c.now...), baselinesOf(c.base...), true)
		if kinds := baselineFindings(got); !slices.Equal(kinds, c.want) {
			t.Errorf("%s: baseline findings %q, want %q", c.name, kinds, c.want)
		}
		if word := endsOn(c.want); got.Word() != word {
			t.Errorf("%s: the check ends %q, want %q", c.name, got.Word(), word)
		}
	}
}

// TestAGrowthAcrossIDsNamesEveryID: the finding names the ids on both sides,
// the rule, the tool and both counts, since a reviewer may not read them.
func TestAGrowthAcrossIDsNamesEveryID(t *testing.T) {
	t.Parallel()
	got := baselinedCheck(t, "2026-11-22",
		baselinesOf(baselineRow("b-3", 6, "2027-06-01"), baselineRow("b-4", 6, "2027-06-01")),
		baselinesOf(baselineRow("b-1", 7, "2027-06-01"), baselineRow("b-2", 3, "2027-06-01")), true)
	f := ofKind(got, model.GateBaselineGrown)
	if len(f) != 1 {
		t.Fatalf("grown findings %+v", got.Findings)
	}
	for _, say := range []string{"b-3, b-4", "b-1, b-2", "go.errors.1", "golangci-lint", "count 12", "the 10"} {
		if !strings.Contains(f[0].Msg, say) {
			t.Errorf("the finding %q does not say %q", f[0].Msg, say)
		}
	}
}

// TestAToolsOwnBaselineFileIsARow: in a check that reads no plugin, a baseline
// that points at the tool's own baseline file (S60) gets a row naming the file
// and the baseline, since nothing says how to count it; the row names no
// tool, so the check still ends done, and the record's own count is still
// ratcheted.
// Planted failure: the tool's file passes in silence as counted, or its row
// leaves the file out.
func TestAToolsOwnBaselineFileIsARow(t *testing.T) {
	t.Parallel()
	pointer := "    tool_file: .golangci-baseline.json\n"
	got := baselinedCheck(t, "2026-11-22", baselinesOf(baselineRow("b-1", 5, "2027-06-01")+pointer),
		baselinesOf(baselineRow("b-1", 4, "2027-06-01")+pointer), true)
	var rows []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "baseline file that baseline") {
			rows = append(rows, n)
		}
	}
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, ".golangci-baseline.json") || !strings.Contains(rows[0].Msg, "baseline b-1") {
		t.Errorf("tool file rows %+v, want one naming .golangci-baseline.json and baseline b-1", rows)
	}
	if kinds := baselineFindings(got); !slices.Equal(kinds, []string{"baseline-grown baseline b-1"}) {
		t.Errorf("findings %q, want the record's own growth", kinds)
	}
	if got.Word() != model.Findings {
		t.Errorf("the check ends %q, want findings on the growth", got.Word())
	}
	clean := baselinedCheck(t, "2026-11-22", baselinesOf(baselineRow("b-1", 4, "2027-06-01")), "", true)
	if slices.ContainsFunc(clean.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "baseline file that baseline") }) {
		t.Errorf("a baseline with no tool file has a tool file row: %+v", clean.NotChecked)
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
		{"a refused base file", "2026-11-22", jsonLine("format: 1\nbaselines: [{id: b-1}]\n"), true, "at the merge base"},
	} {
		got := baselinedCheck(t, c.day, grown, c.base, c.git)
		rows := growthRows(got)
		if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, c.says) {
			t.Errorf("%s: growth rows %+v, want one saying %q", c.name, rows, c.says)
		}
		if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Kind == model.GateBaselineGrown }) {
			t.Errorf("%s: a growth finding with no base read", c.name)
		}
		// the row past its zero-by is a finding of its own, which fails the check
		if got.Word() != model.Findings || !failsOn(got, []model.GateKind{model.GateBaselinePastZeroBy}) {
			t.Errorf("%s: the check ends %q, want findings past the zero-by: %+v", c.name, got.Word(), got.Findings)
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
// writes nothing, whatever it finds, neither it nor the tool's own file a
// baseline points at.
func TestCheckWritesNoBaselineFile(t *testing.T) {
	t.Parallel()
	files := map[string]string{baselinesFile: baselinesOf(baselineRow("b-1", 5, "2026-01-01") + "    tool_file: .golangci-baseline.json\n"),
		".golangci-baseline.json": "{}\n", "Taskfile.yml": taskfileWith}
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

// ratchetRule is a rule of the given strength bound to the baselines key.
func ratchetRule(strength model.Strength) []model.Rule {
	return []model.Rule{changed(rule("go.errors.4", "active", "gragas", "baselines"), func(r *model.Rule) { r.Strength = strength })}
}

// TestTheBaselinesKeyGoesOnEachBaselineFinding: a baseline grown, one past its
// zero-by and one with no ticket each carry the rule that binds the baselines
// key, and none where no rule does. A file written before baselines named a
// ticket is read; its finding fails the run only under a must rule. One that
// counts nothing, or names a ticket, has no ticket finding.
func TestTheBaselinesKeyGoesOnEachBaselineFinding(t *testing.T) {
	t.Parallel()
	ticket := "    ticket: acme/api#12\n"
	old := baselinesOf(baselineRow("b-1", 5, "2027-06-01"))
	for _, c := range []struct {
		name  string
		rules []model.Rule
		rule  model.RuleID
		fails bool
	}{
		{"not bound", nil, "", false},
		{"a should rule", ratchetRule(model.Should), "go.errors.4", false},
		{"a must rule", ratchetRule(model.Must), "go.errors.4", true},
	} {
		got := baselinedUnder(t, c.rules, "2026-11-22",
			baselinesOf(baselineRow("b-1", 5, "2026-01-01")), baselinesOf(baselineRow("b-1", 4, "2026-01-01")), true)
		for _, k := range []model.GateKind{model.GateBaselineGrown, model.GateBaselinePastZeroBy, model.GateBaselineNoTicket} {
			if f := ofKind(got, k); len(f) != 1 || f[0].Rule != c.rule {
				t.Errorf("%s: %s findings %+v, want one under rule %q", c.name, k, f, c.rule)
			}
		}
		alone := baselinedUnder(t, c.rules, "2026-11-22", old, old, true)
		f := ofKind(alone, model.GateBaselineNoTicket)
		if len(f) != 1 || f[0].Fails() != c.fails || !strings.Contains(f[0].Msg, "names no ticket") {
			t.Errorf("%s: no-ticket findings %+v, want one that fails: %v", c.name, f, c.fails)
		}
		want := model.Done
		if c.fails {
			want = model.Findings
		}
		if alone.Word() != want {
			t.Errorf("%s: the check ends %q, want %q: %+v", c.name, alone.Word(), want, alone.Findings)
		}
		for _, quiet := range []string{
			baselinesOf(baselineRow("b-1", 5, "2027-06-01") + ticket),
			baselinesOf(baselineRow("b-1", 0, "2027-06-01")),
		} {
			if f := ofKind(baselinedUnder(t, c.rules, "2026-11-22", quiet, quiet, true), model.GateBaselineNoTicket); len(f) != 0 {
				t.Errorf("%s: no-ticket findings %+v on %s", c.name, f, quiet)
			}
		}
	}
}

// TestBaselinesNotJudgedAreSaidUnderTheKey: with a rule on the baselines key,
// a row for what could not be judged names the key, counted under a must rule,
// and no row says that no check judges the key.
func TestBaselinesNotJudgedAreSaidUnderTheKey(t *testing.T) {
	t.Parallel()
	now := baselinesOf(baselineRow("b-1", 4, "2027-06-01") + "    tool_file: .golangci-baseline.json\n")
	for _, git := range []bool{true, false} {
		got := baselinedUnder(t, ratchetRule(model.Must), "", now, now, git)
		var keyed []string
		for _, n := range got.NotChecked {
			if strings.Contains(n.Msg, "binds the baselines key") {
				t.Errorf("git %v: row %q", git, n.Msg)
			}
			if strings.Contains(n.Msg, "gragas baselines") {
				if !n.Counted {
					t.Errorf("git %v: the row %q of a must rule is not counted", git, n.Msg)
				}
				keyed = append(keyed, n.Msg)
			}
		}
		says := []string{"zero-by of 1 baseline", "baseline file that baseline"}
		if !git {
			says = append(says, "reads no git history")
		}
		for _, say := range says {
			if !slices.ContainsFunc(keyed, func(m string) bool { return strings.Contains(m, say) }) {
				t.Errorf("git %v: rows under the key %q lack %q", git, keyed, say)
			}
		}
		if len(keyed) != len(says) {
			t.Errorf("git %v: rows under the key %q, want %d", git, keyed, len(says))
		}
	}
}

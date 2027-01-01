package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const (
	dayExit   = `{"format":2,"kind":"findings-exit","owner":"team-a","rule":"go.errors.1","ticket":"owner/repo#12","tool":"lint","zero_by":"2027-06-30"}` + "\n"
	stageExit = `{"format":2,"kind":"findings-exit","owner":"ana","rule":"go.errors.2","ticket":"https://example.com/t/3","tool":"lint","zero_by":"v1"}` + "\n"
	stageLine = `{"format":2,"kind":"stages","names":["build","v1"],"now":"build"}` + "\n"
)

// TestARecordReadsAndWritesTheExitsOfItsCounts: a line says who owns a rule's
// old findings, in which ticket and by when they are zero, and one line the
// stages a project goes through. The other lines stay as they were.
// Risk: a write takes a line out, or changes one an older gragas reads.
func TestARecordReadsAndWritesTheExitsOfItsCounts(t *testing.T) {
	t.Parallel()
	const counts = `{"format":1,"kind":"findings-tool","tool":"lint"}` + "\n" +
		`{"count":2,"file":"a.go","format":1,"kind":"findings","rule":"go.errors.1","tool":"lint"}` + "\n"
	record := counts + dayExit + stageExit + stageLine
	got, err := project.ParseWeakerRecord(recordFile, []byte(record))
	if err != nil {
		t.Fatal(err)
	}
	want := []project.Exit{
		{Tool: "lint", Rule: "go.errors.1", Owner: "team-a", Ticket: "owner/repo#12", ZeroBy: "2027-06-30"},
		{Tool: "lint", Rule: "go.errors.2", Owner: "ana", Ticket: "https://example.com/t/3", ZeroBy: "v1"},
	}
	if !slices.Equal(got.Exits, want) || got.Stages == nil || !slices.Equal(got.Stages.Names, []string{"build", "v1"}) || got.Stages.Now != "build" {
		t.Errorf("read %+v and %+v", got.Exits, got.Stages)
	}
	data, err := project.RenderWeakerRecord(got)
	if err != nil || string(data) != record {
		t.Errorf("written again, %v:\n%s\nwant:\n%s", err, data, record)
	}
}

// TestARecordRefusesAnExitItCannotHold: each member is said, a ticket is a
// reference that can be followed, a day is a real one, a rule of a tool has
// one line and the record one line of stages.
func TestARecordRefusesAnExitItCannotHold(t *testing.T) {
	t.Parallel()
	without := func(line, old, new string) string { return strings.Replace(line, old, new, 1) }
	for name, bad := range map[string]string{
		"no owner":              without(dayExit, `"team-a"`, `" "`),
		"no rule":               without(dayExit, `"go.errors.1"`, `""`),
		"no tool":               without(dayExit, `"lint"`, `""`),
		"a ticket of words":     without(dayExit, `"owner/repo#12"`, `"later"`),
		"a ticket over http":    without(dayExit, `"owner/repo#12"`, `"http://example.com/1"`),
		"a ticket with a login": without(dayExit, `"owner/repo#12"`, `"https://me:pw@example.com/1"`),
		"no day":                without(dayExit, `"2027-06-30"`, `""`),
		"a day there is not":    without(dayExit, `"2027-06-30"`, `"2027-02-30"`),
		"an exit of format 1":   without(dayExit, `"format":2`, `"format":1`),
		"stages of format 1":    without(stageLine, `"format":2`, `"format":1`),
		"a count with an owner": `{"count":1,"file":"a.go","format":1,"kind":"findings","owner":"ana","rule":"go.errors.1","tool":"lint"}` + "\n",
		"a rule twice":          dayExit + dayExit,
		"stages twice":          stageLine + stageLine,
		"now of no stage":       without(stageLine, `"now":"build"`, `"now":"v2"`),
		"a stage twice":         without(stageLine, `["build","v1"]`, `["build","build"]`),
		"no stages":             without(stageLine, `["build","v1"]`, `[]`),
		"a stage as a day":      without(stageLine, `["build","v1"]`, `["build","2027-01-01"]`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := project.ParseWeakerRecord(recordFile, []byte(bad))
			if fe, ok := errors.AsType[*project.FileError](err); !ok {
				t.Errorf("read with %v, want it refused: %s", err, bad)
			} else if fe.Path != recordFile {
				t.Errorf("refused as %v, want the file named", fe)
			}
		})
	}
}

// TestExitsFollowTheirRulesAndTwoMadeOneKeepTheEarlier: an exit goes where its
// rule's counts go, and of two that meet the one due first stays: the earlier
// day, the earlier stage, and a day before a stage, which has none.
// Risk: a renumbered rule buys its old findings more time.
func TestExitsFollowTheirRulesAndTwoMadeOneKeepTheEarlier(t *testing.T) {
	t.Parallel()
	exit := func(rule, zeroBy string) project.Exit {
		return project.Exit{Tool: "lint", Rule: rule, Owner: "ana", Ticket: "owner/repo#1", ZeroBy: zeroBy}
	}
	stages := &project.Stages{Names: []string{"build", "v1"}, Now: "build"}
	for name, c := range map[string]struct{ a, b, want string }{
		"two days":   {"2027-06-30", "2027-03-01", "2027-03-01"},
		"two stages": {"v1", "build", "build"},
		"a day met":  {"v1", "2027-06-30", "2027-06-30"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			record := project.WeakerRecord{Stages: stages, Exits: []project.Exit{exit("go.a.1", c.a), exit("go.a.2", c.b)}}
			got := record.Renamed(func(string) string { return "go.b.1" })
			if want := []project.Exit{exit("go.b.1", c.want)}; !slices.Equal(got.Exits, want) {
				t.Errorf("renamed to %+v, want %+v", got.Exits, want)
			}
			if record.Exits[0].Rule != "go.a.1" {
				t.Errorf("the record renamed was changed: %+v", record.Exits)
			}
		})
	}
}

// TestASwitchTakesEachExitWithItsCounts: after a switch an exit names the rule
// its counts are under, and that of a dropped count goes with it.
// Risk: a switch leaves counts with no way out, or a way out with no counts.
func TestASwitchTakesEachExitWithItsCounts(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	exit := func(tool, rule string) project.Exit {
		return project.Exit{Tool: tool, Rule: rule, Owner: "ana", Ticket: "owner/repo#1", ZeroBy: "2027-06-30"}
	}
	in.Baselines = []model.BaselineRow{{Rule: "a.3", Tool: "lint", Path: "a.go", Count: 1}, {Rule: "a.4", Tool: "lint", Path: "a.go", Count: 1}}
	in.Exits = []project.Exit{exit("lint", "a.3"), exit("lint", "a.4")}
	got := project.SwitchRecords(in)
	var want []project.Exit
	for _, row := range got.Baselines {
		want = append(want, exit(row.Tool, row.Rule))
	}
	if len(want) != 1 || !slices.Equal(got.Exits, want) {
		t.Errorf("the exits after it are %+v, want those of %+v", got.Exits, got.Baselines)
	}
}

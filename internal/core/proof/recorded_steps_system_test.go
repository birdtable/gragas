package proof_test

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// stepsTable is the table of a run's steps as gragas ships it, and runSystems that table read.
func stepsTable(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../host/assets/runs/steps.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func runSystems(t *testing.T) *proof.RunSystems {
	t.Helper()
	return systemsOf(t, stepsTable(t))
}

func systemsOf(t *testing.T, table string) *proof.RunSystems {
	t.Helper()
	s, err := proof.ReadRunSystems([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestTheTableOfARunsStepsIsClosed turns one thing of the table at a time: it is read whole or not at all.
//
// Risk: half a table judges a run, and a mask of no bits calls every file nobody else's to write.
func TestTheTableOfARunsStepsIsClosed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ old, to, why string }{
		"no system":           {stepsTable(t), "{}", "no system"},
		"no object":           {stepsTable(t), "[]", "object"},
		"a system twice":      {`{`, `{"linux": {}, `, ""},
		"a system no run has": {`"linux"`, `"beos"`, "a system no run names"},
		"a row that is none":  {stepsTable(t), `{"linux": 1}`, "linux: not an object"},
		"a key more":          {`"list"`, `"more": [], "list"`, ""},
		"a key left out":      {`"mode"`, `"modes"`, ""},
		"no words":            {`["stat", "-c", "%F %n"]`, "[]", "linux.kind: not a command line"},
		"an empty word":       {`"-c", "%a %n"`, `"-c", ""`, "linux.mode"},
		"no list of words":    {`["find", ".", "-type", "f", "-exec", "sha256sum", "{}", "+"]`, `"find"`, "linux.list"},
		"a mask of no bits":   {`"022"`, `"000"`, "no octal number of a bit"},
		"a mask that is none": {`"022"`, `"029"`, "no octal number of a bit"},
		"a mask as a number":  {`"022"`, `22`, "linux.others_write"},
	} {
		table := strings.Replace(stepsTable(t), c.old, c.to, 1)
		if table == stepsTable(t) {
			t.Fatalf("%s: the table does not hold %q", name, c.old)
		}
		if s, err := proof.ReadRunSystems([]byte(table)); err == nil || s != nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v and %v, want %q", name, s, err, c.why)
		}
	}
}

// TestAJudgeOfStepsReadsTheRowOfItsSystem: the run's system chooses the command lines a run is held to. With no row for
// it a judge that needs one says not checked; with no table at all every judge of steps refuses.
//
// Risk: a run made on another system passes by the command lines of this one.
func TestAJudgeOfStepsReadsTheRowOfItsSystem(t *testing.T) {
	t.Parallel()
	const run = proof.RunsDir + "/steps/run.json"
	hold := func(s stepsSide, system string, systems *proof.RunSystems) proof.RecordVerdict {
		files := stepsFolder(t, s.good, nil)
		files[run] = strings.Replace(files[run], `"os":"linux"`, `"os":"`+system+`"`, 1)
		ask := stepsAsk(t, s)
		ask.Facts.Systems = systems
		return proof.HoldRecorded(openedSteps(t, files), ask)
	}
	alone := map[string]bool{"done-twice": true, "asks-for-yes": true, "unknown-key": true} // no command of a system
	for _, s := range goodSteps() {
		if v := hold(s, "darwin", runSystems(t)); alone[s.judge] != (v.Answer == green) || !alone[s.judge] && !said(v, open, "for the system of the run") {
			t.Errorf("%s of a system with no row: %+v", s.judge, v)
		}
		if v := hold(s, "linux", nil); !said(v, refusal, "nobody gave the command lines") {
			t.Errorf("%s with no table: %+v", s.judge, v)
		}
	}
	other := systemsOf(t, `{"darwin": {"list": ["find"], "kind": ["stat"], "mode": ["stat", "-f", "%Lp %N"], "others_write": "022"}}`)
	s := goodStepsOf(t, "writable-config")
	if v := hold(s, "darwin", other); !said(v, refusal, "not the ones this rule is shown by") {
		t.Errorf("another system's command lines: %+v", v)
	}
	for _, n := range []int{0, 2} {
		s.good[n].words = []string{"stat", "-f", "%Lp %N", "conf/shelf.toml"}
	}
	if v := hold(s, "darwin", other); v.Answer != green {
		t.Errorf("the command lines of its own row: %+v", v)
	}
	fewer := systemsOf(t, strings.Replace(stepsTable(t), `"022"`, `"002"`, 1))
	if v := hold(goodStepsOf(t, "writable-config"), "linux", fewer); !said(v, refusal, "others may not write") {
		t.Errorf("a mask without the group's bit: %+v", v)
	}
}

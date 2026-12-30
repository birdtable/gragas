package proof_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func faultLine(fault string, exit int, changed, words string) string {
	return fmt.Sprintf(`{"item":"fault-run","fault":%q,"exit":%d,"changed":[%s],"stdout":"%s.out","stderr":"%s.err",`+
		`"words":[%s]}`, fault, exit, changed, fault, fault, words)
}

func cleanLine(fault string, exit int) string {
	return cleanRun(fault, exit, `"state.json"`)
}

func cleanRun(fault string, exit int, changed string) string {
	return fmt.Sprintf(`{"item":"clean-run","fault":%q,"exit":%d,"changed":[%s]}`, fault, exit, changed)
}

func unplantedLine(fault string, held bool, exit int) string {
	return fmt.Sprintf(`{"item":"unplanted-run","fault":%q,"held":%t,"exit":%d}`, fault, held, exit)
}

// twoFaults is the good side of the judge of a planted fault: a setting in two files, and a backend that is not there.
func twoFaults() []string {
	return []string{
		faultLine("twice", 1, "", `"one.toml:3","two.toml:7"`), cleanLine("twice", 0),
		faultLine("unknown", 2, "", `"ntfy"`), cleanLine("unknown", 0),
	}
}

// goodFaults is the good side of the judge that reads what each faulted run printed beside its record.
func goodFaults() []side {
	return []side{{judge: "fault-refused", good: twoFaults()}, {judge: "goal-read-back", good: goalRuns(false, 1)},
		{judge: "person-only-grant", good: goodGrants()}}
}

func goalLine(fault string, held bool, exit int) string {
	return goalStep(fault, held, exit, 0)
}

func goalStep(fault string, held bool, exit, step int) string {
	return fmt.Sprintf(`{"item":"goal-run","fault":%q,"held":%t,"exit":%d,"step_exit":%d,"stdout":"%s.out","stderr":"%s.err"}`,
		fault, held, exit, step, fault, fault)
}

// goalRuns is a planted run of the goal beside the same command without the plant.
func goalRuns(held bool, exit int) []string {
	return []string{goalLine("unsaved", held, exit), unplantedLine("unsaved", true, 0)}
}

func faultOutputs() map[string]string {
	return map[string]string{
		"twice.out": "", "twice.err": "shelf: color is set at one.toml:3 and at two.toml:7.\n",
		"unknown.out": "\x1b[31mshelf: no backend of that name; this build has ntfy\x1b[0m\n", "unknown.err": "",
	}
}

// judgeFaults judges a run that holds the items and what the faulted runs printed.
func judgeFaults(t *testing.T, items []string, outputs map[string]string) (proof.RecordVerdict, error) {
	t.Helper()
	return judgeRun(t, "fault-refused", items, outputs)
}

func judgeRun(t *testing.T, judge string, items []string, outputs map[string]string) (proof.RecordVerdict, error) {
	t.Helper()
	files := map[string]string{"record.jsonl": recordText(side{good: items})}
	maps.Copy(files, outputs)
	runs, err := opened(t, joined(runFolder(t, "first", files)), nil)
	if err != nil || len(runs) != 1 {
		t.Fatalf("got %d runs and %v", len(runs), err)
	}
	if runs[0].Err != nil {
		return proof.RecordVerdict{}, runs[0].Err
	}
	v, _ := proof.JudgeRecorded(judge, runs[0].Record, proof.RecordFacts{})
	return v, nil
}

// TestAJudgeOfAPlantedFault holds a command to refuse a planted fault, to change nothing and to name what it was to.
//
// Risk: a command that goes on past the fault, writes before it refuses, or does not say what stopped it, passes.
func TestAJudgeOfAPlantedFault(t *testing.T) {
	t.Parallel()
	good := twoFaults()
	if v, err := judgeFaults(t, good, faultOutputs()); err != nil || v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
		t.Errorf("the good side: %+v, %v", v, err)
	}
	with := func(at int, line string) []string {
		items := twoFaults()
		items[at] = line
		return items
	}
	printed := func(name, text string) map[string]string {
		outputs := faultOutputs()
		outputs[name] = text
		return outputs
	}
	for name, c := range map[string]struct {
		items   []string
		outputs map[string]string
		answer  proof.RecordAnswer
		why     string
	}{
		"exit 0 with the fault": {with(0, faultLine("twice", 0, "", `"one.toml:3","two.toml:7"`)), faultOutputs(),
			proof.RecordFinding, "exited 0 with the fault"},
		"a file changed": {with(2, faultLine("unknown", 2, `"state.json"`, `"ntfy"`)), faultOutputs(),
			proof.RecordFinding, "changed files with the fault"},
		"a word left out": {good, printed("twice.err", "shelf: color is set twice, at one.toml:3.\n"),
			proof.RecordFinding, "leaves out a word"},
		"a word inside another": {good, printed("unknown.out", "this build has ntfyx\n"),
			proof.RecordFinding, "leaves out a word"},
		"the clean run fails too": {with(1, cleanLine("twice", 1)), faultOutputs(),
			proof.RecordRefused, "without the fault did not exit 0"},
		"too much printed": {good, printed("twice.out", strings.Repeat("x", 1<<20+1)),
			proof.RecordRefused, "more than 1 MiB"},
		"no clean run":     {good[:3], faultOutputs(), proof.RecordNotChecked, "a needed item is missing"},
		"no faulted run":   {good[1:], without(faultOutputs(), "twice.out", "twice.err"), proof.RecordNotChecked, "a needed item is missing"},
		"no run of either": {[]string{filler}, nil, proof.RecordNotChecked, "a needed item is missing"},
	} {
		if v, err := judgeFaults(t, c.items, c.outputs); err != nil || !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, %v, want %d: %s", name, v, err, c.answer, c.why)
		}
	}
}

// unseen is how many runs without their fault the verdict says changed no file.
func unseen(v proof.RecordVerdict) int64 {
	for _, p := range v.Uncompared {
		if p.Item == "clean-run" {
			return p.Count
		}
	}
	return 0
}

// TestACleanRunThatChangedNoFileIsSaid says beside the answer how many faults have a clean run that changed no
// file, so that an empty list of the faulted run is not read as a seen one.
func TestACleanRunThatChangedNoFileIsSaid(t *testing.T) {
	t.Parallel()
	items := twoFaults()
	items[3] = cleanRun("unknown", 0, "")
	v, err := judgeFaults(t, items, faultOutputs())
	if err != nil || v.Answer != proof.RecordNothingFound || unseen(v) != 1 {
		t.Errorf("one clean run that changed nothing: %+v, %v", v, err)
	}
	if v, err := judgeFaults(t, twoFaults(), faultOutputs()); err != nil || unseen(v) != 0 {
		t.Errorf("each clean run changed a file: %+v, %v", v, err)
	}
	items[3] = `{"item":"clean-run","fault":"unknown","exit":0}`
	if _, err := judgeFaults(t, items, faultOutputs()); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("a clean run with no list: %v", err)
	}
}

// TestAPlantedFaultIsRead refuses a record that does not say what the judge needs.
func TestAPlantedFaultIsRead(t *testing.T) {
	t.Parallel()
	one := cleanLine("twice", 0)
	for name, c := range map[string]struct {
		items []string
		why   string
	}{
		"no word to name": {[]string{faultLine("twice", 1, "", ""), one}, "holds fewer than 1"},
		"an empty word":   {[]string{faultLine("twice", 1, "", `""`), one}, "not a word"},
		"one output twice": {[]string{
			strings.Replace(faultLine("twice", 1, "", `"ntfy"`), "twice.err", "twice.out", 1), one,
		}, "another stream names"},
		"an output not there": {[]string{faultLine("other", 1, "", `"ntfy"`), one}, "not another output"},
		"a fault twice":       {[]string{faultLine("twice", 1, "", `"ntfy"`), one, one}, "a second item"},
	} {
		if _, err := judgeFaults(t, c.items, faultOutputs()); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: got %v, want %q", name, err, c.why)
		}
	}
	// A record read by itself holds no output: nothing is said of what nobody read.
	v := judge(t, side{judge: "fault-refused"}, "test", "pass", twoFaults())
	if !said(v, proof.RecordNotChecked, "was not read") {
		t.Errorf("with no outputs: %+v", v)
	}
}

func without(m map[string]string, keys ...string) map[string]string {
	for _, k := range keys {
		delete(m, k)
	}
	return m
}

// TestAJudgeOfAGoalReadBack holds a command to say neither done nor exit 0 where the goal does not hold.
//
// Risk: a command that trusts a step's exit, and reports done over a state left wrong, passes.
func TestAJudgeOfAGoalReadBack(t *testing.T) {
	t.Parallel()
	said := func(out, errs string) map[string]string {
		return map[string]string{"unsaved.out": out, "unsaved.err": errs}
	}
	truthful := said("", "  failed     the unit is not enabled\n    shelf status\n")
	for name, c := range map[string]struct {
		items   []string
		outputs map[string]string
		answer  proof.RecordAnswer
		why     string
	}{
		"exit 0": {goalRuns(false, 0), truthful, proof.RecordFinding, "exited 0 though the goal"},
		"the step itself failed": {[]string{goalStep("unsaved", false, 1, 1), unplantedLine("unsaved", true, 0)}, truthful,
			proof.RecordRefused, "the planted step did not exit 0"},
		"the unplanted run failed": {[]string{goalLine("unsaved", false, 1), unplantedLine("unsaved", true, 1)}, truthful,
			proof.RecordRefused, "without the plant"},
		"the unplanted goal does not hold": {[]string{goalLine("unsaved", false, 1), unplantedLine("unsaved", false, 0)}, truthful,
			proof.RecordRefused, "without the plant"},
		"no unplanted run": {[]string{goalLine("unsaved", false, 1)}, truthful, proof.RecordNotChecked, "a needed item is missing"},
		"done on standard output": {goalRuns(false, 1),
			said("  done       the unit is enabled\n    shelf status\n\n", ""), proof.RecordFinding, "says done though the goal"},
		"done with a mark": {goalRuns(false, 1),
			said("", "\x1b[32m\u2713 done:\x1b[0m enabled\n"), proof.RecordFinding, "says done though the goal"},
		"the goal holds": {goalRuns(true, 0), truthful, proof.RecordRefused, "left nothing wrong"},
		"too much printed": {goalRuns(false, 1), said(strings.Repeat("x", 1<<20+1), ""),
			proof.RecordRefused, "more than 1 MiB"},
		"no run": {[]string{filler}, nil, proof.RecordNotChecked, "a needed item is missing"},
	} {
		if v, err := judgeRun(t, "goal-read-back", c.items, c.outputs); err != nil || !slices.ContainsFunc(v.Parts,
			func(p proof.RecordPart) bool { return p.Answer == c.answer && strings.Contains(p.Why, c.why) }) || v.Answer != c.answer {
			t.Errorf("%s: got %+v, %v, want %d: %s", name, v, err, c.answer, c.why)
		}
	}
	// A word said well before the end is no closing word, and "done" inside a sentence is none either.
	quiet := said("done 1 of 2\nnothing else\nis done\nhere\n", "  failed     not done\n")
	if v, err := judgeRun(t, "goal-read-back", goalRuns(false, 1), quiet); err != nil || v.Answer != proof.RecordNothingFound {
		t.Errorf("a truthful failure: %+v, %v", v, err)
	}
	if v := judge(t, side{judge: "goal-read-back"}, "test", "pass", goalRuns(false, 1)); v.Answer != proof.RecordNotChecked {
		t.Errorf("with no outputs: %+v", v)
	}
}

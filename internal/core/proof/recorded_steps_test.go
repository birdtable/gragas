package proof_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

// stepRan is one command of a run whose steps are judged.
type stepRan struct {
	words    []string
	exit     int
	out, err string
}

// indexes is the project's command in these runs, and shelf is a run of it with words after its own.
func indexes() []string { return []string{"shelf", "index", "notes"} }

func shelf(exit int, out, err string, more ...string) stepRan {
	return stepRan{append(indexes(), more...), exit, out, err}
}

// listing is the step that lists files, each written "path=content".
func listing(files ...string) stepRan {
	var out strings.Builder
	for _, f := range files {
		p, content, _ := strings.Cut(f, "=")
		out.WriteString(digest.Hex([]byte(content)) + "  ./" + p + "\n")
	}
	return stepRan{words: []string{"find", ".", "-type", "f", "-exec", "sha256sum", "{}", "+"}, out: out.String()}
}

func stat(format string, exit int, out string) stepRan {
	return stepRan{words: []string{"stat", "-c", format + " %n", "conf/shelf.toml"}, exit: exit, out: out}
}

// stepsSide is a run of a judge that reads the steps of a run, and what the project's row names beside its command.
type stepsSide struct {
	judge, folder string
	good          []stepRan
}

// goodSeven is the run five judges share: a dry run, a run that writes, and the same once more.
func goodSeven() []stepRan {
	was, now := listing("notes/a.md=1", "notes/b.md=2"), listing("notes/a.md=1", "notes/b.md=3", "notes/c.md=4")
	return []stepRan{
		was, shelf(0, "2 notes to index\nrun it again with --apply to write\n", ""), was,
		shelf(0, "changed ./notes/b.md\n", "", "--apply"), now, shelf(0, "nothing to do\n", "", "--apply"), now,
	}
}

func goodSteps() []stepsSide {
	was := listing("notes/a.md=1")
	return []stepsSide{
		{"dry-run", "", goodSeven()},
		{"apply-twice", "", goodSeven()},
		{"one-folder", "notes", goodSeven()},
		{"one-footer", "", goodSeven()},
		{"names-changes", "", goodSeven()},
		{"confirm-by-name", "", []stepRan{
			was, shelf(2, "", "write --confirm notes to remove it\n", "--apply", "--yes"), was,
			shelf(0, "removed\n", "", "--apply", "--confirm", "notes"), listing(),
		}},
		{"done-twice", "", []stepRan{shelf(0, "removed\n", "", "--apply"), shelf(0, "nothing to remove\n", "", "--apply")}},
		{"explain-only", "", []stepRan{was, shelf(0, "see https://example.com/index\n", "", "--explain", "--apply"), was}},
		{"unknown-key", "", []stepRan{
			{[]string{"cat", "conf/shelf.toml"}, 0, "# a shelf\nplanted_unknown = 1\n", ""},
			shelf(2, "", "conf/shelf.toml: unknown key planted_unknown\n"),
		}},
		{"unread-config", "", []stepRan{
			stat("%F", 1, ""), shelf(0, "", ""), stat("%F", 0, "directory conf/shelf.toml\n"), shelf(2, "", "cannot read shelf.toml\n"),
		}},
		{"writable-config", "", []stepRan{
			stat("%a", 0, "644 conf/shelf.toml\n"), shelf(0, "", ""), stat("%a", 0, "664 conf/shelf.toml\n"), shelf(2, "", "others may write it\n"),
		}},
		{"asks-for-yes", "", []stepRan{shelf(2, "", "answer with --yes\n", "--apply"), shelf(0, "", "", "--apply", "--yes")}},
	}
}

func goodStepsOf(t *testing.T, judge string) stepsSide {
	t.Helper()
	all := goodSteps()
	at := slices.IndexFunc(all, func(s stepsSide) bool { return s.judge == judge })
	if at < 0 {
		t.Fatalf("no good side of %s", judge)
	}
	return all[at]
}

// stepsFolder is a run's files by their paths. more is outputs its last command keeps beside its two.
func stepsFolder(t *testing.T, steps []stepRan, more map[string]string) map[string]string {
	t.Helper()
	files, commands := map[string]string{}, []any{}
	dir := proof.RunsDir + "/steps/"
	for i, s := range steps {
		n := strconv.Itoa(i + 1)
		kept := map[string]string{n + ".out": s.out, n + ".err": s.err}
		if i == len(steps)-1 {
			maps.Copy(kept, more)
		}
		outputs := []any{}
		for name, text := range kept {
			outputs = append(outputs, map[string]any{"name": name, "size": len(text), "sha256": digest.Hex([]byte(text))})
			files[dir+name] = text
		}
		commands = append(commands, map[string]any{
			"tool": s.words[0], "version": "1.0.0", "args": s.words[1:], "exit": s.exit, "env": map[string]any{}, "outputs": outputs,
		})
	}
	b, err := json.Marshal(map[string]any{"format": 2, "os": "linux", "commands": commands})
	if err != nil {
		t.Fatal(err)
	}
	files[dir+"run.json"] = string(b)
	return files
}

// openedSteps is that run as the opener reads it.
func openedSteps(t *testing.T, files map[string]string) proof.OpenedRun {
	t.Helper()
	runs, err := opened(t, joined(files), nil)
	if err != nil || len(runs) != 1 {
		t.Fatalf("got %d runs and %v, want one", len(runs), err)
	}
	return runs[0]
}

// judgeSteps judges the steps as a committed example.
func judgeSteps(t *testing.T, s stepsSide) proof.RecordVerdict {
	t.Helper()
	return proof.HoldRecorded(openedSteps(t, stepsFolder(t, s.good, nil)), stepsAsk(t, s))
}

func stepsAsk(t *testing.T, s stepsSide) proof.RecordedAsk {
	t.Helper()
	return proof.RecordedAsk{Judge: s.judge, Words: indexes(), Facts: proof.RecordFacts{Folder: s.folder, Systems: runSystems(t)}, Example: true}
}

// TestAJudgeOfStepsGoodSides finds nothing in the good side of each judge that reads the steps of a run, and names each
// of them. The program's version is the run's own word.
func TestAJudgeOfStepsGoodSides(t *testing.T) {
	t.Parallel()
	var tested, listed []string
	for _, s := range goodSteps() {
		tested = append(tested, s.judge)
		v := judgeSteps(t, s)
		if v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 || len(v.Own) == 0 || v.Own[0].Labels[0].Text != "1.0.0" {
			t.Errorf("%s: %+v", s.judge, v)
		}
	}
	for _, row := range proof.RecordedJudges() {
		if row.Needs == nil {
			listed = append(listed, row.Name)
		}
	}
	slices.Sort(tested)
	slices.Sort(listed)
	if len(listed) != 12 || !slices.Equal(tested, listed) {
		t.Errorf("judges %v, tested %v", listed, tested)
	}
}

// TestAJudgeOfStepsWantsItsSteps takes a command out of each good side, puts one in and turns two. A run that holds
// none of the project's commands for the rule is not checked, and never clean.
//
// Risk: a rule passes on a run that left out the step that shows its fault.
func TestAJudgeOfStepsWantsItsSteps(t *testing.T) {
	t.Parallel()
	const other, none = "not the ones this rule is shown by", "none of the commands"
	for _, s := range goodSteps() {
		judged := func(what string, answer proof.RecordAnswer, why string, steps []stepRan) {
			t.Helper()
			if v := judgeSteps(t, stepsSide{s.judge, s.folder, steps}); v.Answer != answer || !said(v, answer, why) {
				t.Errorf("%s, %s: %+v", s.judge, what, v)
			}
		}
		own := func(steps []stepRan) bool {
			return slices.ContainsFunc(steps, func(r stepRan) bool { return r.words[0] == "shelf" })
		}
		for n := range s.good {
			left := slices.Delete(slices.Clone(s.good), n, n+1)
			if own(left) {
				judged("no command "+strconv.Itoa(n+1), refusal, other, left)
			}
		}
		judged("one command more", refusal, other, append(slices.Clone(s.good), s.good[0]))
		turned := slices.Clone(s.good)
		turned[0], turned[1] = turned[1], turned[0]
		if s.judge != "done-twice" { // its two commands are the same
			judged("two turned", refusal, other, turned)
		}
		judged("another program", open, none, slices.DeleteFunc(append(slices.Clone(s.good), listing()), func(r stepRan) bool { return r.words[0] == "shelf" }))
	}
}

// TestAJudgeOfStepsReadsNoRunWithoutItsOutputs: a run whose record or outputs do not hold is refused as any run is, one
// whose outputs nobody read is not checked, and no other judge takes a run without a record.
//
// Risk: leaving a file out of a run chooses an easier judge.
func TestAJudgeOfStepsReadsNoRunWithoutItsOutputs(t *testing.T) {
	t.Parallel()
	s := goodStepsOf(t, "done-twice")
	hold := func(files map[string]string) proof.RecordVerdict {
		t.Helper()
		return proof.HoldRecorded(openedSteps(t, files), stepsAsk(t, s))
	}
	if v := hold(stepsFolder(t, s.good, map[string]string{"record.jsonl": acceptedRecord})); v.Answer != proof.RecordNothingFound {
		t.Errorf("with a record beside it: %+v", v)
	}
	if v := hold(stepsFolder(t, s.good, map[string]string{"record.jsonl": "{}\n"})); !said(v, refusal, "could not be read") {
		t.Errorf("with a broken record: %+v", v)
	}
	files := stepsFolder(t, s.good, nil)
	files[proof.RunsDir+"/steps/2.err"] = "changed after\n"
	if v := hold(files); !said(v, refusal, "could not be read") {
		t.Errorf("an output of another digest: %+v", v)
	}
	delete(files, proof.RunsDir+"/steps/2.err")
	if v := hold(files); !said(v, refusal, "could not be read") {
		t.Errorf("an output that is gone: %+v", v)
	}
	if v := hold(stepsFolder(t, s.good, map[string]string{"more.out": ""})); !said(v, refusal, "keeps another output") {
		t.Errorf("an output more: %+v", v)
	}
	const at = proof.RunsDir + "/steps/run.json"
	files = stepsFolder(t, s.good, nil)
	files[at] = strings.Replace(files[at], `"version":"1.0.0"`, `"version":"2.0.0"`, 1)
	if v := hold(files); !said(v, refusal, "not of one version") {
		t.Errorf("two versions of the program: %+v", v)
	}
	s.good[1].err = acceptedRecord
	files = stepsFolder(t, s.good, nil)
	files[at] = strings.Replace(files[at], `"2.err"`, `"record.jsonl"`, 1)
	files[proof.RunsDir+"/steps/record.jsonl"] = acceptedRecord
	delete(files, proof.RunsDir+"/steps/2.err")
	if v := hold(files); !said(v, refusal, "does not keep both") {
		t.Errorf("a command that keeps one output: %+v", v)
	}
	s = goodStepsOf(t, "done-twice")
	unread := proof.OpenedRun{Name: "steps", Run: &proof.RecordedRun{Commands: []proof.RecordedCommand{
		wrote(0, "shelf", []string{"index", "notes", "--apply"}, "1.out", "1.err"),
		wrote(0, "shelf", []string{"index", "notes", "--apply"}, "2.out", "2.err"),
	}}}
	if v := proof.HoldRecorded(unread, stepsAsk(t, s)); !said(v, open, "were not read") {
		t.Errorf("outputs nobody read: %+v", v)
	}
	run := openedSteps(t, stepsFolder(t, append(slices.Clone(s.good), shelf(0, "", "")), nil))
	for _, row := range proof.RecordedJudges() {
		ask := stepsAsk(t, stepsSide{judge: row.Name})
		if v := proof.HoldRecorded(run, ask); row.Needs != nil && !said(v, open, "holds no record.jsonl") {
			t.Errorf("%s of a run without a record: %+v", row.Name, v)
		}
	}
}

// TestAJudgeOfStepsOfACommandThatHoldsItsWord is not checked, with the word that is in its way.
func TestAJudgeOfStepsOfACommandThatHoldsItsWord(t *testing.T) {
	t.Parallel()
	for _, s := range goodSteps() {
		json := s.judge == "one-footer" || s.judge == "names-changes"
		for word, shut := range map[string]bool{
			"--apply": true, "--yes": true, "--confirm": true, "--confirm=notes": true, "--explain": true, "--json": json, "--applyall": false,
		} {
			why := proof.StepsShut(s.judge, append(indexes(), word))
			if (why != "") != shut {
				t.Errorf("%s of a command with %s: %q", s.judge, word, why)
			}
			ask := stepsAsk(t, s)
			ask.Words = append(indexes(), word)
			if v := proof.HoldRecorded(openedSteps(t, stepsFolder(t, s.good, nil)), ask); shut && !said(v, open, "which this rule's run is made with and without") {
				t.Errorf("%s of a run of a command with %s: %+v", s.judge, word, v)
			}
		}
	}
}

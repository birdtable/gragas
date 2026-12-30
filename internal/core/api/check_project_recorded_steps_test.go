package coreapi_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// typedStep is one command of a run that holds no record.
type typedStep struct {
	line string
	exit int
	out  string
}

// stepsRun is the folder of a run of those commands, in the project's own tree.
func stepsRun(t *testing.T, steps ...typedStep) map[string]string {
	t.Helper()
	const dir = ".gragas/runs/steps/"
	files, commands := map[string]string{}, []any{}
	for i, s := range steps {
		words, outputs := strings.Fields(s.line), []any{}
		for name, text := range map[string]string{strconv.Itoa(i+1) + ".out": s.out, strconv.Itoa(i+1) + ".err": ""} {
			files[dir+name] = text
			outputs = append(outputs, map[string]any{"name": name, "size": len(text), "sha256": digest.Hex([]byte(text))})
		}
		commands = append(commands, map[string]any{"tool": words[0], "version": "1.0.0", "args": words[1:], "exit": s.exit,
			"env": map[string]any{}, "outputs": outputs})
	}
	b, err := json.Marshal(map[string]any{"format": 2, "tree": strings.Repeat("e", 40), "os": "linux", "commands": commands})
	if err != nil {
		t.Fatal(err)
	}
	files[dir+"run.json"] = string(b)
	return files
}

// writesIn is a run of the steps that show which files a command writes: it writes the file at p.
func writesIn(p string) []typedStep {
	const list = "find . -type f -exec sha256sum {} +"
	was := digest.Hex([]byte("1")) + "  ./notes/a.md\n"
	now := was + digest.Hex([]byte("2")) + "  ./" + p + "\n"
	return []typedStep{
		{list, 0, was}, {"shelf index", 0, "--apply\n"}, {list, 0, was}, {"shelf index --apply", 0, ""}, {list, 0, now},
		{"shelf index --apply", 0, ""}, {list, 0, now},
	}
}

// TestARunOfCommandsIsHeldToItsRow checks a project whose rule names a judge that reads the commands of a run alone.
//
// Risk: a run without a record passes for a rule it does not show, or a run that lacks a step is left out unsaid.
func TestARunOfCommandsIsHeldToItsRow(t *testing.T) {
	t.Parallel()
	twice := []typedStep{{"shelf index --apply", 0, ""}, {"shelf index --apply", 0, ""}}
	failed := []typedStep{twice[0], {"shelf index --apply", 1, ""}}
	row := func(command, folder string) func(*porttest.World, *model.HeldCheck, *waived) {
		return func(_ *porttest.World, h *model.HeldCheck, _ *waived) {
			h.Command, h.Recorded = command, &model.HeldRecorded{Folder: folder}
		}
	}
	missing, refused, fault := model.GateRecordedRunMissing, model.GateRecordedRunRefused, model.GateRecordedRunFault
	for name, c := range map[string]struct {
		judge string
		steps []typedStep
		ask   func(*porttest.World, *model.HeldCheck, *waived)
		kinds []model.GateKind
		state model.RecordedState
		said  string
	}{
		"each step":                   {"done-twice", twice, row("shelf index", ""), nil, model.RecordedIsShown, "the tool's version"},
		"the second fails":            {"done-twice", failed, row("shelf index", ""), []model.GateKind{fault}, model.RecordedIsFault, "nothing left to do"},
		"a step left out":             {"done-twice", twice[:1], row("shelf index", ""), []model.GateKind{refused}, model.RecordedIsRefused, "not the ones this rule is shown by"},
		"a command with the word":     {"done-twice", twice, row("shelf index --apply", ""), []model.GateKind{missing}, model.RecordedIsNotChecked, "the row's command holds --apply"},
		"the word, and no such run":   {"done-twice", []typedStep{{"shelf show --apply", 0, ""}, {"shelf show --apply", 0, ""}}, row("shelf index --apply", ""), []model.GateKind{refused, missing}, model.RecordedIsNotChecked, "the row's command holds --apply"},
		"another command":             {"done-twice", twice, row("shelf show", ""), []model.GateKind{refused, missing}, model.RecordedIsNotChecked, "write its row"},
		"a judge that reads a record": {"compare-write", twice, row("shelf index --apply", ""), []model.GateKind{missing}, model.RecordedIsNotChecked, "holds no record.jsonl"},
		"inside the folder":           {"one-folder", writesIn("notes/b.md"), row("shelf index", "notes"), nil, model.RecordedIsShown, ""},
		"outside the folder":          {"one-folder", writesIn("b.md"), row("shelf index", "notes"), []model.GateKind{fault}, model.RecordedIsFault, "outside the folder"},
		"no folder named":             {"one-folder", writesIn("notes/b.md"), row("shelf index", ""), []model.GateKind{missing}, model.RecordedIsNotChecked, "names no folder"},
		"a folder nobody reads":       {"done-twice", twice, row("shelf index", "notes"), []model.GateKind{refused}, model.RecordedIsRefused, "recorded.folder is not read for this rule"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{at: model.RunPush, none: true, judge: c.judge, beside: stepsRun(t, c.steps...), ask: c.ask}.check(t)
			if kinds := recordedKinds(got); !slices.Equal(kinds, c.kinds) {
				t.Errorf("kinds %v, want %v: %+v", kinds, c.kinds, got.Findings)
			}
			if len(got.Recorded) != 1 || got.Recorded[0].State != c.state || !strings.Contains(everyWord(t, got), c.said) {
				t.Errorf("rows %+v, want one that is %s and says %q", got.Recorded, c.state, c.said)
			}
		})
	}
}

// TestAPairOfRunsOfCommandsProvesItsRule proves a rule by two runs that hold no record. A fault stands at the output its
// judge names, and a side whose judge needs a folder holds the line that names one.
//
// Risk: a rule reads as proven by a run that lacks a step, or by a fault of another output than the pair path's.
func TestAPairOfRunsOfCommandsProvesItsRule(t *testing.T) {
	t.Parallel()
	const at = ".gragas/runs/steps/"
	side := func(steps []typedStep, more map[string]string) map[string]string {
		files := stepsRun(t, steps...)
		maps.Copy(files, more)
		return with(files, at+"run.json", `,"tree":"`+strings.Repeat("e", 40)+`"`, "")
	}
	line := func(command, recorded string) map[string]string {
		return map[string]string{checksPath: lineOf("go.errors.1", command, recorded)}
	}
	twice := []typedStep{{"shelf index --apply", 0, ""}, {"shelf index --apply", 0, ""}}
	failed := []typedStep{twice[0], {"shelf index --apply", 1, ""}}
	notes := line("shelf index", `{"folder":"notes"}`)
	in, out := writesIn("notes/b.md"), writesIn("b.md")
	for name, c := range map[string]struct {
		judge, at string
		good, bad map[string]string
		want      model.Truth
		said      string
	}{
		"no line":               {"done-twice", "2.out", side(twice, nil), side(failed, nil), model.TruthPass, ""},
		"another output":        {"done-twice", "1.out", side(twice, nil), side(failed, nil), model.TruthNotRun, "pair_path names another"},
		"a step left out":       {"done-twice", "2.out", side(twice, nil), side(twice[:1], nil), model.TruthNotRun, "not the ones this rule is shown by"},
		"another command":       {"done-twice", "2.out", side(twice, nil), side(failed, line("shelf show", "{}")), model.TruthNotRun, "another command than the example's own"},
		"a folder each":         {"one-folder", "5.out", side(in, notes), side(out, notes), model.TruthPass, ""},
		"no folder named":       {"one-folder", "5.out", side(in, notes), side(out, nil), model.TruthNotRun, "names no folder"},
		"a folder nobody reads": {"done-twice", "2.out", side(twice, nil), side(failed, notes), model.TruthNotRun, "recorded.folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, root, ports := recordedProof{judge: c.judge, tested: judgedBy(proof.Judging), at: at + c.at, good: c.good, bad: c.bad}.seeded(t)
			got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
			if err != nil {
				t.Fatal(err)
			}
			if said := proofSaid(got); len(got.Cells) != 1 || got.Cells[0].Result != c.want || !strings.Contains(said, c.said) {
				t.Errorf("cells %+v, want one that is %s and says %q: %s", got.Cells, c.want, c.said, said)
			}
		})
	}
}

// TestTwoRulesOfOneCommandEachTakeTheirOwnRun holds a command to a rule whose judge reads a record and to one whose
// judge reads the steps of a run. Each run is its own rule's, whichever folder comes first.
//
// Risk: the run of one rule keeps another rule of the same command red.
func TestTwoRulesOfOneCommandEachTakeTheirOwnRun(t *testing.T) {
	t.Parallel()
	const first = ".gragas/runs/first/"
	second := recordedRow("go.errors.2", "active", "dry-run")
	recordRun := func(dir string) map[string]string {
		files := map[string]string{}
		for name, text := range recordedFiles(strings.Repeat("e", 40), strings.Repeat("d", 40), 0, goodItems()) {
			files[dir+strings.TrimPrefix(name, first)] = strings.Replace(text, `"args":["prove"]`, `"args":["index"]`, 1)
		}
		return files
	}
	steps := stepsRun(t, writesIn("notes/b.md")...)
	both := func(dir string) map[string]string {
		files := maps.Clone(steps)
		maps.Copy(files, recordRun(dir))
		return files
	}
	for name, c := range map[string]struct {
		beside map[string]string
		kinds  []model.GateKind
		states []model.RecordedState
	}{
		"the record's run first": {both(first), nil, []model.RecordedState{model.RecordedIsShown, model.RecordedIsShown}},
		"the record's run last":  {both(".gragas/runs/z/"), nil, []model.RecordedState{model.RecordedIsShown, model.RecordedIsShown}},
		"the record's run taken out": {
			steps, []model.GateKind{model.GateRecordedRunMissing},
			[]model.RecordedState{model.RecordedIsNotChecked, model.RecordedIsShown},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := recordedCase{
				at: model.RunPush, none: true, rules: goRules(second), beside: c.beside,
				ask: func(_ *porttest.World, h *model.HeldCheck, _ *waived) { h.Command = "shelf index" },
				also: []model.HeldCheck{{
					Rule: "go.errors.2", Command: "shelf index", Wired: model.HeldWired{File: ".husky/pre-push"},
					Recorded: &model.HeldRecorded{},
				}},
			}.check(t)
			var states []model.RecordedState
			for _, r := range got.Recorded {
				states = append(states, r.State)
			}
			if kinds := recordedKinds(got); !slices.Equal(kinds, c.kinds) || !slices.Equal(states, c.states) {
				t.Errorf("kinds %v and states %v, want %v and %v: %+v", kinds, states, c.kinds, c.states, got.Findings)
			}
		})
	}
}

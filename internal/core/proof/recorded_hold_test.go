package proof_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// madeAt is the commit of a run that is held.
func madeAt() string { return strings.Repeat("a", 40) }

// madeOf is its tree.
func madeOf() string { return strings.Repeat("b", 40) }

// recordText is the text of a passed record of a judge's good side.
func recordText(j side) string {
	lines := append([]string{fmt.Sprintf(`{"form":1,"items":%d,"kind":"test","id":"r","commit":%q,"began":"b",`+
		`"ended":"e","result":"pass","where":{"host":"local"}}`, len(j.good), madeAt())}, j.good...)
	text := strings.Join(lines, "\n") + "\n"
	for _, x := range []string{"1", "2", "3", "4", "a", "b", "c", "d"} {
		text = strings.ReplaceAll(text, "@"+x, `"`+digestOf(x)+`"`)
	}
	return text
}

// recordFor is that record, read.
func recordFor(t *testing.T, j side) *proof.Record {
	t.Helper()
	return readRun(t, recordText(j), j.written)
}

// wrote is a command that wrote the named outputs.
func wrote(exit int64, tool string, args []string, outputs ...string) proof.RecordedCommand {
	c := proof.RecordedCommand{Tool: tool, Version: "1.2.3", Args: args, Exit: exit}
	for _, name := range outputs {
		c.Outputs = append(c.Outputs, proof.RecordedOutput{Name: name})
	}
	return c
}

// heldRun is a run of a judge's good side, by the project's own command, and what a rule asks of it.
func heldRun(t *testing.T, j side) (proof.OpenedRun, proof.RecordedAsk) {
	t.Helper()
	run := &proof.RecordedRun{Tree: madeOf(), OS: "linux", Commands: []proof.RecordedCommand{
		wrote(0, "npm", []string{"run", "prove"}, append(slices.Sorted(maps.Keys(j.written)), "record.jsonl")...),
	}}
	return proof.OpenedRun{Name: "acme", Run: run, Record: recordFor(t, j)}, proof.RecordedAsk{
		Judge: j.judge, Words: []string{"npm", "run", "prove"}, Commit: madeAt(), Tree: madeOf(), Beside: new(int), Facts: j.facts,
		InTree: func(p string) bool { return p == "a.go" },
	}
}

// TestARecordedRunIsHeldToItsRule: a run of the project's own tree and command is judged, whichever judge the rule
// names, and the tool's version is said as the run's own word.
//
// Risk: a run that shows its rule and is refused.
func TestARecordedRunIsHeldToItsRule(t *testing.T) {
	t.Parallel()
	for _, j := range everyGood() {
		t.Run(j.judge, func(t *testing.T) {
			t.Parallel()
			run, ask := heldRun(t, j)
			v := proof.HoldRecorded(run, ask)
			if v.Answer != proof.RecordNothingFound {
				t.Fatalf("got %+v", v)
			}
			if !slices.ContainsFunc(v.Own, func(p proof.RecordPart) bool {
				return p.Why == "the tool's version" && slices.Equal(p.Labels, []proof.RecordLabel{{Key: "version", Text: "1.2.3"}})
			}) {
				t.Errorf("the version is not said as the run's own word: %+v", v.Own)
			}
		})
	}
}

// TestARecordedRunIsRefusedBeforeItsJudge: a run of another tree, commit or command is refused, and so is one whose
// record was written by a command that failed.
//
// Risk: a record of another state of the project, or of another program, taken for this one's.
func TestARecordedRunIsRefusedBeforeItsJudge(t *testing.T) {
	t.Parallel()
	own, soft := []string{"run", "prove"}, []string{"run", "soft"}
	for name, c := range map[string]struct {
		with func(*proof.OpenedRun, *proof.RecordedAsk)
		want string
	}{
		"not read":            {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Err = errors.New("no") }, "could not be read"},
		"no run":              {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Run = nil }, "could not be read"},
		"no tree":             {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Run.Tree = "" }, "names no tree"},
		"another tree":        {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Run.Tree = madeAt() }, "another tree"},
		"no tree asked":       {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Tree = "" }, "another tree"},
		"another commit":      {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Commit = madeOf() }, "another commit"},
		"no commit asked":     {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Commit = "" }, "another commit"},
		"a tree with changes": {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { *a.Beside = 2 }, "is not HEAD's: 2 changed or untracked"},
		"no look at the tree": {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Beside = nil }, "nobody asked"},
		"no command asked": {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Words = nil },
			"another command"},
		"another tool": {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Words = []string{"pnpm", "run", "prove"} },
			"another command"},
		"a word more": {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Words = append(a.Words, "--soft") },
			"another command"},
		"another command wrote the record": {func(r *proof.OpenedRun, _ *proof.RecordedAsk) {
			r.Run.Commands = []proof.RecordedCommand{wrote(0, "npm", own, "out.txt"), wrote(0, "npm", soft, "record.jsonl")}
		}, "another command"},
		"the command failed": {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Run.Commands[0].Exit = 1 }, "did not exit 0"},
		"an example's tree":  {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Example = true }, "of an example names a tree"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run, ask := heldRun(t, goodOf("schema"))
			c.with(&run, &ask)
			if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, c.want) {
				t.Errorf("got %+v, want it refused: %s", v, c.want)
			}
		})
	}
}

// TestARecordedRunWithAnotherCommandBeside: what another command of the same run exits with is not held against it.
//
// Risk: a rule whose run has to show a failing command, refused for that command.
func TestARecordedRunWithAnotherCommandBeside(t *testing.T) {
	t.Parallel()
	run, ask := heldRun(t, goodOf("schema"))
	beside := wrote(2, "npm", []string{"run", "soft"}, "out.txt")
	beside.Version = "9.9.9"
	run.Run.Commands = append([]proof.RecordedCommand{beside}, run.Run.Commands...)
	v := proof.HoldRecorded(run, ask)
	if v.Answer != proof.RecordNothingFound {
		t.Errorf("got %+v", v)
	}
	if !slices.ContainsFunc(v.Own, func(p proof.RecordPart) bool {
		return slices.Equal(p.Labels, []proof.RecordLabel{{Key: "version", Text: "1.2.3"}})
	}) {
		t.Errorf("the version is not the writer's: %+v", v.Own)
	}
}

// TestARecordedRunThatCannotShowItsRule: a run with no record, and a judge this gragas does not have.
//
// Risk: a rule nobody judged, told as held.
func TestARecordedRunThatCannotShowItsRule(t *testing.T) {
	t.Parallel()
	run, ask := heldRun(t, goodOf("schema"))
	ask.Judge = "later"
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "no judge of that name") {
		t.Errorf("another judge: got %+v", v)
	}
	run, ask = heldRun(t, goodOf("schema"))
	run.Record, run.Run.Commands = nil, []proof.RecordedCommand{wrote(1, "npm", []string{"run", "prove"}, "out.txt")}
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "holds no record.jsonl") {
		t.Errorf("no record: got %+v", v)
	}
	ask.Judge = "later"
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "no judge of that name") {
		t.Errorf("no record and another judge: got %+v", v)
	}
	ask.Judge, ask.Words = "schema", []string{"npm", "run", "soft"}
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, "another command") {
		t.Errorf("no record, by another command: got %+v", v)
	}
	run, ask = heldRun(t, goodOf("schema"))
	run.Record = nil
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "holds no record.jsonl") {
		t.Errorf("a record that was not read: got %+v", v)
	}
	run, ask = heldRun(t, goodOf("schema"))
	run.Run.Commands[0].Outputs = nil
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "holds no record.jsonl") {
		t.Errorf("a record no command wrote: got %+v", v)
	}
}

// TestARecordedSelectionPlantsAPathThatIsNotThere: the path a second run adds is no file of the tree.
//
// Risk: a selection shown against a path the project has, which it can place.
func TestARecordedSelectionPlantsAPathThatIsNotThere(t *testing.T) {
	t.Parallel()
	run, ask := heldRun(t, goodOf("selection"))
	ask.InTree = func(p string) bool { return p == "zz" }
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, "is a file of HEAD's tree") {
		t.Errorf("in the tree: got %+v", v)
	}
	ask.InTree = nil
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, "the files of HEAD's tree were not given") {
		t.Errorf("not given: got %+v", v)
	}
}

// TestARecordedSelectionNeedsWhatGitCounts: a list git did not give is not one that says nothing changed.
//
// Risk: a selection held to an empty list, since git could not answer.
func TestARecordedSelectionNeedsWhatGitCounts(t *testing.T) {
	t.Parallel()
	const unsaid = "git did not say what changed"
	run, ask := heldRun(t, goodOf("selection"))
	ask.Facts.Changed = nil
	if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordNotChecked, unsaid) {
		t.Errorf("no answer: got %+v", v)
	}
	ask.Facts.Changed = []string{}
	if v := proof.HoldRecorded(run, ask); v.Answer == proof.RecordUnjudged || said(v, proof.RecordNotChecked, unsaid) {
		t.Errorf("nothing changed: got %+v, want it judged", v)
	}
	ask.Facts.Changed, ask.Example, run.Run.Tree = nil, true, ""
	if v := proof.HoldRecorded(run, ask); said(v, proof.RecordNotChecked, unsaid) {
		t.Errorf("an example: got %+v, want it judged", v)
	}
}

// TestARecordedExampleIsHeldWithoutItsTree: a committed example is judged with no tree, no commit and no look at
// the files.
//
// Risk: an example that no proof can show green.
func TestARecordedExampleIsHeldWithoutItsTree(t *testing.T) {
	t.Parallel()
	for _, j := range everyGood() {
		run, ask := heldRun(t, j)
		run.Run.Tree, ask.Tree, ask.Commit, ask.Beside, ask.InTree, ask.Example = "", "", "", nil, nil, true
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s: got %+v", j.judge, v)
		}
	}
}

// TestARecordedExampleIsHeldToItsCommand: an example is excused its tree and never its command.
//
// Risk: a rule proven by an example that another program made.
func TestARecordedExampleIsHeldToItsCommand(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		with func(*proof.OpenedRun, *proof.RecordedAsk)
		want string
	}{
		"another command":    {func(_ *proof.OpenedRun, a *proof.RecordedAsk) { a.Words = []string{"npm", "run", "soft"} }, "another command"},
		"the command failed": {func(r *proof.OpenedRun, _ *proof.RecordedAsk) { r.Run.Commands[0].Exit = 1 }, "did not exit 0"},
	} {
		run, ask := heldRun(t, goodOf("schema"))
		run.Run.Tree, ask.Tree, ask.Commit, ask.Beside, ask.InTree, ask.Example = "", "", "", nil, nil, true
		c.with(&run, &ask)
		if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, c.want) {
			t.Errorf("%s: got %+v, want it refused: %s", name, v, c.want)
		}
	}
}

// TestARecordedJudgeUsesItsNames: each judge says which names of a project's line it reads.
//
// Risk: a number a project writes for a rule whose judge never looks at it.
func TestARecordedJudgeUsesItsNames(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"schema": {"migrations", "queries"}, "store-port": {"floors"}, "each-engine": {"floors"}, "crash-restart": {"workload"}, "restore": {"minimums"},
		"design-parts": {"design"}, "one-folder": {"folder"}, "reconnect": {"longest_wait_millis"}, "request-budget": {"request_budgets"},
		"field-vitals": {"days_old", "factors", "source"}, "dependency-health": {"private"}, "module-lag": {"shared"}, "separable-link": {"forbidden"},
	}
	for _, j := range proof.RecordedJudges() {
		if got, ok := proof.RecordedUses(j.Name); !ok || !slices.Equal(got, want[j.Name]) {
			t.Errorf("%s: got %q %t, want %q", j.Name, got, ok, want[j.Name])
		}
	}
	if _, ok := proof.RecordedUses("later"); ok {
		t.Error("a judge that is not there is answered")
	}
}

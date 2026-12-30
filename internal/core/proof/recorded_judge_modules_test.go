package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func moduleLine(p, module, required, latest string, behind int) string {
	return fmt.Sprintf(`{"item":"module","path":%q,"module":%q,"required":%q,"latest":%q,"latest_date":"2030-03-31","behind":%d}`,
		p, digest.Prefixed([]byte(module)), required, latest, behind)
}

func at(name, version string) model.Requirement {
	return model.Requirement{Name: name, Version: version, From: model.FromRegistry}
}

// modulesGood is two go.mod files that require two of a list's three modules, one of them in both.
func modulesGood() side {
	list, err := proof.ReadModuleList("shared.txt", []byte("s.test/one\ns.test/two\ns.test/none\n"))
	if err != nil {
		panic(err)
	}
	return side{
		judge: "module-lag",
		facts: proof.RecordFacts{Shared: list, Manifests: []proof.RecordedManifest{
			manifestOf("go.mod", "1", "x.test/a", model.EcosystemGo, at("s.test/one", "v1.2.0"), at("s.test/two", "v0.4.1"), at("other.test/o", "v1.0.0")),
			manifestOf("svc/go.mod", "2", "x.test/b", model.EcosystemGo, at("s.test/one", "v1.5.0")),
			manifestOf("package.json", "3", "s.test/none", model.EcosystemNode, from("s.test/none")),
		}},
		good: []string{
			moduleLine("go.mod", "s.test/one", "v1.2.0", "v1.5.3", 3), moduleLine("go.mod", "s.test/two", "v0.4.1", "v0.4.1", 0),
			moduleLine("svc/go.mod", "s.test/one", "v1.5.0", "v1.5.3", 0),
		},
	}
}

// numbers is each number said beside an answer, by its words.
func numbers(v proof.RecordVerdict) map[string]int64 {
	out := map[string]int64{}
	for _, p := range v.Uncompared {
		out[p.Why] = p.Count
	}
	return out
}

// TestASharedModuleIsHeldToTheGoModThatRequiresIt changes the good side at one place each.
//
// Risk: a run says how far a module lies behind that no go.mod requires so, or leaves one out in silence.
func TestASharedModuleIsHeldToTheGoModThatRequiresIt(t *testing.T) {
	t.Parallel()
	line := func(at int, with string) func(*side) { return func(j *side) { j.good[at] = with } }
	add := func(with string) func(*side) { return func(j *side) { j.good = append(j.good, with) } }
	requires := func(version string) func(*side) {
		return func(j *side) { j.facts.Manifests[1].Says.Requires[0].Version = version }
	}
	both := func(a, b func(*side)) func(*side) { return func(j *side) { a(j); b(j) } }
	const noItem = "a shared module has no item"
	const notRequired = "no shared module its go.mod requires"
	const pseudo = "v1.3.1-0.20300101000000-aaaaaaaaaaaa"
	for name, c := range map[string]struct {
		with   func(*side)
		answer proof.RecordAnswer
		why    string
	}{
		"a pseudo-version":    {both(requires(pseudo), line(2, moduleLine("svc/go.mod", "s.test/one", pseudo, "v1.5.3", 2))), proof.RecordNothingFound, ""},
		"newer than latest":   {both(requires("v1.6.0"), line(2, moduleLine("svc/go.mod", "s.test/one", "v1.6.0", "v1.5.3", 0))), proof.RecordNothingFound, ""},
		"a major apart":       {both(requires("v0.9.0"), line(2, moduleLine("svc/go.mod", "s.test/one", "v0.9.0", "v1.5.3", 7))), proof.RecordNothingFound, ""},
		"behind too few":      {line(0, moduleLine("go.mod", "s.test/one", "v1.2.0", "v1.5.3", 2)), proof.RecordRefused, "behind is not the minors"},
		"behind where newer":  {both(requires("v1.6.0"), line(2, moduleLine("svc/go.mod", "s.test/one", "v1.6.0", "v1.5.3", 1))), proof.RecordRefused, "behind is not the minors"},
		"another required":    {line(0, moduleLine("go.mod", "s.test/one", "v1.3.0", "v1.5.3", 2)), proof.RecordRefused, "required is not the go.mod's"},
		"a latest of no form": {line(0, moduleLine("go.mod", "s.test/one", "v1.2.0", "1.5.3", 3)), proof.RecordRefused, "is no version"},
		"a day after the run": {line(0, strings.Replace(moduleLine("go.mod", "s.test/one", "v1.2.0", "v1.5.3", 3), "2030-03-31", "2030-04-01", 1)), proof.RecordRefused, "latest_date is after"},
		"one left out":        {func(j *side) { j.good = j.good[1:] }, proof.RecordFinding, noItem},
		"one left out, one refused": {func(j *side) {
			j.good = []string{j.good[1], moduleLine("svc/go.mod", "s.test/two", "v0.4.1", "v0.4.1", 0)}
		}, proof.RecordRefused, notRequired},
		"no item at all":        {func(j *side) { j.good = []string{filler} }, proof.RecordNotChecked, "missing"},
		"one twice":             {add(moduleLine("go.mod", "s.test/two", "v0.4.1", "v0.4.1", 0)), proof.RecordRefused, "has an item already"},
		"one the list lacks":    {add(moduleLine("go.mod", "other.test/o", "v1.0.0", "v1.0.0", 0)), proof.RecordRefused, notRequired},
		"one of another go.mod": {add(moduleLine("svc/go.mod", "s.test/two", "v0.4.1", "v0.4.1", 0)), proof.RecordRefused, notRequired},
		"one of a package.json": {add(moduleLine("package.json", "s.test/none", "v0.4.1", "v0.4.1", 0)), proof.RecordRefused, notRequired},
		"no list":               {func(j *side) { j.facts.Shared = nil }, proof.RecordRefused, "names no shared list"},
		"none required":         {func(j *side) { j.facts.Manifests, j.good = j.facts.Manifests[2:], []string{filler} }, proof.RecordNotChecked, "no go.mod of the project requires"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := modulesGood()
			c.with(&j)
			v := judgeSupply(t, j, supplyBegan)
			if v.Answer != c.answer || c.answer != proof.RecordNothingFound && !said(v, c.answer, c.why) {
				t.Errorf("got %+v, want %d: %s", v, c.answer, c.why)
			}
			if _, apart := numbers(v)["a major apart, so behind is not compared"]; apart != (name == "a major apart") {
				t.Errorf("a major apart is said %t", apart)
			}
			if said := fmt.Sprintf("%+v", v); strings.Contains(said, "s.test") || strings.Contains(said, "sha256") {
				t.Errorf("the answer says a module: %s", said)
			}
		})
	}
}

// TestTheSharedListIsSaidByTwoNumbers: how many modules it has, and how many a go.mod requires.
//
// Risk: a list that got shorter reads as one that is whole.
func TestTheSharedListIsSaidByTwoNumbers(t *testing.T) {
	t.Parallel()
	const has, required = "modules in the project's shared list", "modules of the list that a go.mod requires"
	j := modulesGood()
	if got := numbers(judgeSupply(t, j, supplyBegan)); got[has] != 3 || got[required] != 2 {
		t.Errorf("got %v, want 3 in the list and 2 required", got)
	}
	const instead = "modules a replace applies to, judged by the version required and not by what is built"
	if _, ok := numbers(judgeSupply(t, j, supplyBegan))[instead]; ok {
		t.Error("a replace is said where none applies")
	}
	j.facts.Manifests[0].Says.Requires[0].Replaced = true
	j.facts.Manifests[0].Says.Requires[2].Replaced = true
	j.facts.Manifests[1].Says.Requires[0].Replaced = true
	if v := judgeSupply(t, j, supplyBegan); v.Answer != proof.RecordNothingFound || numbers(v)[instead] != 1 {
		t.Errorf("got %+v, want one module of the list said as replaced", v)
	}
	j.facts.Manifests = slices.Clone(j.facts.Manifests[2:])
	j.good = []string{filler}
	got := numbers(judgeSupply(t, j, supplyBegan))
	if n, ok := got[required]; got[has] != 3 || !ok || n != 0 {
		t.Errorf("got %v, want 3 in the list and 0 required", got)
	}
}

// TestAPairWhoseBadSideLeavesAModuleOutIsRed: the pair of a rule that asks each consumer's lag to be reported.
func TestAPairWhoseBadSideLeavesAModuleOutIsRed(t *testing.T) {
	t.Parallel()
	j := modulesGood()
	side := func(items []string) proof.Example {
		j := j
		j.good = items
		var files []model.File
		for p, data := range runFolder(t, "first", map[string]string{
			"record.jsonl": strings.Replace(recordText(j), `"began":"b"`, `"began":"`+supplyBegan+`"`, 1),
		}) {
			files = append(files, model.File{Path: p, Data: []byte(data)})
		}
		return proof.Example{Files: files}
	}
	rows := func(model.RuleID, string, []model.File) ([]proof.RecordedRow, error) {
		return []proof.RecordedRow{{Words: []string{"shelf", "list"}, Facts: j.facts}}, nil
	}
	w := porttest.NewWorld(t)
	cells, err := proof.RunHeld(t.Context(), w.Ports(), proof.Request{
		Root: w.Seed("/book", map[string]string{"README.md": "a book\n"}), Level: model.Isolated, Rows: rows,
		Failed: func(_ proof.Job, err error) { t.Error(err) },
		Jobs: []proof.Job{{Tool: proof.Program, Version: proof.Judging, Engine: proof.Judging, Trees: true, Cases: []proof.Case{{
			Rule:    "go.errors.1",
			Binding: model.Binding{Tool: proof.Program, Key: "record-a", Value: "module-lag", Pair: 1, PairPath: ".gragas/runs/first/record.jsonl"},
			Pair:    proof.Pair{Rule: "go.errors.1", Number: 1, Target: "config", Good: side(j.good), Bad: side(j.good[1:])},
		}}}},
	})
	if err != nil || len(cells) != 1 || cells[0].Result != model.TruthPass {
		t.Errorf("cells %+v, %v, want one that holds", cells, err)
	}
}

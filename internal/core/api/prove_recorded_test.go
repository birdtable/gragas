package coreapi_test

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	recordAt = ".gragas/runs/first/record.jsonl"
	runAt    = ".gragas/runs/first/run.json"
)

// judgedBy is a tested set that names gragas at a way of judging.
func judgedBy(judging string) *model.Tested {
	return &model.Tested{Tools: []model.Version{{Name: proof.Program, Version: judging}}, MinEngine: "0.1.0"}
}

// exampleOf is one side of a pair with one run whose record holds items: its run names no tree.
func exampleOf(items []string, more map[string]string) map[string]string {
	files := recordedFiles("", strings.Repeat("d", 40), 0, items)
	files[runAt] = strings.Replace(files[runAt], `"tree":"",`, "", 1)
	maps.Copy(files, more)
	return files
}

// lineOf is a checks file with one row for a rule.
func lineOf(rule, command, recorded string) string {
	return `{"checks":[{"command":"` + command + `","recorded":` + recorded + `,"rule":"` + rule + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
}

// schemaExample is a side whose line names its migration and its seven queries, one of which found rows.
func schemaExample(rows int) map[string]string {
	more := map[string]string{"db/0001.sql": "create table a (id int);\n"}
	items := []string{`{"item":"empty","tables":0}`,
		`{"item":"migration","path":"db/0001.sql","file":"` + digest.Prefixed([]byte(more["db/0001.sql"])) + `"}`, `{"item":"replayed","tables":1}`}
	var named []string
	for _, q := range slices.Sorted(slices.Values(model.SchemaQueries())) {
		at := "db/" + q + ".sql"
		more[at] = "select '" + q + "';\n"
		named = append(named, `"`+q+`":"`+at+`"`)
	}
	for i, q := range model.SchemaQueries() {
		found := 0
		if i == 0 {
			found = rows
		}
		items = append(items, fmt.Sprintf(`{"item":"query","query":%q,"file":%q,"rows":%d,"planted":1}`, q, digest.Prefixed([]byte(more["db/"+q+".sql"])), found))
	}
	more[checksPath] = lineOf("go.errors.1", "shelf prove", `{"migrations":["db/0001.sql"],"queries":{`+strings.Join(named, ",")+`}}`)
	return exampleOf(items, more)
}

// storeExample is a side of a rule that needs no line; a faulty one took a stale write for something else.
func storeExample(faulty bool, more map[string]string) map[string]string {
	items := slices.Clone(goodItems())
	if faulty {
		items[2] = strings.Replace(items[2], "conflict", "not-found", 1)
	}
	return exampleOf(items, more)
}

// with is side with one file changed by its text, or put in where old is empty.
func with(side map[string]string, file, old, text string) map[string]string {
	out := maps.Clone(side)
	if old != "" {
		text = strings.Replace(out[file], old, text, 1)
	}
	out[file] = text
	return out
}

// without is side without the files whose path begins with one of paths.
func without(side map[string]string, paths ...string) map[string]string {
	out := maps.Clone(side)
	maps.DeleteFunc(out, func(p, _ string) bool {
		return slices.ContainsFunc(paths, func(begin string) bool { return strings.HasPrefix(p, begin) })
	})
	return out
}

// recordedProof is a rulebook with one rule that a recorded run shows, by judge, with its pair, and more rules after it.
// It has the proof grid its last proof wrote, where grid is not empty. Its pair path is at, or the record of a first run.
type recordedProof struct {
	judge, grid, at string
	tested          *model.Tested
	good, bad       map[string]string
	more            []model.Rule
}

// seeded is that rulebook. No plugin is there, no step can be run and there is no sandbox to run it in.
func (r recordedProof) seeded(t *testing.T) (*porttest.World, model.Root, port.Ports) {
	t.Helper()
	w := tableWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json")...)
	seedGridAssets(t, w)
	w.Instant(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	first := recordedRow("go.errors.1", "active", r.judge)
	first.Pairs = []model.Pair{{Number: 1, Target: "config"}}
	first.Bindings[0].Pair, first.Bindings[0].PairPath = 1, cmp.Or(r.at, recordAt)
	book := model.Book{Identity: testedIdentity("0.1.0"), Structure: twoConcerns(), Sources: promotedSources(), Rules: append(goRules(first), r.more...)}
	book.Identity.Tested = r.tested
	files := map[string]string{}
	for name, text := range porttest.BookFiles(book) {
		files["book/"+name] = text
	}
	for name, side := range map[string]map[string]string{"good": r.good, "bad": r.bad} {
		for p, data := range side {
			files["book/pairs/go.errors.1/1/"+name+"/"+p] = data
		}
	}
	if r.grid != "" {
		files[proveGrid] = r.grid
	}
	root := w.Seed("/repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	ports := w.Ports()
	ports.Steps, ports.Sandbox = nil, nil
	return w, root, ports
}

// proofSaid is every finding of a proof, in one text.
func proofSaid(got coreapi.Proved) string {
	var out []string
	for _, f := range got.Findings {
		out = append(out, f.Msg)
	}
	return strings.Join(append(out, got.PairFindings...), "\n")
}

// TestAPairOfRecordedRunsProvesItsRule proves one rule by its pair of recorded runs. A side holds the line a project
// would, and is judged by it. Risk: a rule reads as proven by a run that was never judged, or by a refusal taken for a
// catch.
func TestAPairOfRecordedRunsProvesItsRule(t *testing.T) {
	t.Parallel()
	good, bad := schemaExample(0), schemaExample(2)
	fine, faulty := storeExample(false, nil), storeExample(true, nil)
	engines := func(floor string, found int) map[string]string {
		return exampleOf(storeItems(found), map[string]string{checksPath: lineOf("go.errors.1", "shelf prove", `{"floors":{"`+floor+`":40200}}`)})
	}
	// a side whose items name engine-b only where the row's judge does not read it
	beside := func(floor string, items ...string) map[string]string {
		return exampleOf(items, map[string]string{checksPath: lineOf("go.errors.1", "shelf prove", `{"floors":{"`+floor+`":1}}`)})
	}
	suite := func(failed string) string {
		return `{"item":"engine-run","engine":"engine-a","version":2,"floor":1,"known_bad":false,"tests":5,"failed":` + failed + `}`
	}
	const port, other = `{"item":"port-engines","engines":["engine-a"]}`, `{"item":"engine","engine":"engine-b","version":2,"floor":1}`
	selected := func(chosen ...string) map[string]string {
		return exampleOf([]string{`{"item":"selection","changed":[],"unplaced":[],"chosen":[],"all":["t1","t2"],"reasons":[]}`,
			`{"item":"planted","changed":["zz"],"unplaced":["zz"],"chosen":["` + strings.Join(chosen, `","`) + `"],"all":["t1","t2"],"reasons":["zz"]}`}, nil)
	}
	second := func(side, other map[string]string) map[string]string { // the run of other beside the one of side
		out := maps.Clone(side)
		for p, data := range other {
			if rest, in := strings.CutPrefix(p, ".gragas/runs/first/"); in {
				out[".gragas/runs/second/"+rest] = data
			}
		}
		return out
	}
	for name, c := range map[string]struct {
		judge     string
		good, bad map[string]string
		want      model.Truth
		said      string
	}{
		"each side by its own line":          {"schema", good, bad, model.TruthPass, ""},
		"no line, by the run's own command":  {"compare-write", fine, faulty, model.TruthPass, ""},
		"a bad side with nothing wrong":      {"schema", good, good, model.TruthFail, ""},
		"a good side with a fault":           {"schema", bad, bad, model.TruthFail, ""},
		"a judge that needs a line, no line": {"schema", without(good, checksPath), without(bad, checksPath), model.TruthNotRun, "not a migration of the project"},
		"no line on the bad side":            {"schema", good, without(bad, checksPath), model.TruthNotRun, "not a migration of the project"},
		"no line on the good side":           {"schema", without(good, checksPath), bad, model.TruthNotRun, "not a migration of the project"},
		"a line for another rule": {"compare-write", fine, storeExample(true, map[string]string{checksPath: lineOf("go.errors.2", "shelf prove", "{}")}),
			model.TruthNotRun, "names the rule"},
		"a line for another command": {"compare-write", fine, storeExample(true, map[string]string{checksPath: lineOf("go.errors.1", "shelf show", "{}")}),
			model.TruthNotRun, "another command than the example's own"},
		"a line of more than one command": {"compare-write", fine, storeExample(true, map[string]string{checksPath: lineOf("go.errors.1", "shelf prove || true", "{}")}),
			model.TruthNotRun, "not one plain command"},
		"a row that asks for no run, more than one command": {"compare-write", fine, storeExample(true, map[string]string{checksPath: strings.Replace(lineOf("go.errors.1", "shelf prove || true", "{}"), `"recorded":{},`, "", 1)}),
			model.TruthNotRun, "the command of the example's row is not one plain command"},
		"two rows, one with no run": {"compare-write", fine, storeExample(true, map[string]string{checksPath: strings.Replace(lineOf("go.errors.1", "shelf prove", "{}"), `}],`, `},{"command":"shelf again","recorded":{},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],`, 1)}),
			model.TruthNotRun, "no run by the command of its row"},
		"an engine of the line":            {"store-port", engines("engine-a", 400), engines("engine-a", 399), model.TruthPass, ""},
		"an engine of the line, never run": {"store-port", engines("engine-a", 400), engines("engine-b", 399), model.TruthNotRun, "engine-b"},
		"an engine only an engine-run item names": {"store-port", engines("engine-a", 400), beside("engine-b", append(storeItems(399),
			`{"item":"engine-run","engine":"engine-b","version":2,"floor":1,"known_bad":false,"tests":5,"failed":0}`)...), model.TruthNotRun, "engine-b"},
		"an engine only an engine item names": {"each-engine", beside("engine-a", port, suite("0")), beside("engine-b", port, suite("1"), other),
			model.TruthNotRun, "engine-b"},
		"no file counts as changed": {"selection", selected("t1", "t2"), selected("t1"), model.TruthPass, ""},
		"a line that is no JSON":    {"compare-write", fine, storeExample(true, map[string]string{checksPath: "{"}), model.TruthNotRun, "the example's line"},
		"a name its judge does not read": {"compare-write", fine, storeExample(true, map[string]string{checksPath: lineOf("go.errors.1", "shelf prove", `{"floors":{"engine-a":1}}`)}),
			model.TruthNotRun, "recorded.floors"},
		"a named file that is not there": {"schema", good, without(bad, "db/0001.sql"), model.TruthNotRun, `"db/0001.sql", which the example's row names, is no file of the example`},
		"a named file with other bytes":  {"schema", good, with(bad, "db/0001.sql", "id int", "id text"), model.TruthNotRun, "a migration of the project did not run"},
		"a judge nobody has":             {"compare-wrote", fine, faulty, model.TruthNotRun, "no judge of that name"},
		"a run that names its tree": {"compare-write", fine, with(faulty, runAt, `"format":2,`, `"format":2,"tree":"`+strings.Repeat("e", 40)+`",`),
			model.TruthNotRun, "names a tree"},
		"a command that did not exit 0":     {"compare-write", fine, with(faulty, runAt, `"exit":0`, `"exit":1`), model.TruthNotRun, "did not exit 0"},
		"an item left out of the bad side":  {"compare-write", fine, exampleOf(goodItems()[:3], nil), model.TruthNotRun, "missing"},
		"an item left out of the good side": {"compare-write", exampleOf(goodItems()[:3], nil), faulty, model.TruthNotRun, "missing"},
		"no run on the bad side":            {"schema", good, without(bad, ".gragas/runs/"), model.TruthNotRun, "holds no recorded run"},
		"no run on the good side":           {"schema", without(good, ".gragas/runs/"), bad, model.TruthNotRun, "holds no recorded run"},
		"a run without its record":          {"compare-write", fine, without(faulty, recordAt), model.TruthNotRun, "record.jsonl"},
		"a run that names no record": {"compare-write", fine, with(without(faulty, recordAt), runAt, "", strings.Split(faulty[runAt], `"outputs":[`)[0]+`"outputs":[]}]}`),
			model.TruthNotRun, "the run holds no record.jsonl"},
		"two runs, each judged":                         {"compare-write", second(fine, fine), second(faulty, fine), model.TruthPass, ""},
		"a good side with a fault in its other run":     {"compare-write", second(fine, faulty), faulty, model.TruthNotRun, `run "second": the fault is in this run`},
		"a bad side with its fault in another run":      {"compare-write", fine, second(fine, faulty), model.TruthNotRun, `run "second": the fault is in this run`},
		"a bad side with a fault in its other run, too": {"compare-write", fine, second(faulty, faulty), model.TruthNotRun, `run "second": the fault is in this run`},
		"two runs, one refused": {"compare-write", fine, with(second(faulty, fine), ".gragas/runs/second/run.json", `"exit":0`, `"exit":1`),
			model.TruthNotRun, `run "second"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, root, ports := recordedProof{judge: c.judge, tested: judgedBy(proof.Judging), good: c.good, bad: c.bad}.seeded(t)
			got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Cells) != 1 || got.Cells[0].Result != c.want {
				t.Fatalf("cells %+v, want one that is %s: %s", got.Cells, c.want, proofSaid(got))
			}
			if said := proofSaid(got); !strings.Contains(said, c.said) {
				t.Errorf("%q is not said: %s", c.said, said)
			}
			if (got.Word == model.Done) != (c.want == model.TruthPass) {
				t.Errorf("the word is %s for a cell that is %s", got.Word, c.want)
			}
		})
	}
}

// TestACellOfGragasNamesItsWayOfJudging proves a rule and proves it again. Its cell names gragas and how it judges, no
// adapter, and the isolated level under either level asked, and a second proof has nothing to run. Risk: a cell that
// outlives the judging it was made by.
func TestACellOfGragasNamesItsWayOfJudging(t *testing.T) {
	t.Parallel()
	for _, level := range []model.Level{model.Isolated, model.Sandboxed} {
		t.Run(string(level), func(t *testing.T) {
			t.Parallel()
			_, root, ports := recordedProof{judge: "schema", tested: judgedBy(proof.Judging), good: schemaExample(0), bad: schemaExample(1)}.seeded(t)
			ask := proveAsk(root, false)
			ask.Level = level
			dry, err := coreapi.Prove(t.Context(), ports, ask)
			if err != nil || dry.Run != 1 || len(dry.Planned) != 1 || dry.Planned[0].Raised != "" || dry.Wrote {
				t.Fatalf("a dry run plans one case, at no other level, and writes nothing: %+v, %v", dry, err)
			}
			ask.Apply = true
			got, err := coreapi.Prove(t.Context(), ports, ask)
			if err != nil || len(got.Cells) != 1 {
				t.Fatalf("got %+v, %v", got, err)
			}
			c := got.Cells[0]
			if c.Tool != proof.Program || c.ToolVersion != proof.Judging || c.Adapter != "" || c.Reached != model.ProofLevel(model.Isolated) || c.Result != model.TruthPass {
				t.Errorf("the cell is %+v", c)
			}
			again, err := coreapi.Prove(t.Context(), ports, ask)
			if err != nil || again.Run != 0 || again.Wrote || len(again.Cells) != 1 {
				t.Errorf("a second proof runs %d cases, wrote %v: %v", again.Run, again.Wrote, err)
			}
		})
	}
}

// TestATestedSetIsHeldToTheWayOfJudging proves one rule under several tested sets. Risk: a cell stands for a way of
// judging this gragas does not judge by.
func TestATestedSetIsHeldToTheWayOfJudging(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tested  *model.Tested
		missing string
		proven  bool
	}{
		"its own":                {judgedBy(proof.Judging), "", true},
		"no set":                 {nil, "", true},
		"another way of judging": {judgedBy("judging-1"), "names gragas judging-1, and this one judges by " + proof.Judging, false},
		"a set without gragas":   {&model.Tested{Tools: []model.Version{{Name: "lint-a", Version: "1.0.0"}}, MinEngine: "0.1.0"}, "names no version of gragas, and this one judges by " + proof.Judging, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, root, ports := recordedProof{judge: "schema", tested: c.tested, good: schemaExample(0), bad: schemaExample(1)}.seeded(t)
			got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
			if err != nil {
				t.Fatal(err)
			}
			proven := len(got.Cells) == 1 && got.Cells[0].Result == model.TruthPass
			if proven != c.proven || !strings.Contains(got.Missing[proof.Program], c.missing) || c.proven != (got.Missing[proof.Program] == "") {
				t.Errorf("proven %v, missing %q, cells %+v", proven, got.Missing[proof.Program], got.Cells)
			}
			if slices.Contains(got.Unserved, proof.Program) == c.proven {
				t.Errorf("unserved %v", got.Unserved)
			}
		})
	}
}

// TestAPluginOfGragasNameIsNotAskedItsVersion proves with no tested set and an installed plugin whose tool is gragas,
// with no step and no sandbox to ask it by. Risk: a program is started for a pair that starts none, or gragas is said
// missing beside its own passing cell.
func TestAPluginOfGragasNameIsNotAskedItsVersion(t *testing.T) {
	t.Parallel()
	w, root, ports := recordedProof{judge: "schema", good: schemaExample(0), bad: schemaExample(1)}.seeded(t)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = proof.Program
	w.PluginsOf().Install(string(root), model.PluginRef{Name: proof.Program, Version: "1.0.0"}, p)
	got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass || got.Missing[proof.Program] != "" || slices.Contains(got.Unversioned, proof.Program) {
		t.Errorf("missing %q, unversioned %v, cells %+v", got.Missing[proof.Program], got.Unversioned, got.Cells)
	}
}

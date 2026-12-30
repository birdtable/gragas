package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// plainToo gives go.errors.2 a binding of eslint that names no checker, its
// examples placed at path.
func plainToo(path string) func(*model.Book) {
	return func(b *model.Book) {
		r := &b.Rules[1]
		r.Status = model.Active
		r.Pairs = []model.Pair{{Number: 1, Target: model.TargetSource}}
		r.Bindings = []model.Binding{{Tool: "eslint", Target: model.TargetSource, Key: "log-once", Value: true, Severity: model.SeverityError, Pair: 1, PairPath: path}}
	}
}

// bothKinds is checkerProveWorld with a plain rule beside the checker's, the
// checker's examples at checked and the plain one's at plain, each a
// package.json that answers no import, or Go.
func bothKinds(t *testing.T, checked, plain string, more map[string]string) proveWorld {
	t.Helper()
	files := map[string]string{}
	for rule, at := range map[string]string{"go.errors.1": checked, "go.errors.2": plain} {
		good, bad := "package x\n", "package x // bad\n"
		if at == "package.json" {
			good, bad = "{}\n", `{"a":1}`+"\n"
		}
		files["book/pairs/"+rule+"/1/good.go"], files["book/pairs/"+rule+"/1/bad.go"] = good, bad
	}
	maps.Copy(files, more)
	pw, _ := checkerProveWorld(t, "..", files, pairsAt(checked), plainToo(plain))
	pw.standin.Facts.CodeConfigs = []string{"package.json"}
	pw.steps.bad = checked + ":1:wrap-errors:wrap the error\n" + plain + ":1:log-once:log it once\n"
	return pw
}

// proved proves and applies, and answers the rule of each cell that passed.
func proved(t *testing.T, pw proveWorld) (coreapi.Proved, []string) {
	t.Helper()
	got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	var passed []string
	for _, c := range got.Cells {
		if c.Result == model.TruthPass {
			rule, _, _ := strings.Cut(c.Binding, "#")
			passed = append(passed, rule)
		}
	}
	slices.Sort(passed)
	return got, passed
}

// agedIn is what check says of the proofs in pw, and the rules whose cell of
// cells a release keeps.
func agedIn(t *testing.T, pw proveWorld, cells []model.Cell) (said string, kept []string) {
	t.Helper()
	var lines []string
	for _, f := range proofCheck(t, pw.w, pw.root, true).Proof {
		lines = append(lines, f.Entity+": "+f.Msg)
	}
	rep, err := coreapi.LoadBook(t.Context(), pw.ports, pw.root)
	if err != nil || len(rep.Findings) > 0 {
		t.Fatalf("the rulebook: %v, %+v", err, rep.Findings)
	}
	held, _, err := coreapi.ReleaseCells(t.Context(), pw.ports, pw.root, rep, cells)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range held {
		rule, _, _ := strings.Cut(c.Binding, "#")
		kept = append(kept, rule)
	}
	slices.Sort(kept)
	return strings.Join(lines, "\n"), kept
}

// TestACellProvenWithACheckerIsNotOld: check and a release count a cell's key
// as prove made it. Risk: every proof of the tool old the moment it is written,
// and a release that ships its rules without them.
func TestACellProvenWithACheckerIsNotOld(t *testing.T) {
	t.Parallel()
	pw := bothKinds(t, "errors.go", "log.go", nil)
	got, passed := proved(t, pw)
	both := []string{"go.errors.1", "go.errors.2"}
	if !slices.Equal(passed, both) {
		t.Fatalf("passed %q of %+v, %q", passed, got.Cells, got.Unconfigured)
	}
	if said, kept := agedIn(t, pw, got.Cells); said != "" || !slices.Equal(kept, both) {
		t.Errorf("check said %q and a release keeps %q; want nothing and both", said, kept)
	}
}

// TestAChangedCheckerAgesItsOwnRulesAlone: Risk: a plain rule's proof lost to
// a checker it has nothing of, or a checker's rule that keeps a proof of other
// code.
func TestAChangedCheckerAgesItsOwnRulesAlone(t *testing.T) {
	t.Parallel()
	before := bothKinds(t, "errors.go", "log.go", nil)
	got, passed := proved(t, before)
	if len(passed) != 2 {
		t.Fatalf("passed %q of %+v", passed, got.Cells)
	}
	grid := read(t, before.w, before.root, proveGrid)
	for name, more := range map[string]map[string]string{
		"changed":   {builtChecker: "export default 2\n"},
		"not built": {builtChecker: "", "checkers/wrap-plugin/src/index.ts": "x\n"},
		"gone":      {builtChecker: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			more[proveGrid] = grid
			pw := bothKinds(t, "errors.go", "log.go", more)
			said, kept := agedIn(t, pw, got.Cells)
			if !strings.Contains(said, "go.errors.1") || strings.Contains(said, "go.errors.2") || !slices.Equal(kept, []string{"go.errors.2"}) {
				t.Errorf("check said %q and a release keeps %q; want go.errors.1 alone old", said, kept)
			}
		})
	}
}

// TestAPlainRuleRunAtTheSandboxedLevelImportsNoChecker: its example has the
// name of a config file, so it is run where Node cannot load a checker. Risk:
// a built checker costs a rule that names none its proof.
func TestAPlainRuleRunAtTheSandboxedLevelImportsNoChecker(t *testing.T) {
	t.Parallel()
	pw := bothKinds(t, "errors.go", "package.json", nil)
	got, passed := proved(t, pw)
	if !slices.Equal(passed, []string{"go.errors.1", "go.errors.2"}) {
		t.Fatalf("passed %q of %+v, %q", passed, got.Cells, got.Unconfigured)
	}
	raised, imports := 0, 0
	for _, pr := range pw.w.Prepared {
		for _, f := range pr.Config {
			if strings.Contains(string(f.Data), "import ") {
				imports++
				if pr.Level == model.Sandboxed {
					t.Errorf("a sandboxed side holds %q", f.Data)
				}
			}
		}
		if pr.Level == model.Sandboxed {
			raised++
		}
	}
	if raised == 0 || imports == 0 {
		t.Errorf("%d sides raised and %d presets with an import; want some of each", raised, imports)
	}
	if said, kept := agedIn(t, pw, got.Cells); said != "" || len(kept) != 2 {
		t.Errorf("check said %q and a release keeps %q; want nothing and both", said, kept)
	}
}

// TestACheckersRuleWhoseExampleIsRaisedIsSaidBeforeTheRun: Risk: the run
// starts and fails in Node's own words.
func TestACheckersRuleWhoseExampleIsRaisedIsSaidBeforeTheRun(t *testing.T) {
	t.Parallel()
	pw := bothKinds(t, "package.json", "log.go", nil)
	got, passed := proved(t, pw)
	said := strings.Join(got.Unconfigured, "\n")
	if !slices.Equal(passed, []string{"go.errors.2"}) || len(got.Cells) != 1 ||
		!strings.Contains(said, "go.errors.1") || !strings.Contains(said, "name of a config file") || strings.Contains(said, "go.errors.2") {
		t.Errorf("passed %q of %+v, said %q; want the plain rule proven and the checker's said", passed, got.Cells, said)
	}
	for _, pr := range pw.w.Prepared {
		if pr.Level == model.Sandboxed {
			t.Errorf("a side was run at the sandboxed level: %+v", pr.Fixtures)
		}
	}
}

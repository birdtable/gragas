package root

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// steppedErr is a refusal of the state folder as host/fs words one: a fix of
// one step in its words, and one of more in Steps alone.
type steppedErr struct {
	says  string
	steps []string
}

func (e steppedErr) Error() string   { return e.says }
func (e steppedErr) Steps() []string { return e.steps }

func oneStep() error {
	return steppedErr{"others can write the state folder: chmod o-w state", []string{"chmod o-w state"}}
}

func twoSteps() error {
	return steppedErr{"others can write the state folder", []string{"chmod o-w state", "chmod o-w above"}}
}

// refusingLock refuses the run lock with take, and every wait for the log lock
// with wait, where they are set.
type refusingLock struct {
	port.Lock
	take, wait error
}

func (k *refusingLock) wrap(l port.Lock) { k.Lock = l }

func (k *refusingLock) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if k.take != nil && which == model.RunLock {
		return model.Hold{}, k.take
	}
	return k.Lock.Take(ctx, root, which)
}

func (k *refusingLock) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if k.wait != nil && which == model.LogLock {
		return model.Hold{}, k.wait
	}
	return k.Lock.Wait(ctx, root, which)
}

// answered is the one JSON document out holds.
func answered(t *testing.T, out string) coreapi.Result {
	t.Helper()
	var r coreapi.Result
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, out)
	}
	return r
}

// TestTheFixOfARefusedStateFolderIsWhereTheAnswerSaysIt is the contract of a
// run lock refused on the state folder: a fix of one step is in msg, with no
// next, as it was; a fix of two is out of msg, and hint and next hold it, the
// steps joined by newlines. On a screen each of the two is a line of its own.
// Risk: a fix that is in neither place, or one command made of two.
// Planted: the ending made without the steps.
func TestTheFixOfARefusedStateFolderIsWhereTheAnswerSaysIt(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		err       error
		msg, next string
	}{
		{"one step", oneStep(), "could not be taken: others can write the state folder: chmod o-w state", ""},
		{"two steps", twoSteps(), "could not be taken: others can write the state folder", "chmod o-w state\nchmod o-w above"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lock := func(p *Process) { p.World.Lock = &refusingLock{take: c.err} }
			code, _, out := cacheRun(t.Context(), t, world(t), lock, "--apply", "--json")
			r := answered(t, out.String())
			if code != exit.Failed || !strings.HasSuffix(r.Msg, c.msg) || r.Next != c.next || r.Error == nil || r.Error.Hint != c.next {
				t.Errorf("exit %d, answer %+v, error %+v; want msg to end %q, next and hint %q", code, r, r.Error, c.msg, c.next)
			}
			code, sc, _ := cacheRun(t.Context(), t, world(t), lock, "--apply")
			lines := strings.Split(sc.output(), "\n")
			for step := range strings.SplitSeq(c.next, "\n") {
				if step != "" && !holdsLine(lines, step) {
					t.Errorf("exit %d, no line is %q alone:\n%s", code, step, sc.output())
				}
			}
		})
	}
}

// holdsLine is whether one of lines is want, the screen's own indent apart.
func holdsLine(lines []string, want string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) == want {
			return true
		}
	}
	return false
}

// TestTheFixOfARefusedSettingsFileIsWhereTheAnswerSaysIt is the same contract
// for the settings file: a fix of one step stays in msg, and next is still the
// line it was; a fix of two is in hint and next. Risk: next says to edit the
// file when the file's writers are what is wrong, and the fix is nowhere.
// Planted: the steps of the problem left out of the ending.
func TestTheFixOfARefusedSettingsFileIsWhereTheAnswerSaysIt(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		problem   config.Problem
		msg, next string
	}{
		{"one step", config.Problem{Kind: config.Refused, What: "it is not read. Fix it with `chmod o-w s.yaml`"},
			"it is not read. Fix it with `chmod o-w s.yaml`", "edit the settings file"},
		{"two steps", config.Problem{Kind: config.Refused, What: "it is not read", Steps: []string{"chmod o-w s.yaml", "chmod o-w above"}},
			"it is not read", "chmod o-w s.yaml\nchmod o-w above"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p, out := process(t, world(t), "cache", "clear", "--json")
			p.Problem = &c.problem
			code, _ := executeSaid(t.Context(), t, p)
			r := answered(t, out.String())
			if code != exit.Refused || r.Msg != c.msg || r.Next != c.next || r.Error == nil || r.Error.Hint != c.next {
				t.Errorf("exit %d, answer %+v, error %+v; want msg %q, next and hint %q", code, r, r.Error, c.msg, c.next)
			}
		})
	}
}

// TestALogThatIsNotWrittenSaysItsFix: a warning that the run has no record, for
// a state folder whose fix takes two steps, gives each step in a warning of its
// own, and one step stays in the words. Risk: the only word of a missing record
// says no way to put it right. Planted: the steps not said.
func TestALogThatIsNotWrittenSaysItsFix(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		err  error
		want int
	}{{"one step", oneStep(), 0}, {"two steps", twoSteps(), 2}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			code, sc, _ := cacheRun(t.Context(), t, world(t), func(p *Process) { p.World.Lock = &refusingLock{wait: c.err} }, "--apply")
			said := strings.Join(sc.diag.Said, "\n")
			if code != exit.Done || !strings.Contains(said, "this run has no record") || !strings.Contains(said, "chmod o-w state") {
				t.Errorf("exit %d, want done, the missing record and its fix said:\n%s", code, said)
			}
			if got := strings.Count(said, "to fix it, type: "); got != c.want {
				t.Errorf("%d steps are said apart, want %d:\n%s", got, c.want, said)
			}
		})
	}
}

// stepless is where a failed ending in the Go source src is worded by an error
// and carries no steps, and how many endings worded by one it read.
func stepless(name string, src any) (bad []string, read int, err error) {
	files := token.NewFileSet()
	f, err := parser.ParseFile(files, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, 0, err
	}
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		var failed, worded, steps bool
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, _ := kv.Key.(*ast.Ident)
			if key == nil {
				continue
			}
			switch strings.ToLower(key.Name) {
			case "word":
				sel, ok := kv.Value.(*ast.SelectorExpr)
				failed = ok && sel.Sel.Name == "Failed"
			case "what":
				worded = wordedByAnError(kv.Value)
			case "steps":
				steps = true
			}
		}
		if failed && worded {
			read++
			if !steps {
				bad = append(bad, files.Position(lit.Pos()).String())
			}
		}
		return true
	})
	return bad, read, nil
}

// wordedByAnError is whether e calls an Error method, or takes the sentence of
// a kit.Said, which holds an error's words.
func wordedByAnError(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			on, _ := sel.X.(*ast.Ident)
			found = found || sel.Sel.Name == "Error" || on != nil && on.Name == "said" && sel.Sel.Name == "What"
		}
		return !found
	})
	return found
}

// TestEveryFailureWordedByAnErrorCarriesItsSteps reads the source of the
// command tree: an ending that is failed and takes its words from an error
// carries the steps those words leave out (model.StepsOf). Risk: one command
// that says a folder is not trusted and gives no line to type, on the one
// system where the fix takes two. The planted endings are red without the
// steps, and green with them.
func TestEveryFailureWordedByAnErrorCarriesItsSteps(t *testing.T) {
	t.Parallel()
	const plant = `package p
var a = ending{word: model.Failed, what: "x: " + err.Error()}
var b = kit.Ending{Word: model.Failed, What: s.WithRun(said.What)}
var c = ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)}
var d = ending{word: model.Failed, what: "no error's words"}
`
	bad, read, err := stepless("plant.go", plant)
	if err != nil || read != 3 || len(bad) != 2 {
		t.Fatalf("the planted endings gave %v of %d, %v; want 2 of 3", bad, read, err)
	}
	total := 0
	for _, e := range repotest.List(t, "..", "") {
		path := filepath.Join("..", filepath.FromSlash(e.Path))
		if e.Dir || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		bad, read, err := stepless(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		total += read
		for _, at := range bad {
			t.Errorf("%s: a failure worded by an error carries no steps: add model.StepsOf of that error", at)
		}
	}
	if total == 0 {
		t.Fatal("no ending worded by an error was read; the check read nothing")
	}
}

package tool_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// The places outside the project, the settings row and the tools file's line,
// of a grant that has a script form: what each names is a script, and its
// first line says whether the grant's interpreter runs it.

// ownManifest is where scriptPlace's grant says the package's manifest is in
// a project: the place a pinned find never takes.
const ownManifest = "node_modules/lint-a/package.json"

// scriptManifest is a manifest serving lint-a by a script grant whose
// interpreter is node.
func scriptManifest() plugin.Tool {
	m := scriptGrant(ownManifest, "/tools/lint-a")
	m.Tool = "lint-a"
	return m
}

// placed is a Tool that finds lint-a for root at at, named by the settings or,
// with inTools, by the tools file, on a PATH of the folder node is in. Self is
// this test binary, so a step at the sandboxed level is held by the fake child.
func placed(t *testing.T, root, at, path string, inTools bool) *tool.Tool {
	t.Helper()
	c := tool.Config{Path: path, Lang: "C", VersionWait: versionWait, Self: self(t)}
	if inTools {
		c.Machine = map[string]string{"lint-a@1.2.3": at}
	} else {
		c.Paths = map[string]map[string]string{root: {"lint-a@1.2.3": at}}
	}
	return tool.New(c)
}

// scriptScope is a pinned scope over root with m, at the level both its floor and
// its scratch folder reach, noting to n.
func scriptScope(t *testing.T, root string, m plugin.Tool, level model.Level, n *notes) plugin.Scope {
	t.Helper()
	return plugin.Scope{Manifest: m, Root: model.Root(root), Floor: plugin.Level(level), Note: n.note,
		Scratch: model.Scratch{Dir: private(t), Level: level, Seconds: 60}}
}

// TestAScriptNamedOutsideTheProjectRunsAsTheGrantsInterpreter: a script the
// settings or the tools file name, by its own path or by the link a package
// manager makes, whose first line names the grant's interpreter by its path or
// through env, is run by that interpreter as the PATH finds it, with the script
// first, for the version ask and for the step, at both levels; and both are
// journalled with the script. The project holds a copy of its own, which is
// not the one that runs. Risk: a node tool, which is a script, that no run
// behind the block can start, since the block starts no #! script.
// Planted: the interpreter never read from the place (every row red).
func TestAScriptNamedOutsideTheProjectRunsAsTheGrantsInterpreter(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		level                   model.Level
		inTools, linked, byPath bool
	}{
		"the settings, isolated":                          {level: model.Isolated},
		"the settings, sandboxed":                         {level: model.Sandboxed},
		"the settings, by the package manager's link":     {level: model.Sandboxed, linked: true},
		"the settings, the interpreter named by its path": {level: model.Sandboxed, byPath: true},
		"the tools file, isolated":                        {level: model.Isolated, inTools: true},
		"the tools file, sandboxed":                       {level: model.Sandboxed, inTools: true, linked: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, away := private(t), private(t)
			nodeAt := program(t, private(t)+"/node", node())
			line := viaEnv(t, "node")
			if c.byPath {
				line = "#!" + nodeAt
			}
			own := script(t, root+"/node_modules/lint-a/bin/lint.js", line)
			at := script(t, away+"/node_modules/lint-a/bin/lint.js", line)
			named := at
			if c.linked {
				named = away + "/node_modules/.bin/lint-a"
				if err := os.MkdirAll(filepath.Dir(named), 0o700); err != nil {
					t.Fatal(err)
				}
				testenv.Link(t, at, named)
			}
			n := &notes{}
			tl := placed(t, root, named, filepath.Dir(nodeAt), c.inTools)
			r, err := tl.Bind(t.Context(), scriptScope(t, root, scriptManifest(), c.level, n))
			if startsNothing(t, at) {
				notStarted(t, name, err)
				return
			}
			if err != nil {
				t.Fatalf("Bind = %v; want the script %s found, run by node", err, at)
			}
			if f := r.Tool(); f.Path != nodeAt || f.Script != at || f.Version != "1.2.3" {
				t.Fatalf("found %+v; want the program %s and the script %s", f, nodeAt, at)
			}
			res, err := stepRunOf(t, r, "-e", "x")
			if want := "script=" + filepath.FromSlash(at) + "\n-e\nx\n"; err != nil || text(t, res.Stdout) != want {
				t.Fatalf("the step = %q, %v; want %q", text(t, res.Stdout), err, want)
			}
			for _, got := range slices.Concat(n.asks(), n.all()) {
				if got.Program != nodeAt || got.Script != at {
					t.Errorf("noted %+v; want the program %s and the script %s", got, nodeAt, at)
				}
			}
			if len(n.asks()) != 1 || len(n.all()) != 1 {
				t.Errorf("noted %d version asks and %d steps, want one of each", len(n.asks()), len(n.all()))
			}
			for _, ran := range tl.Ran() {
				if len(ran.Argv) < 2 || ran.Argv[0] != nodeAt || filepath.ToSlash(ran.Argv[1]) != at || slices.Contains(ran.Argv, own) {
					t.Errorf("ran %q; want %s with the script %s first", ran.Argv, nodeAt, at)
				}
			}
		})
	}
}

// TestAScriptBelowTheProjectIsPassedOverThoughItsInterpreterIsNot: a script
// the settings or the tools file name that lies below the project, or is a
// link into it, is passed over by a pinned find as any program there is, though
// the interpreter that would run it lies outside, and whether or not one is on the
// PATH: nothing is started and the step is not ready. Risk: a script a
// commit put in the project, run because the program judged was node.
// Planted: passedOver given the interpreter in place of the script (each row red).
func TestAScriptBelowTheProjectIsPassedOverThoughItsInterpreterIsNot(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ inTools, linked, noNode bool }{
		"the settings, below the project":          {},
		"the settings, a link into the project":    {linked: true},
		"the settings, with no node on the PATH":   {noNode: true},
		"the tools file, below the project":        {inTools: true},
		"the tools file, a link into the project":  {inTools: true, linked: true},
		"the tools file, with no node on the PATH": {inTools: true, noNode: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, path := private(t), private(t)
			if !c.noNode {
				program(t, path+"/node", node())
			}
			named := script(t, root+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
			if c.linked {
				in := named
				named = private(t) + "/lint-a"
				testenv.Link(t, in, named)
			}
			n := &notes{}
			tl := placed(t, root, named, path, c.inTools)
			_, err := tl.Bind(t.Context(), scriptScope(t, root, scriptManifest(), model.Isolated, n))
			endsAs(t, err, "a pinned find passes it over", port.ErrStepNotReady)
			if len(tl.Ran()) != 0 || len(n.asks()) != 0 {
				t.Errorf("%d runs started and %d version asks noted; want none", len(tl.Ran()), len(n.asks()))
			}
		})
	}
}

// TestAScriptOfAnotherInterpreterIsRunAsItself: a shim in another
// interpreter, a script that gives the grant's interpreter an option, a program
// that is no script, and a script of the declared interpreter under a grant with no
// script form are each started as the program they are, as before a place's
// script was read; and behind the block, where the held child starts no #!
// script, the refusal of a script, of the step and of the version ask, says to
// name the package's own script, or, where the grant names no interpreter, that
// it names none and to name the tool's own program; that of a program says
// neither.
// Risk: a shim of a shell handed to node as if it were JavaScript, an option
// on the script's line dropped unseen, or a person told to name the very script
// that was refused.
// Planted: any script taken for the interpreter's own (the first two rows red);
// the grant with no interpreter given the script's advice (the last row red).
func TestAScriptOfAnotherInterpreterIsRunAsItself(t *testing.T) {
	t.Parallel()
	const ofScript, ofProgram = "name the package's own script", "the plugin's grant names no interpreter for lint-a, so the block may start no script in its place: name lint-a's own program, not a script"
	advised := func(t *testing.T, leg string, err error, want string) {
		t.Helper()
		for _, advice := range []string{ofScript, ofProgram} {
			if says := strings.Contains(err.Error(), advice); says != (advice == want) {
				t.Errorf("%s: the refusal %v; says %q: %v, want %v", leg, err, advice, says, advice == want)
			}
		}
	}
	for name, c := range map[string]struct {
		line     func(node, sh string) string
		manifest plugin.Tool
		advice   string
	}{
		"a shim of another interpreter":   {func(_, sh string) string { return "#!" + sh }, scriptManifest(), ofScript},
		"an option of the interpreter":    {func(node, _ string) string { return "#!" + node + " --flag" }, scriptManifest(), ofScript},
		"no script":                       {nil, scriptManifest(), ""},
		"a grant that names no such form": {func(node, _ string) string { return "#!" + node }, stepManifest(), ofProgram},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, away := private(t), private(t)
			nodeAt := program(t, private(t)+"/node", []fake.Step{lintVersion()})
			sh := built(t, private(t)+"/sh", lintVersion())
			at := away + "/node_modules/lint-a/bin/lint-a"
			if c.line == nil {
				at = built(t, at, lintVersion())
			} else {
				at = script(t, at, c.line(nodeAt, sh))
			}
			tl := placed(t, root, at, filepath.Dir(nodeAt), false)
			s := scriptScope(t, root, c.manifest, model.Sandboxed, &notes{})
			r, err := tl.Bind(t.Context(), s)
			if c.line != nil && startsNothing(t, at) {
				notStarted(t, name, err)
				return
			}
			if err != nil {
				t.Fatalf("Bind = %v; want %s found", err, at)
			}
			if f := r.Tool(); f.Path != at || f.Script != "" {
				t.Fatalf("found %+v; want the program %s and no script", f, at)
			}
			setMode(t, s.Scratch.Dir, "not started")
			_, err = stepRunOf(t, r)
			endsAs(t, err, "was not started behind the block", port.ErrRefused)
			advised(t, "the step", err, c.advice)

			held := blocked(t, root, at)
			held.Path = filepath.Dir(nodeAt)
			asks := tool.New(held)
			versionIn(t, asks, "not started")
			_, err = asks.Bind(t.Context(), scriptScope(t, root, c.manifest, model.Sandboxed, &notes{}))
			refusedBehind(t, "the version ask", err)
			if err != nil {
				advised(t, "the version ask", err, c.advice)
			}
		})
	}
}

// TestAScriptThatChangesAfterTheFindIsStillTheInterpretersArgument: a script
// whose first line names another program once it is found is started as it was
// found, as the argument of the grant's interpreter; the program its new line
// names is never started. Risk: a script changed between the find and the
// start that picks the program of the step.
// Planted: the script started as the program (red, as the other program runs).
func TestAScriptThatChangesAfterTheFindIsStillTheInterpretersArgument(t *testing.T) {
	t.Parallel()
	root := private(t)
	nodeAt := program(t, private(t)+"/node", node())
	mark := private(t) + "/other"
	other := built(t, private(t)+"/other", fake.WriteFile(mark, "x"), lintVersion())
	at := script(t, private(t)+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
	tl := placed(t, root, at, filepath.Dir(nodeAt), false)
	r, err := tl.Bind(t.Context(), scriptScope(t, root, scriptManifest(), model.Isolated, &notes{}))
	if startsNothing(t, at) {
		notStarted(t, "a script that will change", err)
		return
	}
	if err != nil {
		t.Fatalf("Bind = %v", err)
	}
	script(t, at, "#!"+other)
	res, err := stepRunOf(t, r)
	if want := "script=" + filepath.FromSlash(at) + "\n"; err != nil || text(t, res.Stdout) != want || fileThere(mark) {
		t.Errorf("the step = %q, %v, the other program ran: %v; want %q by node alone", text(t, res.Stdout), err, fileThere(mark), want)
	}
}

// TestAFindSaysTheScriptThatPrintsAnotherVersion: a script of the tools file
// that prints another version than its key, and one of the settings outside the
// grant's versions, are refused and not ready naming the script, not
// the interpreter that ran it. Risk: a person told that node is not the tool,
// who then changes node.
// Planted: the interpreter's path said (both rows red).
func TestAFindSaysTheScriptThatPrintsAnotherVersion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		inTools bool
		is      error
	}{
		"the tools file": {true, port.ErrRefused},
		"the settings":   {false, port.ErrStepNotReady},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := private(t)
			nodeAt := program(t, private(t)+"/node", []fake.Step{fake.Out("lint-a 9.9.9\n")})
			at := script(t, private(t)+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
			_, err := placed(t, root, at, filepath.Dir(nodeAt), c.inTools).Bind(t.Context(), scriptScope(t, root, scriptManifest(), model.Isolated, &notes{}))
			if startsNothing(t, at) {
				notStarted(t, name, err)
				return
			}
			endsAs(t, err, at, c.is)
			if strings.Contains(err.Error(), nodeAt) {
				t.Errorf("%v; names the interpreter %s as the tool", err, nodeAt)
			}
		})
	}
}

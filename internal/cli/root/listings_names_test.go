package root

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// nameSaid is what an error says: the name endingsList holds, alone.
const nameSaid = "open a/x: zorbquux refused"

// failsAt is a tree whose call number at, of those that look at a file or a
// folder, fails and says a listed name. With at 0 none fails.
type failsAt struct {
	port.Tree
	at     int
	called *int
}

func (f failsAt) fails() error {
	*f.called++
	if *f.called == f.at {
		return errors.New(nameSaid)
	}
	return nil
}

func (f failsAt) Open(dir string) (model.Root, error) {
	if err := f.fails(); err != nil {
		return "", err
	}
	return f.Tree.Open(dir)
}

func (f failsAt) Locate(start, marker string) (model.Root, error) {
	if err := f.fails(); err != nil {
		return "", err
	}
	return f.Tree.Locate(start, marker)
}

func (f failsAt) Read(root model.Root, path string) ([]byte, error) {
	if err := f.fails(); err != nil {
		return nil, err
	}
	return f.Tree.Read(root, path)
}

func (f failsAt) ReadWithin(root model.Root, path string, most int64, names port.Names) ([]byte, error) {
	if err := f.fails(); err != nil {
		return nil, err
	}
	return f.Tree.ReadWithin(root, path, most, names)
}

func (f failsAt) Stat(root model.Root, path string) (model.Entry, error) {
	if err := f.fails(); err != nil {
		return model.Entry{}, err
	}
	return f.Tree.Stat(root, path)
}

func (f failsAt) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	if err := f.fails(); err != nil {
		return nil, err
	}
	return f.Tree.List(root, dir, scope)
}

func (f failsAt) Within(root model.Root, abs string) (string, error) {
	if err := f.fails(); err != nil {
		return "", err
	}
	return f.Tree.Within(root, abs)
}

func (f failsAt) OpenIn(root model.Root, dir string) (model.Root, error) {
	if err := f.fails(); err != nil {
		return "", err
	}
	return f.Tree.OpenIn(root, dir)
}

// runOver is what a run of args in the project of j says: on both streams and
// in its document, whose angle brackets are as they are read.
func runOver(j *journalProcess, args []string) (code int, said string) {
	var out strings.Builder
	drawn, told, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
	j.p.Args, j.p.Stdout = args, &out
	code = j.run()
	all := j.sc.output()[drawn:] + strings.Join(j.sc.diag.Said[told:], "\n") + sayOf(j)[shown:] + out.String()
	return code, strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(all)
}

// project is a project of the released rulebook with its part std, set up, and
// a plugin of the tool that part binds, which nobody approved.
func project(t *testing.T) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	seedCacheParent(j)
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
	unapproved(t, j)
	return j
}

// unapproved installs in j's folder a plugin of the tool the rulebook binds,
// standin 1.0.0, that nobody approved.
func unapproved(t *testing.T, j *journalProcess) {
	t.Helper()
	p := porttest.NewStandinPlugin()
	p.Facts.Name, p.Facts.Tool, p.OpenErr = "standin", boundTool(t), port.ErrNotApproved
	j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
}

// under gives j the names list.
func under(j *journalProcess, list string) {
	j.sc.out.SeedOutside(namesAt(), list)
	j.p.Config.NamesFile = namesAt()
}

// TestAListingWhoseReadFailsHidesAListedName: explain, tools and status, where
// any one of the times they look at a file or a folder fails, say why without
// the listed name in the error, on the screen and under --json.
//
// Risk: a private name in an error's text stays in a build's log.
func TestAListingWhoseReadFailsHidesAListedName(t *testing.T) {
	t.Parallel()
	tool := boundTool(t)
	for name, args := range map[string][]string{
		"explain a rule": {"explain", "std.errors.1"}, "explain a path": {"explain", "a/x.go"}, "explain an entry": {"explain", tool, "wrapcheck"},
		"tools": {"tools"}, "status": {"status"},
	} {
		for _, mode := range [][]string{nil, {"--json"}} {
			t.Run(strings.Join(append([]string{name}, mode...), " "), func(t *testing.T) {
				t.Parallel()
				said, hidden := 0, 0
				for at := 1; ; at++ {
					called := 0
					var out [2]string
					for i, list := range []string{"elsewhere\n", endingsList} {
						j := project(t)
						under(j, list)
						called = 0
						j.p.World.Tree = failsAt{j.p.World.Tree, at, &called}
						_, out[i] = runOver(j, slices.Concat(args, mode))
					}
					if called < at {
						break // it looks no more often than that
					}
					if strings.Contains(out[1], "zorbquux") {
						t.Errorf("look %d: the listed name is said:\n%s", at, out[1])
					}
					if strings.Contains(out[0], "zorbquux") {
						said++
						if strings.Contains(out[1], "<name>") {
							hidden++
						}
					}
				}
				if said == 0 || hidden != said {
					t.Errorf("the error is said %d times with its name not listed, and %d times with it hidden", said, hidden)
				}
			})
		}
	}
}

// TestAListingHidesAListedNameOfTheRelease: a word of a rule, a tool a rule
// binds, a plugin's name, the rulebook's name and a path the lock holds, each
// listed, are hidden in what the listings and check say, and said where another
// word is listed.
//
// Risk: a release's own words are taken for words anybody may read.
func TestAListingHidesAListedNameOfTheRelease(t *testing.T) {
	t.Parallel()
	tool := boundTool(t)
	inLock := func(t *testing.T) *journalProcess {
		t.Helper()
		const lock = ".gragas/lock.json"
		j := lockWithALogin(t, true)
		text := j.file(lock)
		named := strings.Replace(text, "someone:zq12pw@host.example", "zorbquux/a.json", 1)
		if named == text {
			t.Fatalf("the lock does not hold the path:\n%s", text)
		}
		j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), lock: named})
		return j
	}
	for name, c := range map[string]struct {
		in         func(*testing.T) *journalProcess
		args       []string
		list, word string
		ends       int
	}{
		"explain, a rule's word": {project, []string{"explain", "std.errors.1"}, "\\bprogram\\b\n", "program", exit.Done},
		// a rule's statement is in the document alone, so both modes ask for it
		"status, a rule's word":       {project, []string{"status", "--json"}, "\\bprogram\\b\n", "program", exit.Done},
		"status, the rulebook":        {project, []string{"status"}, "^demo$\n", "demo", exit.Done},
		"explain, a rule's tool":      {project, []string{"explain", "std.errors.1"}, "^" + tool + "$\n", tool, exit.Done},
		"explain, a tool asked":       {project, []string{"explain", tool, "wrapcheck"}, "^" + tool + "$\n", tool, exit.Done},
		"tools, a tool":               {project, []string{"tools"}, "^" + tool + "$\n", tool, exit.Done},
		"explain, a plugin":           {project, []string{"explain", "std.errors.1"}, "^standin$\n", "standin", exit.Done},
		"tools, a plugin":             {project, []string{"tools"}, "^standin$\n", "standin", exit.Done},
		"check, a plugin":             {project, []string{"check"}, "^standin$\n", "standin", exit.NotReady},
		"explain, a path of the lock": {inLock, []string{"explain", "std.errors.2"}, endingsList, "zorbquux", exit.NotReady},
		"tools, a path of the lock":   {inLock, []string{"tools"}, endingsList, "zorbquux", exit.NotReady},
		"check, a path of the lock":   {inLock, []string{"check"}, endingsList, "zorbquux", exit.NotReady},
	} {
		for _, mode := range [][]string{nil, {"--json"}} {
			t.Run(strings.Join(append([]string{name}, mode...), " "), func(t *testing.T) {
				t.Parallel()
				for _, list := range []string{"elsewhere\n", c.list} {
					j := c.in(t)
					under(j, list)
					code, said := runOver(j, slices.Concat(c.args, mode))
					hides := list == c.list
					if code != c.ends || strings.Contains(said, c.word) == hides || strings.Contains(said, "<name>") != hides {
						t.Errorf("list %q: exit %d, want %d, and %q hidden %t:\n%s", list, code, c.ends, c.word, hides, said)
					}
				}
			})
		}
	}
}

// TestTheLineToApproveAPluginIsNotGivenWithAListedName: check, tools and explain
// in a rulebook, over a plugin nobody approved, give the line that approves it;
// with its name listed they give the command's help in the line's place.
//
// Risk: the reason hides the name and the line under it says it.
func TestTheLineToApproveAPluginIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	for command, args := range map[string][]string{"check": {"check"}, "tools": {"tools"}, "explain": {"explain", boundTool(t), "wrapcheck"}} {
		for _, mode := range [][]string{nil, {"--json"}} {
			t.Run(strings.Join(append([]string{command}, mode...), " "), func(t *testing.T) {
				t.Parallel()
				for list, next := range map[string]string{"elsewhere\n": "gragas plugin approve standin@1.0.0", "^standin$\n": "gragas " + command + " --help"} {
					r := provingOver(t, nil, slices.Concat(args, mode)...)
					unapproved(t, r.journalProcess)
					code, said := saidIn(t, r, list)
					if code != exit.NotReady || !strings.Contains(said, next) || strings.Contains(said, "standin") != (list == "elsewhere\n") {
						t.Errorf("list %q: exit %d, want %d on %q:\n%s", list, code, exit.NotReady, next, said)
					}
				}
			})
		}
	}
}

// TestTheRecordOfACrashHidesAListedName: a panic's text is said on both streams
// and kept in the run's record without the listed name in it; with another word
// listed each holds it.
//
// Risk: the record of a run, which stays in the state folder, keeps what the
// screen hid.
func TestTheRecordOfACrashHidesAListedName(t *testing.T) {
	t.Parallel()
	for list, want := range map[string]string{"elsewhere\n": "zorbquux", "^zorbquux$\n": "<name>"} {
		j := newJournal(t, nil, "check")
		under(j, list)
		j.sc.out.Seed(".", nil)
		held, err := j.p.World.Lock.Take(t.Context(), ".", model.RunLock)
		if err != nil {
			t.Fatal(err)
		}
		var log porttest.Fake
		s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}, rec: &recorder{lock: j.p.World.Lock, held: held, h: log.RunLog().Begin("runs.jsonl", nil, "")}}
		s.crashed(t.Context(), nameSaid, []byte("at a/x\n"), nil, nil)
		for place, got := range map[string]string{"stdout": j.sc.output(), "stderr": strings.Join(j.sc.diag.Said, "\n"), "the record": log.Runs[0].What} {
			if !strings.Contains(got, "open a/x: "+want+" refused") {
				t.Errorf("list %q: %s holds %q, want %s", list, place, got, want)
			}
		}
	}
}

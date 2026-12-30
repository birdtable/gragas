package root

import (
	"context"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-shell/shell"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// mergesInto is a history where HEAD has a merge base with the ref it names
// alone.
type mergesInto struct {
	port.History
	ref string
}

func (m mergesInto) Base(_ context.Context, _ model.Root, a, _ string) (string, error) {
	if a != m.ref {
		return "", port.ErrNoRev
	}
	return strings.Repeat("a", 40), nil
}

// TestTheBaseRefLineIsTheShellsOwn: the line that sets a variable is in the
// form of the shell the run's lines are for, and a value a shell would read as
// more than itself, or a shell with no quoting, gives no line.
// Risk: a person pastes a line their shell reads as another. Planted: one form
// for every shell, and the test of the value left out.
func TestTheBaseRefLineIsTheShellsOwn(t *testing.T) {
	t.Parallel()
	for d, want := range map[shell.Dialect]string{
		0:                `export GRAGAS_BASE_REF=origin/main`,
		shell.POSIX:      `export GRAGAS_BASE_REF=origin/main`,
		shell.MSYS:       `export GRAGAS_BASE_REF=origin/main`,
		shell.PowerShell: `$env:GRAGAS_BASE_REF = "origin/main"`,
		shell.Cmd:        `set GRAGAS_BASE_REF=origin/main`,
	} {
		s := &session{p: Process{Dialect: d}}
		if got, err := s.envLine(config.BaseRefVar, "origin/main"); err != nil || got != want {
			t.Errorf("dialect %v: %q, %v; want %q", d, got, err, want)
		}
		for _, value := range []string{"", "a b", "a;b", "$(a)", "a%b%", `a"b`, "-a", "a\nb"} {
			if got, err := s.envLine(config.BaseRefVar, value); err == nil {
				t.Errorf("dialect %v: %q gives the line %q", d, value, got)
			}
		}
	}
	s := &session{p: Process{NoQuoting: shell.ErrControl}}
	if got, err := s.envLine(config.BaseRefVar, "origin/main"); err == nil {
		t.Errorf("a shell with no quoting gives the line %q", got)
	}
}

// printedBaseRef is the line init prints that sets the base ref, as printed.
var printedBaseRef = regexp.MustCompile(`(?m)^ +env +export ([A-Z_]+)=(\S+)$`)

// TestTheFirstCheckEndsDoneByTheLineInitPrints: a project with no CI file and a
// placed config that nothing names yet. Init is applied; with the line it
// printed set as it stands, check ends done, and without it, not ready, saying
// the same line.
// Risk: the first check of a new project fails and no step init gave mends it.
// Planted: the line left out of init, and a ref that has no merge base.
func TestTheFirstCheckEndsDoneByTheLineInitPrints(t *testing.T) {
	t.Parallel()
	const rules = `"rules": [`
	book := demoBundle(t)
	if !strings.Contains(book, rules) {
		t.Fatal("the stand-in bundle has another shape now: plant this again")
	}
	ship := shippedPlugins(t, []string{"standin@1.0.0"}, false)
	const manifest, provides = "plugins/standin/1.0.0/plugin.json", `"provides": ["entries"]`
	if !strings.Contains(ship[manifest], provides) {
		t.Fatal("the shipped manifest has another shape now: plant this again")
	}
	ship[manifest] = strings.Replace(ship[manifest], provides,
		`"provides": ["entries", "build"], "build": {"names": ["standin.conf"], "inputs": [], "mark": false, "own": "project.json"}, "config": {"files": ["standin.yml"]}`, 1)
	ship["presets/standin/standin.conf"] = "a error\n"
	ship[rulebookFile] = releaseFile(strings.Replace(book, rules, rules+`{"id": "base.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
		"reasoning": {}, "origin": "authored", "scope": {"parts": ["base"]},
		"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1))
	tables := map[string]string{}
	for _, name := range []string{coreapi.TiersFile, coreapi.SystemsTableFile} {
		tables[name] = readFile(t, "../../host/assets/"+name)
	}
	at, on := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for name, c := range map[string]struct {
		set  bool
		head string // the commit HEAD is at
	}{
		"with the line":                     {true, on},
		"with the line, HEAD at the branch": {true, at},
		"without it":                        {false, on},
		"without it, HEAD at the branch":    {false, at},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, maps.Clone(ship), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
			w := j.sc.out
			w.SeedAssets(tables)
			j.p.Tiers = coreapi.LoadTiers(w.Ports().Assets)
			// check runs the tool, which is given the project by its full path
			j.root = w.Seed("/work/proj", map[string]string{".git": "gitdir: elsewhere\n"})
			j.p.World.Tree = inFolder{j.p.World.Tree, string(j.root)}
			w.Seed(filepath.FromSlash("/"), map[string]string{})
			w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
			w.SeedRan("standin")
			bases := noBaseRef()
			bases[[2]string{"origin/main", "HEAD"}], bases[[2]string{"HEAD", "HEAD"}] = at, c.head
			repo := porttest.Repo{
				Who:   &model.Identity{Name: "A Person", Email: "a@example.test"},
				Heads: map[string]porttest.Rev{"origin/main": {Commit: at, Files: map[string]string{"a.txt": "x"}}},
				Bases: bases,
			}
			w.SeedRepo(j.root, repo)
			if err := w.InstallRecorded(j.root, []byte(ship[manifest]), []byte(ship["plugins/standin/1.0.0/plugin.wasm"]), []byte(`{"files":[{"folder":"","path":"standin.conf","text":"a error\n","role":"built"}],"lines":[]}`)); err != nil {
				t.Fatal(err)
			}
			if code := j.run(); code != exit.Done {
				t.Fatalf("init --apply: exit %d\n%s", code, j.told())
			}
			out, shown := len(j.sc.output()), len(sayOf(j))
			said := j.sc.output() + sayOf(j)
			line := printedBaseRef.FindStringSubmatch(said)
			if line == nil || line[1] != config.BaseRefVar {
				t.Fatalf("init prints no line that sets the base ref:\n%s", said)
			}
			// the person adds the files init wrote to git, and not gragas's own state
			repo.Index = folderFiles(t, j)
			delete(repo.Index, ".git")
			delete(repo.Index, ".gragas/state.json")
			w.SeedRepo(j.root, repo)
			want := exit.NotReady
			if c.set {
				j.p.Config.BaseRef, want = line[2], exit.Done
			}
			j.p.Args = append(j.p.Args[:slices.Index(j.p.Args, "init")], "check")
			code := j.run()
			checked := j.sc.output()[out:] + sayOf(j)[shown:]
			if code != want {
				t.Fatalf("check: exit %d, want %d\n%s", code, want, checked)
			}
			if again := strings.Contains(checked, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[0]), "env"))); again == c.set {
				t.Errorf("check says the line: %v, want %v\n%s", again, !c.set, checked)
			}
		})
	}
}

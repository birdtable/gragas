package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// repositoryAt is a tree whose folder top is a repository's root, whether .git
// there is a folder or a file, as the host answers; the stand-in finds a file alone.
type repositoryAt struct {
	port.Tree
	top model.Root
}

func (r repositoryAt) Locate(start, marker string) (model.Root, error) {
	if marker == ".git" {
		return r.top, nil
	}
	return r.Tree.Locate(start, marker)
}

// TestInitBelowTheRootNamesTheHookGitRuns: for a project in svc the hook's file
// is the repository's, counted from svc, and its lines do their work from the
// repository's top, where git runs a hook. A .git that is a file gives no place.
//
// Risk: a hook git never runs, or one that checks another folder.
// Planted: the place or a line left as a project at the root has it.
func TestInitBelowTheRootNamesTheHookGitRuns(t *testing.T) {
	t.Parallel()
	const staged = "line<git -c core.quotePath=false diff --cached --name-only --relative --diff-filter=ACMR> | line<gragas query rules-for-files --files-from - --hook>"
	for name, c := range map[string]struct {
		top        map[string]string
		file, at   string
		linter     string
		check      string
		rulesBelow string
	}{
		"no hook manager": {
			top:  map[string]string{".git/HEAD": "ref: refs/heads/main\n"},
			file: "../.git/hooks/pre-commit",
		},
		"a hook folder": {
			top:  map[string]string{".git/HEAD": "ref: refs/heads/main\n", ".githooks/pre-push": ""},
			file: "../.githooks/pre-commit",
		},
		"husky": {
			top:  map[string]string{".git/HEAD": "ref: refs/heads/main\n", ".husky/pre-commit": ""},
			file: "../.husky/pre-commit",
		},
		"lefthook": {
			top:  map[string]string{".git/HEAD": "ref: refs/heads/main\n", "lefthook.yml": ""},
			file: "../lefthook.yml", at: "/pre-commit/commands/gragas/run",
		},
		"a worktree": {top: map[string]string{".git": "gitdir: elsewhere\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs := `"lint" "run"`
			w := porttest.NewWorld(t)
			top := w.Seed("/proj", c.top)
			root := w.Seed("/proj/svc", map[string]string{".gragas/.gitignore": "cache/\nruns/\n"})
			w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint", Version: "1.0.0"}, wiringPlugin("lint", &plugin.Wiring{
				RunLine: &runs,
			}))
			ports := w.Ports()
			ports.Tree = repositoryAt{Tree: ports.Tree, top: top}
			got, err := coreapi.ProjectWiringOf(t.Context(), ports, releasedBy(t, w, coreapi.ProjectWiringAsk{
				Root: root, Tiers: coreapi.LoadTiers(embedded(t).Ports().Assets), Tools: []string{"lint"}, Hooks: map[string]string{"lint": model.TierPreCommit},
				Ignore: ".gragas/state.json", Line: markedLine,
			}))
			if err != nil {
				t.Fatal(err)
			}
			var texts []string
			for _, l := range got.Lines {
				if l.Kind != model.WiringHook || strings.HasPrefix(l.Text, "set ") || l.Text == coreapi.HookStart(t) {
					continue
				}
				texts = append(texts, l.Text)
				if l.Tier == model.TierPreCommit && l.Tool == "" && l.Text == "line<gragas check svc>" {
					if l.Place.File != c.file || l.Place.At != c.at || (c.file == "") != strings.Contains(l.Place.Unknown, "git worktree") {
						t.Errorf("the place of check's line = %+v, want %q at %q", l.Place, c.file, c.at)
					}
					// git's own hook is named as one check cannot see, from below it too
					if unseen := strings.Contains(l.Where, "check cannot see it"); unseen != (c.file == "../.git/hooks/pre-commit") {
						t.Errorf("the note of check's line = %q", l.Where)
					}
				}
			}
			for _, want := range []string{
				"line<gragas check svc>",
				"(line<cd svc> && " + staged + ")",
				`(line<cd svc> && "lint" "run")`,
			} {
				if !slices.Contains(texts, want) {
					t.Errorf("no hook line %q in %q", want, texts)
				}
			}
		})
	}
}

// TestAHookLineNamesTheFolderOnlyWhereItCan: a hook file in the project's own
// folder keeps its lines as a project at the root has them, and a shell that
// writes no cd is told the folder in words.
//
// Risk: a cd in a file run from the project's folder, or a line with no word on
// where it has to run.
// Planted: every line below the root wrapped, or the note dropped.
func TestAHookLineNamesTheFolderOnlyWhereItCan(t *testing.T) {
	t.Parallel()
	gragasAlone := func(argv []string) (string, error) {
		if argv[0] != "gragas" {
			return "", model.ErrOtherProgram
		}
		return markedLine(argv)
	}
	for name, c := range map[string]struct {
		own        map[string]string
		line       coreapi.LineMaker
		check, run string
		said       bool
	}{
		"a hook folder of the project's": {own: map[string]string{".husky/pre-commit": ""}, line: markedLine, check: "line<gragas check>", run: `"lint" "run"`},
		// no file is named, so the person puts the line where git runs it: at the top
		"a config of pre-commit of the project's": {own: map[string]string{".pre-commit-config.yaml": ""}, line: markedLine, check: "line<gragas check svc>", run: `(line<cd svc> && "lint" "run")`},
		"a shell with no cd":                      {line: gragasAlone, check: "line<gragas check svc>", run: `"lint" "run"`, said: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs := `"lint" "run"`
			w := porttest.NewWorld(t)
			top := w.Seed("/proj", map[string]string{".git/HEAD": "ref: refs/heads/main\n"})
			files := map[string]string{".gragas/.gitignore": "cache/\nruns/\n"}
			maps.Copy(files, c.own)
			root := w.Seed("/proj/svc", files)
			w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint", Version: "1.0.0"}, wiringPlugin("lint", &plugin.Wiring{RunLine: &runs}))
			ports := w.Ports()
			ports.Tree = repositoryAt{Tree: ports.Tree, top: top}
			got, err := coreapi.ProjectWiringOf(t.Context(), ports, releasedBy(t, w, coreapi.ProjectWiringAsk{
				Root: root, Tiers: coreapi.LoadTiers(embedded(t).Ports().Assets), Tools: []string{"lint"},
				Hooks: map[string]string{"lint": model.TierPreCommit}, Ignore: ".gragas/state.json", Line: c.line,
			}))
			if err != nil {
				t.Fatal(err)
			}
			hooks := map[string]string{}
			for _, l := range got.Lines {
				if l.Kind == model.WiringHook && l.Tier == model.TierPreCommit && !l.Optional {
					hooks[l.Text] = l.Where
				}
			}
			if _, ok := hooks[c.check]; !ok {
				t.Errorf("no check line %q in %q", c.check, hooks)
			}
			where, ok := hooks[c.run]
			if !ok {
				t.Fatalf("no line %q in %q", c.run, hooks)
			}
			if said := strings.Contains(where, "run it in the folder svc"); said != c.said {
				t.Errorf("the note of the tool's line = %q", where)
			}
		})
	}
}

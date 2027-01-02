package coreapi_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// notInPlay is the row a tree with no go.mod gets of the tier contract.
const notInPlay = "tiers: the tier table holds Go members; this tree has no go.mod: gates.command.1, gates.command.8, gates.command.12, gates.command.22, gates.hooks.1, gates.hooks.2 and gates.hooks.4 are not checked by gragas here"

// npmFiles is a project of npm alone, with a Taskfile when task is not "".
func npmFiles(task string) map[string]string {
	files := map[string]string{"package.json": `{"scripts":{"test":"node --test"}}`}
	if task != "" {
		files["Taskfile.yml"] = task
	}
	return files
}

// TestTheTierContractIsNotInPlayInATreeWithNoGoMod: the table holds Go
// members, so a tree with no go.mod at its root gets no finding of it, with a
// Taskfile or without, and one row that names the rules left to the project,
// with the one on its pre-push hook beside it. Neither ends a run. Planted
// failure: an npm project is told to write go vet into a Taskfile it does not
// have, or is told nothing.
func TestTheTierContractIsNotInPlayInATreeWithNoGoMod(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"no Taskfile":                    npmFiles(""),
		"a Taskfile":                     npmFiles("version: '3'\ntasks:\n  test: {cmds: [npm test]}\n"),
		"a Taskfile that is no mapping":  npmFiles("- not a mapping\n"),
		"a go.mod in a folder below":     {"package.json": "{}", "tools/go.mod": "module example.org/tools\n"},
		"a go.mod in another case":       {"package.json": "{}", "Go.mod": "module example.org/p\n"},
		"a hook that calls no such task": {"package.json": "{}", ".husky/pre-push": "npm test\n"},
	} {
		w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), files, "go")
		a := asked()
		a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f := ofKind(got, model.GateTierContract); len(f) != 0 {
			t.Errorf("%s: tier findings = %+v, want none", name, f)
		}
		var rows []model.NotChecked
		for _, n := range got.NotChecked {
			if strings.HasPrefix(n.Msg, "tiers: ") || strings.HasPrefix(n.Msg, "systems: ") || n.Contract {
				rows = append(rows, n)
			}
		}
		// with no Taskfile the rule of the three tiers is said to be not judged
		if _, ok := files["Taskfile.yml"]; !ok {
			if len(rows) == 0 || rows[0].Msg != "tiers: gates.command.23: not judged: the tiers are not in a Taskfile" || rows[0].Tool != "" {
				t.Errorf("%s: rows of the tiers = %+v, want the one on the three tiers first", name, rows)
				continue
			}
			rows = rows[1:]
		}
		if len(rows) != 2 || rows[0].Msg != notInPlay || rows[0].Tool != "" ||
			!strings.HasPrefix(rows[1].Msg, "tiers: whether a CI job runs what the pre-push hook runs") || rows[1].Tool != "" {
			t.Errorf("%s: rows of the tiers = %+v, want %q and the one on the pre-push hook", name, rows, notInPlay)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: word = %s, want done", name, got.Word())
		}
	}
}

// TestTheTierContractIsInPlayWhereAGoModIs: a Go project with no Taskfile is
// still told so, and a go.mod that is there and cannot be read is a go.mod.
// Planted failure: a Go project is let go with the row of an npm one.
func TestTheTierContractIsInPlayWhereAGoModIs(t *testing.T) {
	t.Parallel()
	w := embedded(t)
	tt, rd := coreapi.LoadTiers(w.Ports().Assets), coreapi.LoadReaders(w.Ports().Assets)
	goMod := fstest.MapFS{"go.mod": {Data: []byte("module example.org/p\n")}}
	for name, repo := range map[string]fs.FS{
		"a go.mod":            goMod,
		"a go.mod not read":   unreadable{goMod, "go.mod"},
		"a root not listed":   unreadable{goMod, "."},
		"a go.mod and an npm": fstest.MapFS{"go.mod": goMod["go.mod"], "package.json": {Data: []byte("{}")}},
	} {
		r := coreapi.TierContract(repo, rd, tt, "2026-11-15")
		if got := findingLines(r); !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "so there are no tiers") }) {
			t.Errorf("%s: findings = %v, want the one that says there is no Taskfile", name, got)
		}
		for _, n := range r.NotChecked {
			if strings.Contains(n.String(), "are not checked by gragas here") {
				t.Errorf("%s: the contract is said to be out of play: %q", name, n)
			}
		}
	}
}

// unreadable is a repository whose entry name is there and cannot be opened.
type unreadable struct {
	fs.FS
	name string
}

func (u unreadable) Open(name string) (fs.File, error) {
	if name == u.name {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return u.FS.Open(name)
}

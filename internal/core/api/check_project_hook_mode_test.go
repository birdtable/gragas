package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// listedIndex is a history whose index holds entries, or whose listing fails.
type listedIndex struct {
	port.History
	entries []model.Entry
	err     error
}

func (l listedIndex) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return l.entries, l.err
}

// Planted failures: a project whose hooks no clone can run is told its hooks hold; a must rule whose hook git does not
// track, or whose index cannot be listed, is counted as held.
func TestAHookIsHeldToItsModeInTheIndex(t *testing.T) {
	t.Parallel()
	const id = "gates.hooks.2"
	hooks := func(exec bool, names ...string) []model.Entry {
		out := []model.Entry{{Path: "go.mod"}}
		for _, n := range names {
			out = append(out, model.Entry{Path: n, Exec: exec})
		}
		return out
	}
	all := []string{".husky/pre-push", "hooks/pre-commit", "hooks/pre-push"}
	for name, c := range map[string]struct {
		index listedIndex
		found []string
		row   string
	}{
		"executable":       {listedIndex{entries: hooks(true, all...)}, nil, ""},
		"plain":            {listedIndex{entries: hooks(false, all...)}, all, ""},
		"a link":           {listedIndex{entries: append(hooks(true, all[:2]...), model.Entry{Path: all[2], Link: true})}, all[2:], ""},
		"not tracked":      {listedIndex{entries: hooks(true, all[:2]...)}, nil, "tiers: " + id + " was not checked for hooks/pre-push: it is not in git's index"},
		"in a submodule":   {listedIndex{entries: append(hooks(true, all[0]), model.Entry{Path: "hooks", Submodule: true})}, nil, "tiers: " + id + " was not checked for hooks/pre-commit and hooks/pre-push: it is not in git's index"},
		"no index to list": {listedIndex{err: errors.New("a merge is in progress")}, nil, "tiers: " + id + " was not checked for .husky/pre-push, hooks/pre-commit and hooks/pre-push: git's index could not be listed"},
	} {
		for _, bound := range [][]string{nil, {id}} {
			got := heldUnderIndex(t, []string{"gates", "go", "supply"}, cleanTiers(t), bound, func() (port.History, error) { return c.index, nil })
			var found []string
			for _, f := range ofKind(got, model.GateTierContract) {
				if strings.HasPrefix(f.Msg, id+" ") {
					found = append(found, f.File)
					mode := "100644 in"
					if name == "a link" {
						mode = "120000 (a link) in"
					}
					if !strings.Contains(f.Msg, mode) {
						t.Errorf("%s, bound %v: %q, want it to say %s", name, bound, f.Msg, mode)
					}
				}
			}
			slices.Sort(found)
			if !slices.Equal(found, c.found) {
				t.Errorf("%s, bound %v: found %q, want %q: %+v", name, bound, found, c.found, got.Findings)
			}
			rows := slices.DeleteFunc(slices.Clone(got.NotChecked), func(n model.NotChecked) bool { return !strings.Contains(n.Msg, id) })
			if c.row == "" && len(rows) != 0 || c.row != "" && (len(rows) != 1 || rows[0].Msg != c.row) {
				t.Errorf("%s, bound %v: rows %+v, want %q", name, bound, rows, c.row)
			}
			// a row no rule stands behind ends no run; one a rule is bound to does, and leaves the rule open
			unheld := c.row != "" && bound != nil
			if len(rows) == 1 && (rows[0].Tool == "gragas" && rows[0].Bindings == 1) != unheld {
				t.Errorf("%s, bound %v: row %+v, want it to count a binding: %t", name, bound, rows[0], unheld)
			}
			// a rule nothing is bound to is open whatever the index says
			wantOpen := unheld || bound == nil
			if open := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == id }); open != wantOpen {
				t.Errorf("%s, bound %v: open = %t, want %t", name, bound, open, wantOpen)
			}
			if (got.Word() == model.NotReady) != unheld {
				t.Errorf("%s, bound %v: word %v, want not ready: %t: %+v", name, bound, got.Word(), unheld, got.NotChecked)
			}
		}
	}
}

// Planted failure: the finding says to mend what it names, and nobody learns that the mode has to be staged.
func TestTheModeOfAHookHasItsMend(t *testing.T) {
	t.Parallel()
	index := listedIndex{entries: []model.Entry{{Path: "hooks/pre-push"}, {Path: "hooks/pre-commit", Exec: true}, {Path: ".husky/pre-push", Exec: true}}}
	got := heldUnderIndex(t, []string{"gates", "go", "supply"}, cleanTiers(t), nil, func() (port.History, error) { return index, nil })
	found := ofKind(got, model.GateTierContract)
	if len(found) != 1 || !strings.Contains(found[0].Msg, "hooks/pre-push is 100644 in git's index") || !strings.Contains(found[0].Fix, "git add --chmod=+x") {
		t.Errorf("findings %+v, want the one hook with its mode and how to stage another", found)
	}
}

// Planted failure: where the contract is not judged at all, a rule is counted once for that and once more for its mode.
func TestAHookOfAnUnjudgedContractIsCountedOnce(t *testing.T) {
	t.Parallel()
	const id = "gates.hooks.2"
	files := maps.Clone(cleanTiers(t))
	files["Taskfile.yml"] = "- a\n"
	got := heldUnderIndex(t, []string{"gates", "go", "supply"}, files, []string{id}, func() (port.History, error) { return listedIndex{entries: []model.Entry{{Path: "go.mod"}}}, nil })
	n := 0
	for _, row := range got.NotChecked {
		if row.Tool == "gragas" && strings.Contains(row.Msg, id) {
			n += row.Bindings
		}
	}
	if n != 1 || got.Word() != model.NotReady {
		t.Errorf("word %v and %d bindings counted for %s, want not ready and one: %+v", got.Word(), n, id, got.NotChecked)
	}
}

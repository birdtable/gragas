package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
)

const builtLint = ".gragas/presets/golangci-lint/.golangci.yml"

// Rows as golangci-lint's plugin writes them into the file it builds.
const (
	shippedRow = `{"path": "(^|/)node_modules/", "linters": ["gosec"]}`
	testsRow   = `{"path": "_test\\.go$", "linters": ["dupl", "errcheck", "exhaustive", "gocognit"]}`
	toolsRow   = `{"path": "(^|/)tools/cmd/|_test\\.go$", "linters": ["forbidigo"], "text": "go\\.errors\\.[34]:"}`
	cmdRow     = `{"path": "(^|/)cmd/|_test\\.go$", "linters": ["forbidigo"], "text": "go\\.errors\\.[34]:"}`
	oldRow     = `{"path": "_test\\.go$", "linters": ["funlen"]}`
	ownRow     = `{"path": "^legacy/", "linters": ["gosec"]}`
)

func golangci(rows ...string) string {
	return `{"linters": {"exclusions": {"rules": [` + strings.Join(rows, ", ") + `]}}}` + "\n"
}

// TestARowGragasWritesForAFolderIsNotTheProjectsDebt: the rows of a built file
// that the build writes without the project's own words are nobody's debt;
// what the project adds is, however the other rows move.
// Risk: a project with Go in a folder is red for rows it never wrote, or a
// new exclusion hides behind a row of gragas's that left.
func TestARowGragasWritesForAFolderIsNotTheProjectsDebt(t *testing.T) {
	t.Parallel()
	pin := func(files map[string]string) map[string]string {
		out := map[string]string{adoptPin: "x"}
		maps.Copy(out, files)
		return out
	}
	built := func(rows ...string) map[string]string { return pin(map[string]string{builtLint: golangci(rows...)}) }
	with := func(m map[string]string, root ...string) map[string]string {
		m[".golangci.yml"] = golangci(root...)
		return m
	}
	for name, c := range map[string]struct {
		base, head map[string]string
		bare       []string
		at         string // the folder of the head's built file
		fails      bool
		found      bool // one finding, which names ownRow
	}{
		"Go in tools/ at adoption": {base: map[string]string{"main.go": "package p\n"},
			head: built(shippedRow, toolsRow), bare: []string{shippedRow, toolsRow}},
		"two folders":                                     {base: built(shippedRow), head: built(shippedRow, toolsRow, cmdRow), bare: []string{shippedRow, toolsRow, cmdRow}},
		"a third package later":                           {base: built(toolsRow, cmdRow), head: built(toolsRow, cmdRow, testsRow), bare: []string{toolsRow, cmdRow, testsRow}},
		"one of a person's in project.yml":                {base: built(toolsRow), head: built(toolsRow, ownRow), bare: []string{toolsRow}, found: true},
		"a package moved, with one new exclusion":         {base: built(toolsRow), head: built(cmdRow, ownRow), bare: []string{cmdRow}, found: true},
		"a package moved, with a new one in another file": {base: built(toolsRow), head: with(built(cmdRow), ownRow), bare: []string{cmdRow}, found: true},
		"a base from before an upgrade":                   {base: built(oldRow), head: built(testsRow, ownRow), bare: []string{testsRow}, found: true},
		"the second build fails":                          {base: built(toolsRow, oldRow), head: built(cmdRow, ownRow), fails: true, found: true},
		"moved from the root file to project.yml, the same ones": {
			base: with(built(toolsRow), ownRow), head: built(toolsRow, ownRow), bare: []string{toolsRow}},
		"a root file with the preset's rows beside the built one": {
			base: with(pin(nil), shippedRow), head: with(built(shippedRow), shippedRow), bare: []string{shippedRow}},
		"a second copy of a preset row in the root file": {
			base: with(built(shippedRow), shippedRow), head: with(built(shippedRow), shippedRow, shippedRow), bare: []string{shippedRow}, found: true},
		// wanted: the root file need not repeat what the preset ships.
		"a root file that gets the preset row it lacked": {
			base: with(pin(nil)), head: with(built(shippedRow), shippedRow), bare: []string{shippedRow}},
		"the project's folder renamed, nothing added": {base: pin(map[string]string{"old/" + builtLint: golangci(toolsRow, ownRow)}),
			head: pin(map[string]string{"new/" + builtLint: golangci(toolsRow, ownRow)}), at: "new/", bare: []string{toolsRow}},
		"the project's folder renamed, with one new exclusion": {base: pin(map[string]string{"old/" + builtLint: golangci(toolsRow)}),
			head: pin(map[string]string{"new/" + builtLint: golangci(toolsRow, ownRow)}), at: "new/", bare: []string{toolsRow}, found: true},
		"another project's folder renamed, nothing added": {base: pin(map[string]string{"b/" + builtLint: golangci(toolsRow)}),
			head: pin(map[string]string{"b2/" + builtLint: golangci(toolsRow)})},
		"another project's folder renamed, with one new exclusion": {base: pin(map[string]string{"b/" + builtLint: golangci(toolsRow)}),
			head: pin(map[string]string{"b2/" + builtLint: golangci(toolsRow, ownRow)}), found: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := adoptAudit(t, c.base, c.head)
			a.Shipped = []coreapi.ShippedFile{{Path: ".golangci.yml", Text: golangci(shippedRow)}}
			a.Bare = map[string]coreapi.BareBuild{c.at + builtLint: func(context.Context) (string, error) {
				if c.fails {
					return "", errors.New("the plugin did not start")
				}
				return golangci(c.bare...), nil
			}}
			got := coreapi.CheckRepo(context.Background(), a)
			var found []string
			for _, f := range got.Findings {
				if f.Key == audit.KeyDebt {
					found = append(found, f.Missing)
				}
			}
			switch {
			case c.fails && len(found) != 2:
				t.Errorf("findings %v, want both rows, as with no second build", found)
			case !c.found && len(found) != 0:
				t.Errorf("findings %v, want none", found)
			case c.found && !c.fails && len(found) != 1:
				t.Errorf("findings %v, want one", found)
			case c.found && !c.fails && !strings.Contains(found[0], "legacy") && !strings.Contains(found[0], "node_modules"):
				t.Errorf("finding %q names neither row that is new", found[0])
			}
			said := false
			for _, n := range got.NotChecked {
				said = said || strings.Contains(n.Why, "the plugin did not start")
			}
			if said != c.fails {
				t.Errorf("not checked %+v: the failed build said is %v, want %v", got.NotChecked, said, c.fails)
			}
		})
	}
}

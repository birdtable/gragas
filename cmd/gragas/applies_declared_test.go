package main

import (
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/scaletest"
)

// declaredProject is a project on disk: the tags of its pin, and the folders
// with what each declares, the root's being the pin's.
type declaredProject struct {
	pin      []string
	packages []appliesPackage
}

// factsHeldToCheck loads the project's facts as a command does, puts them
// beside the rules, and holds the views to check over what was loaded.
func factsHeldToCheck(t *testing.T, project declaredProject, rules []appliesRule, files []string) {
	t.Helper()
	dir := testenv.TempDir(t)
	disk := map[string]string{
		".git/HEAD":        "ref: refs/heads/main\n",
		".gragas/pin.json": onePin(`"name":"fixture-base","source":"book"`, `"`+strings.Join(project.pin, `","`)+`"`),
		"book/README.md":   "a rulebook\n",
	}
	for _, p := range project.packages[1:] {
		manifest := `{"format":1`
		if len(p.kinds) > 0 {
			manifest += `,"kinds":["` + strings.Join(p.kinds, `","`) + `"]`
		}
		disk[p.path+"/.gragas/manifest.yaml"] = manifest + `,"parts":["` + strings.Join(p.parts, `","`) + "\"]}\n"
	}
	for _, f := range files {
		disk[f] = "x\n"
	}
	writeFiles(t, dir, disk)
	// The facts are of the files HEAD holds: here, every file written above.
	var head []string
	for path := range disk {
		if path != ".git/HEAD" {
			head = append(head, path)
		}
	}
	ports := testWorld(t, nil, config.Config{})
	ports.History = headHolds{paths: &head}

	tables := tablesFor(&tablesOf{bare: true}, rules, nil, nil)
	book, err := scaletest.Of(tables)
	if err != nil {
		t.Fatal(err)
	}
	rb, _, err := coreapi.LoadFacts(t.Context(), ports, dir,
		coreapi.ProjectNames{Manifest: ".gragas/manifest.yaml"}, book.Files(), nil)
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	// Every table the product fills, so that a new one is not forgotten here.
	for _, of := range contract.ProjectTables() {
		table := of.Name
		var names []string
		for _, c := range of.Columns {
			// A load numbers the packages itself.
			if table != "packages" || c.Name != "package_id" {
				names = append(names, c.Name)
			}
		}
		columns := strings.Join(names, ", ")
		order := " ORDER BY 1, 2"
		if table == "packages" {
			order = " ORDER BY package_id"
		}
		got, err := rb.Select(t.Context(), "SELECT "+columns+" FROM "+table+order)
		if err != nil {
			t.Fatal(err)
		}
		delete(tables, table)
		for _, r := range got.Rows {
			row := map[string]any{}
			for i, column := range strings.Split(columns, ", ") {
				row[column] = r[i]
			}
			tables[table] = append(tables[table], row)
		}
	}
	rowsHeldToCheck(t, tables, rules, project.packages, files)
}

// TestTheViewsReadWhatAProjectDeclares: a package has the parts and kinds its
// pin and its manifest declare, in the views as in check, with a rulebook that
// has no matcher for any of them. Risk: a rule scoped by part or kind shows
// for no file of a real project.
func TestTheViewsReadWhatAProjectDeclares(t *testing.T) {
	t.Parallel()
	rule := func(id string, scope *model.RuleScope, exemptions ...model.Exemption) appliesRule {
		return appliesRule{name: id, rule: model.Rule{ID: model.RuleID(id), Scope: scope, Exemptions: exemptions}}
	}
	rules := []appliesRule{
		rule("go.a.1", nil),
		rule("web.a.1", nil),
		rule("go.a.2", &model.RuleScope{Parts: []string{"web"}}),
		rule("go.a.3", &model.RuleScope{Kinds: []string{"library"}}),
		rule("go.a.4", nil, model.Exemption{Kinds: []string{"tool"}}),
		rule("go.a.5", nil, model.Exemption{Paths: []string{"lib/**"}}),
	}
	files := []string{"main.go", "lib/c.go", "web/g.go"}
	for name, p := range map[string]declaredProject{
		"parts and kinds": {
			pin: []string{"part:go", "part:web", "kind:tool", "kind:library"},
			packages: []appliesPackage{
				{".", []string{"go", "web"}, []string{"tool", "library"}},
				{"lib", []string{"go"}, []string{"library"}},
				{"web", []string{"web"}, []string{"tool"}},
			},
		},
		"no kind": {
			pin: []string{"part:go", "part:web"},
			packages: []appliesPackage{
				{".", []string{"go", "web"}, nil},
				{"lib", []string{"go"}, nil},
				{"web", []string{"web"}, nil},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			factsHeldToCheck(t, p, rules, files)
		})
	}
}

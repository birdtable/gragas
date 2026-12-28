package coreapi_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
)

// projectFactTables are the tables the views read that the rulebook does not
// publish: the project's files and packages and the tags each has. The
// explorer's tag matchers declare files and file_tags, and the packages and
// package_tags are composed with the dependency rows of the package reading,
// so those two changes declare them; a name that differs there is changed here.
func projectFactTables() []string {
	var out []string
	for _, tb := range contract.ProjectTables() {
		out = append(out, tb.Name)
	}
	return out
}

// readTable finds a table a SELECT names after FROM or JOIN.
var readTable = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+([a-z_]+)`)

// withName finds a name a WITH defines.
var withName = regexp.MustCompile(`(?:^WITH |\), )([a-z_]+) AS \(`)

// The test lives in api, the one place the contexts meet: link may not import
// the contract context, and the tables it publishes are the contract's.

// TestEveryTableAViewReadsIsPublishedOrAProjectFact holds that a view reads a
// table the contract context publishes, a project fact table named above, or
// a view defined before it, so a table renamed in one place is red here and not
// at a query in a store.
func TestEveryTableAViewReadsIsPublishedOrAProjectFact(t *testing.T) {
	t.Parallel()
	known := slices.Clone(projectFactTables())
	for _, tb := range append(contract.Tables(), contract.StandingTables()...) {
		known = append(known, tb.Name)
	}
	for _, d := range link.Definitions() {
		var own []string // the names this view's WITH defines, which no other view may read
		if d.Name == "rule_file_groups" {
			for _, m := range withName.FindAllStringSubmatch(d.Query, -1) {
				own = append(own, m[1])
			}
		}
		for _, m := range readTable.FindAllStringSubmatch(d.Query, -1) {
			name := m[1]
			if slices.Contains(own, name) {
				continue
			}
			if name == "c" && strings.Contains(d.Query, "WITH RECURSIVE c ") {
				continue // the recursive table of tag_closure
			}
			if !slices.Contains(known, name) {
				t.Errorf("view %s reads %s, which the contract does not publish and no project fact table names", d.Name, name)
			}
		}
		known = append(known, d.Name)
	}
}

// TestTheDefinitionsAreOneSelectEachAndNamedOnce holds the shape the Store port
// refuses a definition without: a name, one SELECT, no name twice.
func TestTheDefinitionsAreOneSelectEachAndNamedOnce(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, d := range link.Definitions() {
		if d.Name == "" || seen[d.Name] {
			t.Errorf("definition %q is unnamed or named twice", d.Name)
		}
		seen[d.Name] = true
		q := strings.TrimSpace(d.Query)
		if !strings.HasPrefix(strings.ToUpper(q), "SELECT") && !strings.HasPrefix(strings.ToUpper(q), "WITH") {
			t.Errorf("definition %s is not a SELECT: %.20s", d.Name, q)
		}
		if strings.Contains(q, ";") {
			t.Errorf("definition %s holds more than one statement", d.Name)
		}
	}
	if len(link.Definitions()) != 11 {
		t.Errorf("the link context hands over %d definitions, want the 9 evaluation views and 2 of standing", len(link.Definitions()))
	}
}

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
	return []string{"files", "file_tags", "package_tags", "packages"}
}

// readTable finds a table a SELECT names after FROM or JOIN.
var readTable = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+([a-z_]+)`)

// The test lives in api, the one place the contexts meet: link may not import
// the contract context, and the tables it publishes are the contract's.

// TestEveryTableAViewReadsIsPublishedOrAProjectFact holds that a view reads a
// table the contract context publishes, a project fact table named above, or
// a view defined before it, so a table renamed in one place is red here and not
// at a query in a store.
func TestEveryTableAViewReadsIsPublishedOrAProjectFact(t *testing.T) {
	t.Parallel()
	known := slices.Clone(projectFactTables())
	for _, tb := range contract.Tables() {
		known = append(known, tb.Name)
	}
	for _, d := range link.Definitions() {
		for _, m := range readTable.FindAllStringSubmatch(d.Query, -1) {
			name := m[1]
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
	if len(link.Definitions()) != 16 {
		t.Errorf("the link context hands over %d definitions, want the 14 evaluation views and 2 of standing", len(link.Definitions()))
	}
}

// TestEveryViewIsOfferedToAQueryButRuleStanding holds the one list of the views
// a query offers against the definitions, so a new view is decided there and is
// not refused as a standing by being left out.
func TestEveryViewIsOfferedToAQueryButRuleStanding(t *testing.T) {
	t.Parallel()
	want := []string{"rule_standing"}
	want = append(want, link.OfferedViews()...)
	var got []string
	for _, d := range link.Definitions() {
		got = append(got, d.Name)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the definitions = %q, want the offered views and rule_standing %q", got, want)
	}
}

package contract

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// TestARuleIDWithAShellCharacterIsRefusedByTheLoad. Risk: an id that a printed
// line carries into a shell as a command of its own.
func TestARuleIDWithAShellCharacterIsRefusedByTheLoad(t *testing.T) {
	t.Parallel()
	checks := shapeChecks()
	i := slices.IndexFunc(checks, func(c port.TableCheck) bool { return c.Name == "a rule's id is part, concern and number" })
	if i < 0 || !strings.Contains(checks[i].Query, "NOT regexp_full_match(rule_id, '"+ruleIDForm+"')") {
		t.Fatal("no load check holds rules.rule_id to the form of a rule's id")
	}
	// regexp_full_match matches the whole value, in the syntax Go reads
	whole := regexp.MustCompile(`^(?:` + ruleIDForm + `)$`)
	if !whole.MatchString("go.x.1") || whole.MatchString("go.x.1;id") {
		t.Errorf("the form %q takes go.x.1;id, or refuses go.x.1", ruleIDForm)
	}
}

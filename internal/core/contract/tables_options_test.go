package contract

import (
	"slices"
	"strings"
	"testing"
)

// TestRowsOfTheShapeOfTheRulebookLoadIntoBindingOptions: an option of each type
// and each direction loads; an option with no config key, a type or direction
// outside the sets, no required flag, and one named twice on a binding are
// refused.
// Risk: an option with a field missing loads, so validate lets a binding
// declare what the tool cannot be told.
func TestRowsOfTheShapeOfTheRulebookLoadIntoBindingOptions(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "binding_options")
	good := []row{
		{"rule_id": "go.style.1", "n": 1, "name": "max", "value_type": "number", "is_required": true, "config_key": "max-len", "stricter": "lower"},
		{"rule_id": "go.style.1", "n": 1, "name": "ignore", "value_type": "list", "is_required": false, "config_key": "ignore", "stricter": "none"},
		{"rule_id": "go.style.1", "n": 2, "name": "max", "value_type": "string", "is_required": false, "config_key": "m", "stricter": "on"},
	}
	if got := loaded(tb, good); got != "" {
		t.Fatalf("rows of the shape of the rulebook are refused: %s", got)
	}
	for _, c := range []struct {
		name string
		bad  row
		want string
	}{
		{"no config key", row{"rule_id": "go.style.1", "n": 3, "name": "a", "value_type": "string", "is_required": true, "stricter": "on"}, "is NULL"},
		{"a type outside the set", row{"rule_id": "go.style.1", "n": 3, "name": "a", "value_type": "date", "is_required": true, "config_key": "a", "stricter": "on"}, "the CHECK allows"},
		{"a direction outside the set", row{"rule_id": "go.style.1", "n": 3, "name": "a", "value_type": "string", "is_required": true, "config_key": "a", "stricter": "up"}, "the CHECK allows"},
		{"no direction", row{"rule_id": "go.style.1", "n": 3, "name": "a", "value_type": "string", "is_required": true, "config_key": "a"}, "is NULL"},
		{"a name twice on one binding", row{"rule_id": "go.style.1", "n": 1, "name": "max", "value_type": "string", "is_required": true, "config_key": "a", "stricter": "on"}, "primary key"},
	} {
		got := loaded(tb, append(slices.Clone(good), c.bad))
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: the load answered %q, want a refusal naming %q", c.name, got, c.want)
		}
	}
}

// TestTheRequiredOptionCheckReadsBothTables: the check that a binding sets
// every option it requires names the two tables it reads and runs on one
// SELECT.
// Risk: the check is dropped from TableChecks, so a binding that leaves out a
// required option loads.
func TestTheRequiredOptionCheckReadsBothTables(t *testing.T) {
	t.Parallel()
	for _, c := range TableChecks() {
		if c.Name != "a binding sets every option it requires" {
			continue
		}
		for _, want := range []string{"FROM binding_options", "JOIN bindings", "is_required"} {
			if !strings.Contains(c.Query, want) {
				t.Errorf("the check's query lacks %q: %s", want, c.Query)
			}
		}
		return
	}
	t.Fatal("no check named \"a binding sets every option it requires\"")
}

// TestTheUndeclaredOptionCheckReadsTheKeysOfTheOptions: the check that a
// binding sets only the options it declares reads the keys of the options
// column against binding_options, by rule and position.
// Risk: the check is dropped or reads no keys, so an invented option reaches
// the tool.
func TestTheUndeclaredOptionCheckReadsTheKeysOfTheOptions(t *testing.T) {
	t.Parallel()
	for _, c := range TableChecks() {
		if c.Name != "a binding sets only the options it declares" {
			continue
		}
		for _, want := range []string{"json_keys(b.options)", "NOT EXISTS", "FROM binding_options", "o.n = b.n"} {
			if !strings.Contains(c.Query, want) {
				t.Errorf("the check's query lacks %q: %s", want, c.Query)
			}
		}
		return
	}
	t.Fatal("no check named \"a binding sets only the options it declares\"")
}

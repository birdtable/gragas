package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

func isKeyCheck(c port.TableCheck) bool { return strings.HasPrefix(c.Name, "the key ") }

// TestARowThatNamesNothingDoesNotLoad: a row naming a tag, a scope, a rule or
// a source loads when the row named is there, and is refused by the key's check
// when it is not.
// Risk: the store is given no foreign key, so a dangling name loads unless a
// check of the list finds it.
func TestARowThatNamesNothingDoesNotLoad(t *testing.T) {
	t.Parallel()
	const (
		tag   = `{"tag_id":"go","dimension_id":"part","description":"x"}`
		dim   = `{"dimension_id":"part","description":"x","when_missing":"nothing"}`
		scope = `{"scope_id":"s","description":"x"}`
	)
	cases := []struct {
		key, table, row, target string
		parents                 storeRows
	}{
		{"scope_tags(tag_id) -> tags(tag_id)", "scope_tags", `{"scope_id":"s","tag_id":"go","is_excluded":false}`, "tags",
			storeRows{"tags": {tag}, "dimensions": {dim}, "scopes": {scope}}},
		{"rule_scopes(scope_id) -> scopes(scope_id)", "rule_scopes", `{"rule_id":"go.errors.1","scope_id":"s"}`, "scopes",
			storeRows{"rules": {heldRule}, "scopes": {scope}}},
		{"rules(replaced_by_rule_id) -> rules(rule_id)", "rules", strings.Replace(strings.Replace(heldRule, "go.errors.1", "go.errors.2", 1), `}`, `,"replaced_by_rule_id":"go.errors.1"}`, 1), "rules",
			storeRows{"rules": {heldRule}}},
		{"rule_sources(source_id) -> sources(source_id)", "rule_sources", heldCite, "sources",
			storeRows{"sources": {heldSource}, "rules": {heldRule}}},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			t.Parallel()
			checks := loaderChecks(t)
			i := slices.IndexFunc(checks, func(k port.TableCheck) bool {
				return isKeyCheck(k) && strings.Contains(k.Name, c.key)
			})
			if i < 0 {
				t.Fatalf("no check of the key %s", c.key)
			}
			check := checks[i]
			held, broken := storeRows{}, storeRows{}
			for table, rows := range c.parents {
				held[table] = slices.Clone(rows)
				if table != c.target {
					broken[table] = slices.Clone(rows)
				}
			}
			held[c.table] = append(held[c.table], c.row)
			broken[c.table] = append(broken[c.table], c.row)
			// A row of rules that is its own table's target leaves only itself.
			if c.table == c.target {
				broken[c.table] = []string{c.row}
			}
			if err := loadRows(t, check, held); err != nil {
				t.Fatalf("the sound rows: %v", err)
			}
			err := loadRows(t, check, broken)
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.key) {
				t.Fatalf("the broken rows: %v, want a refusal naming the key", err)
			}
		})
	}
}

// TestAParentNamedTwiceIsRefusedByItsLine: two rows of one parent are refused
// on the second one's line, and a parent named by an address is not said.
// Risk: the refusal of the key repeats an address with a login in it.
func TestAParentNamedTwiceIsRefusedByItsLine(t *testing.T) {
	t.Parallel()
	for parent, want := range map[string]string{"house": "line 2 was not loaded, since a key", "https://someone:kumquat@host.example/r": "line 2 was not loaded, since a key"} {
		row := `{"other_rulebook":"` + parent + `","version":"1.0.0","content_hash":"` + heldHash + `"}`
		err := loadRows(t, loaderChecks(t)[0], storeRows{"rulebook_extends": {row, row}})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "kumquat") {
			t.Errorf("two rows of a parent = %v, want a refusal that says %s and no address", err, want)
		}
	}
}

package link_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestASetWithOwnGroupsTakesAGroupTheExampleHasNot: a set the rulebook marks
// takes the project's own groups, named as words, beside the known ones, and a
// set without the mark refuses them as before.
//
// Risk: a project cannot name its libraries, or any set takes any name.
func TestASetWithOwnGroupsTakesAGroupTheExampleHasNot(t *testing.T) {
	t.Parallel()
	declared := []model.Place{{ID: "layers", Shape: "sets"}, {ID: "libs", Shape: "sets", OwnGroups: true}}
	groups := map[string][]string{"layers": {"core"}, "libs": {"mail"}}
	named := func(id, group string) (map[string]link.Place, error) {
		return link.Named(map[string]any{id: map[string]any{group: []any{"src/**"}}}, declared, groups)
	}
	for _, group := range []string{"mail", "maill", "cloud.google.com/go", "@scope/name"} {
		got, err := named("libs", group)
		if err != nil || len(got["libs"].Groups[group]) != 1 {
			t.Errorf("%q: %+v, %v", group, got["libs"], err)
		}
	}
	if _, err := named("libs", "__proto"); err != nil {
		t.Errorf("__proto: %v", err)
	}
	if _, err := named("libs", "__proto__"); err == nil || !strings.Contains(err.Error(), "no group of the name __proto__") {
		t.Errorf("__proto__: %v, want a refusal", err)
	}
	for why, at := range map[string][2]string{"words of": {"libs", "zorb)|("}, "no group": {"layers", "zorb"}} {
		if _, err := named(at[0], at[1]); err == nil || !strings.Contains(err.Error(), why) || strings.Contains(err.Error(), "zorb") {
			t.Errorf("%v: %v, want a refusal with %q and no name", at, err, why)
		}
	}
}

// TestAWholeSetFillsANullWithItsGroups: the bare id of a set that takes own
// groups puts the mapping, group to paths, where a null stands, and waits where
// the project named none.
//
// Risk: a checker that reads a table of groups is given none of the project's.
func TestAWholeSetFillsANullWithItsGroups(t *testing.T) {
	t.Parallel()
	libs := link.Place{Sets: true, Own: true, Groups: map[string][]string{"a.b/c": {"x/**"}, "mail": {"m/**"}}}
	places := map[string]link.Place{
		"libs":  libs,
		"none":  {Sets: true, Own: true},
		"let":   {Sets: true, Own: true, Exempts: true, Groups: map[string][]string{"a": {"x"}}},
		"plain": {Sets: true, Groups: map[string][]string{"core": {"c/**"}}},
	}
	for name, c := range map[string]struct{ options, fills, want, waits, refused string }{
		"a whole option":            {options: `{"table":null}`, fills: `{"/table":"libs"}`, want: `{"table":{"a.b/c":["x/**"],"mail":["m/**"]}}`},
		"a key of a mapping":        {options: `{"m":{"table":null,"k":1}}`, fills: `{"/m/table":"libs"}`, want: `{"m":{"k":1,"table":{"a.b/c":["x/**"],"mail":["m/**"]}}}`},
		"none named":                {options: `{"table":null}`, fills: `{"/table":"none"}`, waits: "none"},
		"a set without the mark":    {options: `{"a":null}`, fills: `{"/a":"plain"}`, refused: "filled by one of them"},
		"an exempting set excluded": {options: `{"a":null}`, fills: `{"/a":"!let"}`, refused: "whole set"},
		"excluded":                  {options: `{"a":null}`, fills: `{"/a":"!libs"}`, refused: "exempts nothing"},
		"an item of a list":         {options: `{"a":[null]}`, fills: `{"/a/0":"libs"}`, refused: "whole set"},
		"a field of an item":        {options: `{"a":[{"f":null}]}`, fills: `{"/a/0/f":"libs"}`, refused: "whole set"},
	} {
		var options, fills map[string]any
		if err := json.Unmarshal([]byte(c.options), &options); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.fills), &fills); err != nil {
			t.Fatal(err)
		}
		got, err := link.Fill(options, fills, places)
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: err %v, want one with %q", name, err, c.refused)
			}
			continue
		}
		have, _ := json.Marshal(got.Options)
		want := c.want
		if want == "" {
			want = "null"
		}
		if err != nil || string(have) != want || strings.Join(got.Waits, " ") != c.waits {
			t.Errorf("%s: options %s, waits %q, %v", name, have, got.Waits, err)
		}
	}
}

package jsonschema_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// healthDoc is a health of the seven numbers, each 1 but the third, which is
// the members given.
func healthDoc(third string) []byte {
	var rows []string
	for i, n := range model.HealthNames() {
		if i == 2 {
			rows = append(rows, `{"name":"`+n+`"`+third+`}`)
			continue
		}
		rows = append(rows, `{"name":"`+n+`","value":1}`)
	}
	return []byte(`{"numbers":[` + strings.Join(rows, ",") + `]}`)
}

// TestAHealthNumberHasAValueOrAReason: the schema itself holds a number to
// exactly one of the two, so any reader that checks it does.
func TestAHealthNumberHasAValueOrAReason(t *testing.T) {
	t.Parallel()
	s := contractSchema(t)
	for _, tc := range []struct {
		name, third string
		bad         bool
	}{
		{"a value", `,"value":0.5`, false},
		{"a value of 0", `,"value":0`, false},
		{"a value and a null reason", `,"value":1,"reason":null`, false},
		{"a reason", `,"reason":"no proof ran"`, false},
		{"a reason and a null value", `,"value":null,"reason":"no proof ran"`, false},
		{"both", `,"value":0,"reason":"no proof ran"`, true},
		{"neither", ``, true},
		{"two nulls", `,"value":null,"reason":null`, true},
		{"a null value alone", `,"value":null`, true},
		{"a reason nothing gives", `,"reason":"no proof has run"`, true},
		{"an empty reason", `,"reason":""`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := s.Check("v3/entity-health.schema.json", healthDoc(tc.third), nil)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) > 0) != tc.bad {
				t.Errorf("want refused: %v, got %v", tc.bad, got)
			}
		})
	}
}

// TestTheHealthSchemaListsTheModelsNamesAndReasons: the schema's two lists are
// the model's, so a reason added to one alone is red here.
func TestTheHealthSchemaListsTheModelsNamesAndReasons(t *testing.T) {
	t.Parallel()
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("no %s on the way to %v", k, keys)
			}
			v = m[k]
		}
		return v
	}
	texts := func(v any) []string {
		var out []string
		for _, x := range v.([]any) {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	fields := at(any(loadContractSchemas(t)["v3/entity-health.schema.json"]), "properties", "numbers", "items", "properties")
	if got := texts(at(fields, "name", "enum")); !slices.Equal(got, model.HealthNames()) {
		t.Errorf("the schema names %q, the model %q", got, model.HealthNames())
	}
	var want []string
	for _, reasons := range []func(string) []string{model.HealthReasons, model.ResolvedHealthReasons} {
		for _, n := range model.HealthNames() {
			for _, why := range reasons(n) {
				if !slices.Contains(want, why) {
					want = append(want, why)
				}
			}
		}
	}
	if got := texts(at(at(fields, "reason", "anyOf").([]any)[0], "enum")); !slices.Equal(got, want) {
		t.Errorf("the schema's reasons are %q, the model's %q", got, want)
	}
}

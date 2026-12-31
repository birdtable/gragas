package jsonschema_test

import (
	"testing"
)

// A rule with a binding states its strength, status and origin; a rule with
// none, such as a project's own draft, may leave them out.
func TestARuleWithABindingStatesItsStrengthStatusAndOrigin(t *testing.T) {
	t.Parallel()
	s := formatSchema(t)
	const head, binding = `{"id":"go.errors.1","statement":"s"`, `,"bindings":[{"tool":"review","target":"prose","key":"k","severity":"error","rung":6,"run_point":"review","no_tool":"w"}]`
	const all = `,"strength":"must","status":"active","origin":"authored"`
	for name, tc := range map[string]struct {
		rest string
		bad  bool
	}{
		"no binding, none of the three": {"", false},
		"a binding and the three":       {binding + all, false},
		"a binding and none":            {binding, true},
		"a binding and no origin":       {binding + `,"strength":"must","status":"active"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := s.Check("v3/rule.schema.json", []byte(head+tc.rest+"}"), nil)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got) > 0) != tc.bad {
				t.Errorf("want refused: %v, got %v", tc.bad, got)
			}
		})
	}
}

package project_test

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheSchemaOfARecordedRowIsTheParsersOwn holds the published schema of the checks file to what the parser reads.
//
// Risk: a name an editor takes for right and gragas refuses, or one that gragas reads and no editor knows.
func TestTheSchemaOfARecordedRowIsTheParsersOwn(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/project/schema/v1/checks.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	recorded := memberOf(doc, "recorded")
	properties, _ := recorded["properties"].(map[string]any)
	var own []string
	for f := range reflect.TypeFor[model.HeldRecorded]().Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		own = append(own, name)
	}
	slices.Sort(own)
	if got := slices.Sorted(maps.Keys(properties)); !slices.Equal(got, own) {
		t.Errorf("the schema's names are %q, the parser's %q", got, own)
	}
	queries, _ := properties["queries"].(map[string]any)
	named, _ := queries["properties"].(map[string]any)
	var required []string
	list, _ := queries["required"].([]any)
	for _, v := range list {
		if s, ok := v.(string); ok {
			required = append(required, s)
		}
	}
	slices.Sort(required)
	want := slices.Sorted(slices.Values(model.SchemaQueries()))
	if got := slices.Sorted(maps.Keys(named)); !slices.Equal(got, want) || !slices.Equal(required, want) {
		t.Errorf("the schema's queries are %q and it requires %q, the parser's are %q", got, required, want)
	}
}

// memberOf is the first object that a member of that name holds, at any depth, and nil where there is none.
func memberOf(v any, name string) map[string]any {
	switch v := v.(type) {
	case map[string]any:
		if found, ok := v[name].(map[string]any); ok {
			return found
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			if found := memberOf(v[k], name); found != nil {
				return found
			}
		}
	case []any:
		for _, x := range v {
			if found := memberOf(x, name); found != nil {
				return found
			}
		}
	}
	return nil
}

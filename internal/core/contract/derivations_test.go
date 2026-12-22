package contract

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// assets is where the format and project schemas sit.
const assets = "../../host/assets/"

// sectionFields are the field names of each section of the reference.
func sectionFields(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for file, text := range schemaFiles(t) {
		if path.Base(file) == CommonFile {
			continue
		}
		v, err := ordered.ParseYAML([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		node, ok := v.(*ordered.Map)
		if !ok {
			t.Fatalf("%s is not an object", file)
		}
		for _, r := range Rows(node) {
			section := strings.TrimSuffix(path.Base(file), ".schema.json")
			out[section] = append(out[section], r.Name)
		}
	}
	return out
}

// propertyNames adds every key of every "properties" object under node.
func propertyNames(node any, into map[string]bool) {
	switch x := node.(type) {
	case map[string]any:
		if props, ok := x["properties"].(map[string]any); ok {
			for k := range props {
				into[k] = true
			}
		}
		for _, v := range x {
			propertyNames(v, into)
		}
	case []any:
		for _, v := range x {
			propertyNames(v, into)
		}
	}
}

// statedNames are the field names the files of each authored section hold.
func statedNames(t *testing.T, sections map[string][]string) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	for section, files := range sections {
		out[section] = map[string]bool{}
		for _, f := range files {
			b, err := os.ReadFile(assets + f)
			if err != nil {
				t.Fatal(err)
			}
			var node any
			if err := json.Unmarshal(b, &node); err != nil {
				t.Fatal(err)
			}
			propertyNames(node, out[section])
		}
	}
	return out
}

// kindFaults are what is wrong with k over the fields of each section.
func kindFaults(k kinds, fields map[string][]string, stated map[string]map[string]bool) []string {
	var out []string
	named := func(table, key string) {
		section, field, whole := strings.Cut(key, "/")
		if fields[section] == nil || (whole && !slices.Contains(fields[section], field)) {
			out = append(out, table+" names no field: "+key)
		}
	}
	for key := range k.Rules {
		named("a rule", key)
		if k.Unwritten[key] {
			out = append(out, "a rule for a field nothing writes: "+key)
		}
	}
	for key := range k.AuthoredFields {
		named("the authored list", key)
	}
	for key := range k.Unwritten {
		named("the unwritten list", key)
	}
	for section, names := range fields {
		for _, field := range names {
			key, got := section+"/"+field, k.of(section, field)
			if got == derivationMissing {
				out = append(out, "no kind: "+key)
				continue
			}
			if got == derivationUnwritten || got == derivationAuthored {
				out = append(out, "no meaning: "+key)
			}
			if k.Rules[key] != "" || !strings.HasPrefix(got, derivationAuthored) {
				continue
			}
			switch {
			case isDerivedName(field):
				out = append(out, "a derived field reads authored: "+key)
			case k.AuthoredFields[key] == "" && !stated[section][strings.TrimSuffix(field[strings.LastIndex(field, ".")+1:], "[]")]:
				out = append(out, "authored, and no file holds its name: "+key)
			}
		}
	}
	for section, meanings := range k.Meanings {
		for field := range meanings {
			switch got := k.of(section, field); {
			case !slices.Contains(fields[section], field):
				out = append(out, "a meaning names no field: "+section+"/"+field)
			case k.Rules[section+"/"+field] != "" || got == derivationMissing:
				out = append(out, "a meaning no page shows: "+section+"/"+field)
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestEveryFieldOfTheReferenceHasItsKind: every rule, authored and unwritten
// entry names a field that exists; every field is derived by a rule, authored
// under a name a format or project schema holds, or written by nothing; and a
// field the spec calls derived is never authored. Risk: a new derived field
// taking its section's "authored", or a rule outliving its field.
func TestEveryFieldOfTheReferenceHasItsKind(t *testing.T) {
	t.Parallel()
	k := derivationTables()
	for _, f := range kindFaults(k, sectionFields(t), statedNames(t, k.AuthoredSections)) {
		t.Error(f)
	}
}

// TestTheKindCheckGoesRed: each of its refusals, planted.
func TestTheKindCheckGoesRed(t *testing.T) {
	t.Parallel()
	fields := map[string][]string{"entity-rule": {"id", "score", "standing"}, "document-grid": {"cells"}}
	real := derivationTables()
	k := kinds{
		Rules:            map[string]string{"entity-rule/gone": "x", "entity-rule/id": "x"},
		AuthoredSections: maps.Clone(real.AuthoredSections),
		AuthoredFields:   map[string]string{},
		Unwritten:        map[string]bool{"entity-rule/id": true},
		Meanings:         map[string]map[string]string{"entity-rule": {"nothing": "x"}},
	}
	got := kindFaults(k, fields, statedNames(t, real.AuthoredSections))
	for _, want := range []string{
		"a rule names no field: entity-rule/gone",
		"a rule for a field nothing writes: entity-rule/id",
		"a derived field reads authored: entity-rule/standing",
		"authored, and no file holds its name: entity-rule/score",
		"no kind: document-grid/cells",
		"no meaning: entity-rule/score",
		"a meaning names no field: entity-rule/nothing",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("no fault %q in %v", want, got)
		}
	}
}

// A relation is read from a $ref wherever it stands, and from no other key.
func TestTheRelationsComeFromTheSchemasRefs(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseStrict([]byte(`{"properties": {
		"one": {"$ref": "entity-b.schema.json"},
		"many": {"type": "array", "items": {"anyOf": [{"$ref": "entity-c.schema.json"}]}},
		"word": {"$ref": "common.schema.json#/$defs/text"},
		"said": {"description": "entity-d.schema.json"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	schema, ok := v.(*ordered.Map)
	if !ok {
		t.Fatalf("parsed a %T", v)
	}
	holds, heldBy := relations(map[string]*ordered.Map{"entity-a.schema.json": schema})
	got := relationLine(holds["entity-a"], heldBy["entity-a"]) + relationLine(holds["entity-b"], heldBy["entity-b"])
	want := "Holds: [entity-b](#entity-b), [entity-c](#entity-c).\n\nHeld by: [entity-a](#entity-a).\n\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A field is shown by the first document that holds a value for it, in the
// section of the entity that holds it; an empty value shows nothing.
func TestTheShownFieldsComeFromTheFixtureDocuments(t *testing.T) {
	t.Parallel()
	all := map[string]*ordered.Map{}
	for name, text := range map[string]string{
		"document-grid.schema.json": `{"properties": {"rows": {"type": "array", "items": {"$ref": "entity-a.schema.json"}}}}`,
		"entity-a.schema.json":      `{"properties": {"held": {"type": "string"}, "empty": {"type": "string"}, "in": {"type": "object", "properties": {"deep": {}}}}}`,
	} {
		v, err := ordered.ParseStrict([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		all[name], _ = v.(*ordered.Map)
	}
	got, err := Shown(all, map[string][]byte{"grid.json": []byte(`{"rows": [{"held": "x", "empty": "", "in": {"deep": 1}}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"document-grid/rows": "grid.json", "entity-a/held": "grid.json", "entity-a/in": "grid.json", "entity-a/in.deep": "grid.json"}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

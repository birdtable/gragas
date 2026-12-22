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
			switch {
			case got == derivationMissing:
				out = append(out, "no kind: "+key)
			case got != derivationAuthored:
			case isDerivedName(field):
				out = append(out, "a derived field reads authored: "+key)
			case k.AuthoredFields[key] == "" && !stated[section][strings.TrimSuffix(field[strings.LastIndex(field, ".")+1:], "[]")]:
				out = append(out, "authored, and no file holds its name: "+key)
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
	}
	got := kindFaults(k, fields, statedNames(t, real.AuthoredSections))
	for _, want := range []string{
		"a rule names no field: entity-rule/gone",
		"a rule for a field nothing writes: entity-rule/id",
		"a derived field reads authored: entity-rule/standing",
		"authored, and no file holds its name: entity-rule/score",
		"no kind: document-grid/cells",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("no fault %q in %v", want, got)
		}
	}
}

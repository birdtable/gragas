package model_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// The format schemas of v3 (docs/architecture.md section 7.1) describe
// the files the rulebook types of this package are read from. These tests hold
// the two to each other in both directions, hold the schemas to their
// hand-written examples' fields and enum members. They read the schema files where they stand,
// beside host/assets, which embeds them; cmd/gragas holds the embedded copy to
// the examples through the Schema port.

// schemaDir is the folder of the format schemas, from this package's folder.
const schemaDir = "../host/assets/format/schema"

// examples is the folder of the goldens: for each file kind, <kind>.valid.json
// holds hand-authored valid documents.
const examples = "../testdata/format-v3"

// fileKinds are the file kinds of section 7.1 and the adapter of section 4.1, and the schema of each.
func fileKinds() map[string]string {
	return map[string]string{
		"identity":  "v3/identity.schema.json",
		"structure": "v3/structure.schema.json",
		"terms":     "v3/terms.schema.json",
		"rule":      "v3/rule.schema.json",
		"sources":   "v3/sources.schema.json",
		"decisions": "v3/decisions.schema.json",
		"rulemap":   "v3/rulemap.schema.json",
		"history":   "v3/history.schema.json",
	}
}

func kindNames() []string {
	var out []string
	for k := range fileKinds() {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func readJSON(t *testing.T, p string) any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return v
}

// ---------------------------------------------------------------------------
// Walking the schemas.

// set is the format schemas as decoded JSON, by name below the schema folder.
type set map[string]map[string]any

func loadSet(t *testing.T) set {
	t.Helper()
	s := set{}
	versions, err := os.ReadDir(schemaDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		if !v.IsDir() {
			continue
		}
		entries, err := os.ReadDir(path.Join(schemaDir, v.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			name := path.Join(v.Name(), e.Name())
			m, ok := readJSON(t, path.Join(schemaDir, name)).(map[string]any)
			if !ok {
				t.Fatalf("%s is not an object", name)
			}
			s[name] = m
		}
	}
	return s
}

// pointer follows a JSON pointer in file, following a $ref at every step, and
// answers the file the node is in and the node.
func (s set) pointer(t *testing.T, file, ptr string) (string, map[string]any) {
	t.Helper()
	node := any(s[file])
	for step := range strings.SplitSeq(strings.Trim(ptr, "/"), "/") {
		if step == "" {
			continue
		}
		file, node = s.deref(t, file, node)
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("%s %s: no object at %q", file, ptr, step)
		}
		node = m[step]
		if node == nil {
			t.Fatalf("%s %s: no %q", file, ptr, step)
		}
	}
	file, node = s.deref(t, file, node)
	m, _ := node.(map[string]any)
	return file, m
}

// deref follows the $ref of node, if it has one, until it has none.
func (s set) deref(t *testing.T, file string, node any) (string, any) {
	t.Helper()
	for range 10 {
		m, ok := node.(map[string]any)
		if !ok {
			return file, node
		}
		ref, ok := m["$ref"].(string)
		if !ok {
			return file, node
		}
		name, ptr, _ := strings.Cut(ref, "#")
		if name != "" {
			file = path.Join(path.Dir(file), name)
		}
		if _, ok := s[file]; !ok {
			t.Fatalf("%s: $ref %q names a schema that is not embedded", file, ref)
		}
		node = any(s[file])
		for step := range strings.SplitSeq(strings.Trim(ptr, "/"), "/") {
			if step != "" {
				node = node.(map[string]any)[step]
			}
		}
	}
	t.Fatalf("%s: $ref loop", file)
	return file, nil
}

func join(prefix, k string) string {
	if prefix == "" {
		return k
	}
	return prefix + "." + k
}

// schemaPaths are the field paths below node: a property is its name under
// its parent's, and a list's items are "[]" after the list's.
func (s set) schemaPaths(t *testing.T, file string, node any, prefix string, out map[string]bool) {
	t.Helper()
	file, node = s.deref(t, file, node)
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if props, ok := m["properties"].(map[string]any); ok {
		for k, v := range props {
			p := join(prefix, k)
			out[p] = true
			s.schemaPaths(t, file, v, p, out)
		}
	}
	if items, ok := m["items"]; ok {
		s.schemaPaths(t, file, items, prefix+"[]", out)
	}
}

// goPaths are the field paths of a Go type, in the same form.
func goPaths(typ reflect.Type, prefix string, out map[string]bool) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return
	}
	for f := range typ.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		p := join(prefix, name)
		out[p] = true
		ft := f.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Slice {
			p += "[]"
			ft = ft.Elem()
		}
		goPaths(ft, p, out)
	}
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// typeMap says which Go type each schema, or part of one, describes. Book is
// not here: it is assembled from the others, and a test below holds its
// fields to them.
type typed struct {
	file, ptr string
	typ       reflect.Type
}

func typeMap() []typed {
	return []typed{
		{"v3/identity.schema.json", "", reflect.TypeFor[model.RulebookIdentity]()},
		{"v3/structure.schema.json", "", reflect.TypeFor[model.Structure]()},
		{"v3/terms.schema.json", "/properties/terms/items", reflect.TypeFor[model.Term]()},
		{"v3/rule.schema.json", "", reflect.TypeFor[model.Rule]()},
		{"v3/sources.schema.json", "/properties/sources/items", reflect.TypeFor[model.Source]()},
		{"v3/decisions.schema.json", "/properties/decisions/items", reflect.TypeFor[model.Decision]()},
		{"v3/rulemap.schema.json", "", reflect.TypeFor[model.RuleMapDecl]()},
		{"v3/rulemap.schema.json", "/properties/rows/items", reflect.TypeFor[model.RuleMapRow]()},
		{"v3/history.schema.json", "", reflect.TypeFor[model.HistoryEntry]()},
	}
}

// envelopes are the root properties of a file schema that no type holds: the
// format version and the list the entities stand in.
func envelopes() map[string][]string {
	return map[string][]string{
		"v3/terms.schema.json":     {"format", "terms"},
		"v3/sources.schema.json":   {"format", "sources"},
		"v3/decisions.schema.json": {"format", "decisions"},
		"v3/rulemap.schema.json":   {"format", "toward", "version", "source", "fingerprint", "rows"},
	}
}

func TestEveryFieldOfTheModelIsInASchemaAndEveryFieldOfASchemaIsInTheModel(t *testing.T) {
	t.Parallel()
	s := loadSet(t)
	for _, c := range typeMap() {
		t.Run(c.typ.Name(), func(t *testing.T) {
			t.Parallel()
			file, node := s.pointer(t, c.file, c.ptr)
			want := map[string]bool{}
			s.schemaPaths(t, file, node, "", want)
			got := map[string]bool{}
			goPaths(c.typ, "", got)
			if c.ptr == "" {
				dropLeftToTheReader(t, want, c.file)
				dropOfALayerAlone(t, got, c.file)
			}
			for _, p := range sorted(got) {
				if !want[p] {
					t.Errorf("model.%s has the field %s, which %s does not have", c.typ.Name(), p, c.file)
				}
			}
			for _, p := range sorted(want) {
				if !got[p] {
					t.Errorf("%s has the field %s, which model.%s does not have", c.file, p, c.typ.Name())
				}
			}
		})
	}
	for file, want := range envelopes() {
		_, root := s.pointer(t, file, "")
		have := map[string]bool{}
		for k := range root["properties"].(map[string]any) {
			have[k] = true
		}
		if !slices.Equal(sorted(have), sortedList(want)) {
			t.Errorf("%s has the root fields %v, want %v", file, sorted(have), sortedList(want))
		}
	}
}

// leftToTheReader are the members of a type's whole file that the type leaves to
// the file's own reader: of rulebook.json, the lines on a base's rules.
func leftToTheReader() map[string][]string {
	return map[string][]string{"v3/identity.schema.json": {"base.take", "change", "level", "skip"}}
}

// ofALayerAlone are the fields of a type that its file does not take, though the
// type has them: one Go type serves base and a layer of bases, and a release
// alone writes these, into a layer. A person may not write them in base.
func ofALayerAlone() map[string][]string {
	return map[string][]string{"v3/identity.schema.json": {"base.allow", "base.lock", "base.require", "base.require_rules"}}
}

// dropOfALayerAlone takes out of got each field ofALayerAlone lists for file,
// with all it holds, and fails for one the type doesn't have.
func dropOfALayerAlone(t *testing.T, got map[string]bool, file string) {
	t.Helper()
	for _, member := range ofALayerAlone()[file] {
		if !got[member] {
			t.Errorf("the type of %s has no field %s", file, member)
		}
		for p := range got {
			if p == member || strings.HasPrefix(p, member+"[]") || strings.HasPrefix(p, member+".") {
				delete(got, p)
			}
		}
	}
}

// dropLeftToTheReader takes out of want each member leftToTheReader lists for
// file, with all it holds, and fails for one the schema doesn't have.
func dropLeftToTheReader(t *testing.T, want map[string]bool, file string) {
	t.Helper()
	for _, member := range leftToTheReader()[file] {
		if !want[member] {
			t.Errorf("%s has no field %s, which no type holds", file, member)
		}
		for p := range want {
			if p == member || strings.HasPrefix(p, member+"[]") || strings.HasPrefix(p, member+".") {
				delete(want, p)
			}
		}
	}
}

func sortedList(l []string) []string {
	out := slices.Clone(l)
	sort.Strings(out)
	return out
}

func TestEveryFieldOfBookIsOneOfTheTypesTheSchemasDescribe(t *testing.T) {
	t.Parallel()
	described := map[reflect.Type]bool{}
	for _, c := range typeMap() {
		described[c.typ] = true
	}
	book := reflect.TypeFor[model.Book]()
	for f := range book.Fields() {
		ft := f.Type
		if ft.Kind() == reflect.Slice {
			ft = ft.Elem()
		}
		if ft == reflect.TypeFor[model.BookLock]() {
			continue // the join makes it from each identity's lock and allow, which the schema describes
		}
		if ft.Kind() == reflect.Map {
			if f.Name == "Anchors" || f.Name == "ToolParts" { // ToolParts is read from the tables
				continue
			}
			ft = ft.Elem() // a map is judged by the type of its values
		}
		if ft == reflect.TypeFor[model.Opaque]() {
			continue // an opaque file, which no schema describes by design
		}
		if ft == reflect.TypeFor[model.Vocabulary]() || ft == reflect.TypeFor[model.Sign]() {
			continue // read from the tables, whose published DDL describes it
		}
		if ft == reflect.TypeFor[model.BookAsks]() {
			continue // the join makes it from each identity's require, which the schema describes
		}
		if !described[ft] {
			t.Errorf("Book.%s is %s, which no schema describes", f.Name, ft)
		}
	}
}

// ---------------------------------------------------------------------------
// The examples are held to the type, in both directions.

func goldenPaths(v any, prefix string, out map[string]bool) {
	switch n := v.(type) {
	case map[string]any:
		for k, c := range n {
			p := join(prefix, k)
			out[p] = true
			goldenPaths(c, p, out)
		}
	case []any:
		for _, c := range n {
			goldenPaths(c, prefix+"[]", out)
		}
	}
}

func TestTheValidExamplesExerciseEveryFieldOfTheirSchemaAndNoOther(t *testing.T) {
	t.Parallel()
	s := loadSet(t)
	for _, kind := range kindNames() {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			file := fileKinds()[kind]
			schema := map[string]bool{}
			s.schemaPaths(t, file, s[file], "", schema)
			open := map[string]bool{}
			for p := range schema {
				open[p] = true
			}
			for p := range schema {
				for q := range schema {
					if strings.HasPrefix(q, p+".") || strings.HasPrefix(q, p+"[]") {
						delete(open, p)
						break
					}
				}
			}
			golden := map[string]bool{}
			goldenPaths(readJSON(t, path.Join(examples, kind+".valid.json")), "", golden)
			golden = trimRoot(golden)
			for p := range golden {
				if schema[p] {
					continue
				}
				under := false
				for o := range open {
					if strings.HasPrefix(p, o+".") || strings.HasPrefix(p, o+"[]") {
						under = true
					}
				}
				if !under {
					t.Errorf("the example has the field %s, which the schema does not have", p)
				}
			}
			for _, p := range sorted(schema) {
				if !golden[p] {
					t.Errorf("no example has the field %s", p)
				}
			}
		})
	}
}

// trimRoot drops the "[]" the array of documents puts before every path.
func trimRoot(in map[string]bool) map[string]bool {
	out := map[string]bool{}
	for p := range in {
		p = strings.TrimPrefix(p, "[]")
		p = strings.TrimPrefix(p, ".")
		if p != "" {
			out[p] = true
		}
	}
	return out
}

// enumCase is one closed set: the Go values, the schema node that lists them
// and the example that must show each member.
type enumCase struct {
	name      string
	file, ptr string
	golden    string
	key       string
	members   []string
}

func strs[T ~string](l []T) []string {
	out := make([]string, len(l))
	for i, v := range l {
		out[i] = string(v)
	}
	return out
}

func enumCases() []enumCase {
	return []enumCase{
		{name: "status", file: "v3/rule.schema.json", ptr: "/properties/status", golden: "rule", key: "status", members: strs(model.Statuses())},
		{name: "strength", file: "v3/rule.schema.json", ptr: "/properties/strength", golden: "rule", key: "strength", members: strs(model.Strengths())},
		{name: "origin", file: "v3/rule.schema.json", ptr: "/properties/origin", golden: "rule", key: "origin", members: strs(model.Origins())},
		{name: "backs", file: "v3/rule.schema.json", ptr: "/properties/sources/items/properties/backs", golden: "rule", key: "backs", members: model.Format3Words()},
		{name: "pair target", file: "v3/rule.schema.json", ptr: "/properties/pairs/items/properties/target", golden: "rule", key: "target", members: strs(model.TargetTypes())},
		{name: "binding target", file: "v3/rule.schema.json", ptr: "/$defs/binding/properties/target", golden: "rule", key: "target", members: strs(model.TargetTypes())},
		{name: "severity", file: "v3/rule.schema.json", ptr: "/$defs/binding/properties/severity", golden: "rule", key: "severity", members: strs(model.BindingSeverities())},
		{name: "run point", file: "v3/rule.schema.json", ptr: "/$defs/binding/properties/run_point", golden: "rule", key: "run_point", members: strs(model.RunPoints())},
		{name: "identity kind", file: "v3/identity.schema.json", ptr: "/properties/kind", golden: "identity", key: "kind", members: strs(model.IdentityKinds())},
		{name: "contribution", file: "v3/identity.schema.json", ptr: "/properties/governance/properties/contribution", golden: "identity", key: "contribution", members: strs(model.Contributions())},
		{name: "checker proof", file: "v3/identity.schema.json", ptr: "/properties/governance/properties/checker_proof", golden: "identity", key: "checker_proof", members: strs(model.ProofLevels())},
		{name: "source kind", file: "v3/sources.schema.json", ptr: "/properties/sources/items/properties/kind", golden: "sources", key: "kind", members: strs(model.SourceKinds())},
		{name: "map mark", file: "v3/rulemap.schema.json", ptr: "/properties/rows/items/properties/mark", golden: "rulemap", key: "mark", members: strs(model.MapMarks())},
	}
}

func valuesOf(v any, key string, out map[string]bool) {
	switch n := v.(type) {
	case map[string]any:
		for k, c := range n {
			if k == key {
				if s, ok := c.(string); ok {
					out[s] = true
				}
			}
			valuesOf(c, key, out)
		}
	case []any:
		for _, c := range n {
			valuesOf(c, key, out)
		}
	}
}

func TestEveryEnumIsTheGoSetAndEveryMemberIsInAnExample(t *testing.T) {
	t.Parallel()
	s := loadSet(t)
	for _, c := range enumCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, node := s.pointer(t, c.file, c.ptr)
			list, ok := node["enum"].([]any)
			if !ok {
				t.Fatalf("%s %s is not an enum", c.file, c.ptr)
			}
			var schema []string
			for _, v := range list {
				schema = append(schema, v.(string))
			}
			if !slices.Equal(sortedList(schema), sortedList(c.members)) {
				t.Errorf("the schema lists %v, model lists %v", schema, c.members)
			}
			seen := map[string]bool{}
			valuesOf(readJSON(t, path.Join(examples, c.golden+".valid.json")), c.key, seen)
			for _, m := range c.members {
				if !seen[m] {
					t.Errorf("no %s example shows the %s %q", c.golden, c.name, m)
				}
			}
		})
	}
	t.Run("rung", func(t *testing.T) {
		_, node := s.pointer(t, "v3/rule.schema.json", "/$defs/binding/properties/rung")
		if node["minimum"] != float64(0) || node["maximum"] != float64(model.MaxRung) {
			t.Errorf("the rung runs %v to %v, want 0 to %d", node["minimum"], node["maximum"], model.MaxRung)
		}
		seen := map[float64]bool{}
		var walk func(v any)
		walk = func(v any) {
			switch n := v.(type) {
			case map[string]any:
				if r, ok := n["rung"].(float64); ok {
					seen[r] = true
				}
				for _, c := range n {
					walk(c)
				}
			case []any:
				for _, c := range n {
					walk(c)
				}
			}
		}
		walk(readJSON(t, path.Join(examples, "rule.valid.json")))
		for r := model.Rung(0); r <= model.MaxRung; r++ {
			if !seen[float64(r)] {
				t.Errorf("no example shows the rung %d", r)
			}
		}
	})
}

// ---------------------------------------------------------------------------
// Status, standing and the words that are gone.

func TestTheStatusSetIsExactlyProposedTrialActiveRetiredAndStandingIsNoField(t *testing.T) {
	t.Parallel()
	if got := strs(model.Statuses()); !slices.Equal(got, []string{"proposed", "trial", "active", "retired"}) {
		t.Errorf("the statuses are %v", got)
	}
	s := loadSet(t)
	for name, m := range s {
		var walk func(node any, where string)
		walk = func(node any, where string) {
			n, ok := node.(map[string]any)
			if !ok {
				return
			}
			if props, ok := n["properties"].(map[string]any); ok {
				for k, v := range props {
					if k == "standing" || k == "tier" || k == "later" {
						t.Errorf("%s defines the field %q at %s: standing is derived and the rung beside a tier is gone", name, k, where)
					}
					walk(v, where+"/"+k)
				}
			}
			for k, v := range n {
				if k == "properties" {
					continue
				}
				walk(v, where+"/"+k)
			}
		}
		walk(m, "")
	}
	for _, c := range typeMap() {
		got := map[string]bool{}
		goPaths(c.typ, "", got)
		for p := range got {
			if strings.Contains(strings.ToLower(p), "standing") {
				t.Errorf("model.%s has the field %s: standing is derived", c.typ.Name(), p)
			}
		}
	}
}

// A schema holds declarations only (gates.registry.8): no conditional, no
// dynamic reference, no format assertion.
func schemaKeywords() []string {
	return []string{"$schema", "$id", "$ref", "$defs", "title", "description", "type", "const", "enum",
		"properties", "additionalProperties", "required", "items", "minItems", "uniqueItems", "minLength", "pattern",
		"minimum", "maximum", "minProperties", "anyOf"}
}

func expressions(node any, where string, out *[]string) {
	n, ok := node.(map[string]any)
	if !ok {
		return
	}
	for k, v := range n {
		if !slices.Contains(schemaKeywords(), k) {
			*out = append(*out, where+": "+k)
			continue
		}
		switch k {
		case "properties", "$defs":
			for name, c := range v.(map[string]any) {
				expressions(c, where+"/"+name, out)
			}
		case "items", "additionalProperties":
			expressions(v, where+"/"+k, out)
		case "anyOf":
			for i, c := range v.([]any) {
				expressions(c, fmt.Sprintf("%s/anyOf/%d", where, i), out)
			}
		}
	}
}

func TestNoFormatSchemaHoldsAnExpression(t *testing.T) {
	t.Parallel()
	var found []string
	for name, m := range loadSet(t) {
		expressions(m, name, &found)
	}
	if len(found) > 0 {
		t.Errorf("the schemas hold keywords that are not declarations: %v", found)
	}
	var planted []string
	expressions(map[string]any{"properties": map[string]any{"a": map[string]any{"if": map[string]any{}}}}, "planted", &planted)
	if len(planted) != 1 {
		t.Errorf("the guard did not see a planted if: %v", planted)
	}
}

// Every file carries its format version, and a reader tells an older file from
// a newer one by it (store.schemas.2).
func TestEveryFileSchemaRequiresTheFormatVersionAndOnlyTheRuleDoesNot(t *testing.T) {
	t.Parallel()
	s := loadSet(t)
	for _, kind := range kindNames() {
		file := fileKinds()[kind]
		req, _ := s[file]["required"].([]any)
		has := slices.Contains(req, any("format"))
		if kind == "rule" && has {
			t.Errorf("a rule is no file of its own and carries no format")
		}
		if kind != "rule" && !has {
			t.Errorf("%s does not require the format version", file)
		}
	}
	_, node := s.pointer(t, "v3/defs.schema.json", "/$defs/format")
	if node["const"] != float64(model.FormatVersion) {
		t.Errorf("the schemas write format %v, model says %d", node["const"], model.FormatVersion)
	}
}

// open walks node and lists where an object (type object, so not a branch that
// only adds a constraint to an object its parent already guards) declares
// properties and does not
// forbid the others with additionalProperties: false.
func open(node any, where string, out *[]string) {
	switch n := node.(type) {
	case map[string]any:
		if _, has := n["properties"]; has && n["type"] == "object" && n["additionalProperties"] != false {
			*out = append(*out, where)
		}
		for k, v := range n {
			open(v, where+"/"+k, out)
		}
	case []any:
		for i, v := range n {
			open(v, fmt.Sprintf("%s/%d", where, i), out)
		}
	}
}

// An object a schema describes names its fields and refuses the rest, so a
// misspelt field is told and not read as absent.
func TestEveryObjectOfEverySchemaRefusesTheFieldsItDoesNotName(t *testing.T) {
	t.Parallel()
	var found []string
	for name, m := range loadSet(t) {
		open(m, name, &found)
	}
	sort.Strings(found)
	if len(found) > 0 {
		t.Errorf("objects with properties and no additionalProperties: false: %v", found)
	}
	var planted []string
	open(map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{}}}, "planted", &planted)
	if len(planted) != 1 {
		t.Errorf("the guard did not see a planted open object: %v", planted)
	}
}

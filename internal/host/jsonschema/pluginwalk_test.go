package jsonschema_test

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"testing"
)

// The walks over a parsed schema that the plugin schemas are held by.

// witKeywords are the keywords a plugin schema may use. A record is an
// object with named fields; a list, an enum, a string, a number and a flag
// are what they say; a reference, and the bounds of each. A variant is oneOf
// of cases each a reference or a set of required fields, and if and then say
// which fields one case of a kind requires; allOf extends a record by
// another. No keyword makes a map, a union of types or a negation, so
// contract 2 stays in the shapes WIT can say.
func witKeywords() []string {
	return []string{
		"$schema", "$id", "$ref", "$defs", "title", "description",
		"type", "properties", "required", "additionalProperties", "minProperties", "maxProperties",
		"items", "minItems", "maxItems", "uniqueItems",
		"enum", "const", "pattern", "minLength", "maxLength", "minimum", "maximum",
		"oneOf", "allOf", "if", "then",
	}
}

// witProblems is what in the schema node at, under the name at, is not a
// shape WIT can say: a keyword outside witKeywords, a type that is a list or
// null, additionalProperties that is a schema (a map), or a null anywhere a
// value is fixed. An object that does not close its fields is a request,
// which a plugin reads ignoring what it does not know (4.7); the schema says
// nothing of that, and neither does WIT.
func witProblems(node any, at string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		v := m[k]
		switch {
		case !slices.Contains(witKeywords(), k):
			out = append(out, at+": the keyword "+k+" is not one of a record, a list, an enum, a string, a number or a flag")
		case k == "type":
			if s, ok := v.(string); !ok || s == "null" {
				out = append(out, at+": the type is not one named type")
			}
		case k == "enum":
			if l, _ := v.([]any); slices.Contains(l, nil) {
				out = append(out, at+": the enum holds a null")
			}
		case k == "const" && v == nil:
			out = append(out, at+": the const is null")
		}
	}
	if a, has := m["additionalProperties"]; has && a != false {
		out = append(out, at+": additionalProperties is a schema, which makes a map")
	}
	for _, k := range []string{"properties", "$defs"} {
		if sub, ok := m[k].(map[string]any); ok {
			for _, n := range slices.Sorted(maps.Keys(sub)) {
				out = append(out, witProblems(sub[n], at+"/"+k+"/"+n)...)
			}
		}
	}
	out = append(out, witProblems(m["items"], at+"/items")...)
	for _, k := range []string{"oneOf", "allOf"} {
		l, _ := m[k].([]any)
		for i, v := range l {
			out = append(out, witProblems(v, at+"/"+k+"/"+strconv.Itoa(i))...)
		}
	}
	for _, k := range []string{"if", "then"} {
		out = append(out, witProblems(m[k], at+"/"+k)...)
	}
	return out
}

// fieldNames is every field a schema node declares, at any depth.
func fieldNames(node any, out map[string]bool) {
	m, ok := node.(map[string]any)
	if !ok {
		return
	}
	if props, ok := m["properties"].(map[string]any); ok {
		for k, v := range props {
			out[k] = true
			fieldNames(v, out)
		}
	}
	if defs, ok := m["$defs"].(map[string]any); ok {
		for _, v := range defs {
			fieldNames(v, out)
		}
	}
	fieldNames(m["items"], out)
}

// keysOf is every key of every object in a document, at any depth.
func keysOf(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			out[k] = true
			keysOf(e, out)
		}
	case []any:
		for _, e := range x {
			keysOf(e, out)
		}
	}
}

// capProblems is every string and list under the schema node at with no
// cap and no reason in uncapped: a string wants a maxLength, an enum or a
// const, and a list a maxItems, or uniqueItems over an enum.
func capProblems(node any, at string, open map[string]string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	if _, why := open[at]; !why {
		_, hasEnum := m["enum"]
		_, hasConst := m["const"]
		switch m["type"] {
		case "string":
			if _, ok := m["maxLength"]; !ok && !hasEnum && !hasConst {
				out = append(out, at+": a string with no maxLength")
			}
		case "array":
			items, _ := m["items"].(map[string]any)
			_, enumItems := items["enum"]
			if _, ok := m["maxItems"]; !ok && (m["uniqueItems"] != true || !enumItems) {
				out = append(out, at+": a list with no maxItems")
			}
		}
	}
	for _, k := range []string{"properties", "$defs"} {
		if sub, ok := m[k].(map[string]any); ok {
			for _, n := range slices.Sorted(maps.Keys(sub)) {
				out = append(out, capProblems(sub[n], at+"/"+k+"/"+n, open)...)
			}
		}
	}
	out = append(out, capProblems(m["items"], at+"/items", open)...)
	for _, k := range []string{"oneOf", "allOf"} {
		l, _ := m[k].([]any)
		for i, v := range l {
			out = append(out, capProblems(v, at+"/"+k+"/"+strconv.Itoa(i), open)...)
		}
	}
	for _, k := range []string{"if", "then"} {
		out = append(out, capProblems(m[k], at+"/"+k, open)...)
	}
	return out
}

// branches is every if and then at any depth of the schema node at.
func branches(node any, at string) []string {
	var out []string
	switch x := node.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if k == "if" || k == "then" {
				out = append(out, at+"/"+k)
			}
			out = append(out, branches(x[k], at+"/"+k)...)
		}
	case []any:
		for i, v := range x {
			out = append(out, branches(v, at+"/"+strconv.Itoa(i))...)
		}
	}
	return out
}

// tags is whether a property fixes its value: by a const, or by an enum of one
// value, which the generator reads as the same tag.
func tags(p map[string]any) bool {
	if _, ok := p["const"]; ok {
		return true
	}
	values, ok := p["enum"].([]any)
	return ok && len(values) == 1
}

// constTagged is every oneOf at any depth of the schema node at whose cases
// are told apart by a const, or by an enum of one value: a case that fixes the
// value of a field.
func constTagged(node any, at string) []string {
	var out []string
	switch x := node.(type) {
	case map[string]any:
		if cases, ok := x["oneOf"].([]any); ok {
			for _, c := range cases {
				props, _ := c.(map[string]any)["properties"].(map[string]any)
				if slices.ContainsFunc(slices.Collect(maps.Values(props)), func(p any) bool { return tags(p.(map[string]any)) }) {
					out = append(out, at+"/oneOf")
					break
				}
			}
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			out = append(out, constTagged(x[k], at+"/"+k)...)
		}
	case []any:
		for i, v := range x {
			out = append(out, constTagged(v, at+"/"+strconv.Itoa(i))...)
		}
	}
	return out
}

// untyped is every field under the schema node at, a value under properties
// or $defs or a list's items, that names no type, $ref, enum, const, oneOf or
// allOf, but those open names; such a field takes any value, which no WIT
// type says, and a reference taken out of it is red here.
func untyped(node any, at string, open []string) []string {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	field := func(v any, where string) {
		f, ok := v.(map[string]any)
		if !ok || slices.Contains(open, where) {
			return
		}
		for _, k := range []string{"type", "$ref", "enum", "const", "oneOf", "allOf"} {
			if _, has := f[k]; has {
				return
			}
		}
		out = append(out, where+": a field with no type")
	}
	for _, k := range []string{"properties", "$defs"} {
		if sub, ok := m[k].(map[string]any); ok {
			for _, n := range slices.Sorted(maps.Keys(sub)) {
				field(sub[n], at+"/"+k+"/"+n)
				out = append(out, untyped(sub[n], at+"/"+k+"/"+n, open)...)
			}
		}
	}
	if items, ok := m["items"]; ok {
		field(items, at+"/items")
		out = append(out, untyped(items, at+"/items", open)...)
	}
	for _, k := range []string{"oneOf", "allOf"} {
		l, _ := m[k].([]any)
		for i, v := range l {
			out = append(out, untyped(v, at+"/"+k+"/"+strconv.Itoa(i), open)...)
		}
	}
	for _, k := range []string{"if", "then"} {
		out = append(out, untyped(m[k], at+"/"+k, open)...)
	}
	return out
}

// pluginDocsV3 is each contract 3 schema, parsed.
func pluginDocsV3(t *testing.T) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, n := range pluginFilesV3() {
		out[n] = readJSON(t, path.Join(pluginDirV3, n))
	}
	return out
}

// TestThePluginContract3ManifestBranchesOnNoValue: no case of a tool's manifest is
// told apart by a value, and each walk names what is planted.
func TestThePluginContract3ManifestBranchesOnNoValue(t *testing.T) {
	t.Parallel()
	// the manifest is a file a person writes and an approval reads: no
	// branch on a value, as gates.registry.8 holds of the adapter format;
	// the grant's oneOf of three closed
	// records stays
	if got := branches(toolDefV3(t), "manifest.schema.json/$defs/tool"); len(got) > 0 {
		t.Errorf("the manifest branches on a value: %q", got)
	}
	if got := branches(map[string]any{"$defs": map[string]any{"g": map[string]any{"if": map[string]any{}, "then": map[string]any{}}}}, "plant"); len(got) != 2 {
		t.Errorf("a planted if and then gave %q, want both named", got)
	}
	// a oneOf whose branches are told apart by a const is an if and then by
	// another name; the grant's three records, told apart by their keys, are
	// not
	if got := constTagged(toolDefV3(t), "manifest.schema.json/$defs/tool"); len(got) > 0 {
		t.Errorf("the manifest tells a variant's cases apart by a const: %q", got)
	}
	tagged := map[string]any{"oneOf": []any{
		map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"const": "a"}, "x": map[string]any{"type": "string"}}},
		map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"const": "b"}, "y": map[string]any{"type": "string"}}},
	}}
	if got := constTagged(map[string]any{"properties": map[string]any{"g": map[string]any{"type": "array", "items": tagged}}}, "plant"); len(got) != 1 {
		t.Errorf("a planted const-tagged oneOf gave %q, want it named", got)
	}
	// the same oneOf with a one-value enum for the tag: the generator reads that as a const, so it is one
	enumTagged := map[string]any{"oneOf": []any{
		map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"enum": []any{"a"}}}},
		map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"enum": []any{"b"}}}},
	}}
	if got := constTagged(enumTagged, "plant"); len(got) != 1 {
		t.Errorf("a planted oneOf tagged by a one-value enum gave %q, want it named", got)
	}
}

// TestEveryPluginContract3FieldHasAType: each field of either schema names its type,
// a reference to one, or its values; the one field open by design is a rule's
// value, which only the plugin reads (4.3). A reference taken out of a field,
// in any form of the grant or any answer of the wire, is red here.
func TestEveryPluginFieldHasAType(t *testing.T) {
	t.Parallel()
	open := []string{"wire.schema.json/$defs/value"}
	for name, doc := range pluginDocsV3(t) {
		if got := untyped(doc, name, open); len(got) > 0 {
			t.Errorf("%q", got)
		}
	}
	plant := map[string]any{"properties": map[string]any{"g": map[string]any{"oneOf": []any{map[string]any{"type": "object", "properties": map[string]any{"version_argv": map[string]any{"description": "its reference taken out"}}}}}}}
	if got := untyped(plant, "plant", nil); len(got) != 1 {
		t.Errorf("a field with its reference taken out gave %q, want it named", got)
	}
}

// toolDefV3 is the manifest's shape of a tool; a harness's branches by design.
func toolDefV3(t *testing.T) any {
	t.Helper()
	root, _ := pluginDocsV3(t)["manifest.schema.json"].(map[string]any)
	defs, _ := root["$defs"].(map[string]any)
	return defs["tool"]
}

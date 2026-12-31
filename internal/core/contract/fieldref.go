package contract

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// CommonFile is the schema of the shared definitions, which has no table of its own.
const CommonFile = "common.schema.json"

// FieldReference is the field reference: a table per schema of
// its fields, their types, the version each came in, its default and a
// derivation: its rule, "authored" or "nothing writes this yet", from
// derivationTables. all holds each schema parsed, by file name; nested objects are listed by their dotted name. It reads the schemas as
// written, so a $ref shows the name it points at. dir is where the schemas sit,
// named in the lead sentence; shown is Shown's answer, linked from each derived
// field.
func FieldReference(all map[string]*ordered.Map, dir string, shown map[string]string) string {
	var b strings.Builder
	major := fmt.Sprint(Current().Major)
	b.WriteString("# The contract's field reference, v" + major + "\n\nThe fields of contract " + major + ", written from the schemas under `" + dir + "` by `gragas-generate`. A field is derived, with its rule, or authored, or nothing writes it yet. The explorer's own list of the fields it reads, [fields.json](../explorer/contract/fields.json), is a worked example of a consumer. Edit the schemas and run `task gen`; a hand edit is lost. An entity that no document carries describes a word of the contract and is promised to nobody until a document carries it.\n")
	names := make([]string, 0, len(all))
	for n := range all {
		if n != CommonFile {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	holds, heldBy := relations(all)
	for _, n := range names {
		section := strings.TrimSuffix(path.Base(n), ".schema.json")
		b.WriteString("\n## " + section + "\n\n" + relationLine(holds[section], heldBy[section]) + fieldTable(section, all[n], shown))
	}
	return b.String()
}

// relations reads, from every $ref to an entity's schema, which entities each
// schema holds and which schemas hold it. Both lists are sorted.
func relations(all map[string]*ordered.Map) (holds, heldBy map[string][]string) {
	holds, heldBy = map[string][]string{}, map[string][]string{}
	for name, node := range all {
		from := strings.TrimSuffix(path.Base(name), ".schema.json")
		eachRef(node, func(ref string) {
			to, ok := strings.CutSuffix(ref, ".schema.json")
			if ok && strings.HasPrefix(to, "entity-") && !slices.Contains(holds[from], to) {
				holds[from] = append(holds[from], to)
				heldBy[to] = append(heldBy[to], from)
			}
		})
	}
	for _, lists := range []map[string][]string{holds, heldBy} {
		for _, l := range lists {
			slices.Sort(l)
		}
	}
	return holds, heldBy
}

// eachRef calls f with every $ref under v, at any depth.
func eachRef(v any, f func(string)) {
	switch v := v.(type) {
	case *ordered.Map:
		if ref := v.Str("$ref"); ref != "" {
			f(ref)
		}
		for _, k := range v.Keys() {
			child, _ := v.Get(k)
			eachRef(child, f)
		}
	case []any:
		for _, child := range v {
			eachRef(child, f)
		}
	}
}

// relationLine is the line over a section's table, "" when it has no relation.
func relationLine(holds, heldBy []string) string {
	links := func(names []string) string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = "[" + n + "](#" + n + ")"
		}
		return strings.Join(out, ", ")
	}
	var parts []string
	if len(holds) > 0 {
		parts = append(parts, "Holds: "+links(holds)+".")
	}
	if len(heldBy) > 0 {
		parts = append(parts, "Held by: "+links(heldBy)+".")
	}
	if parts == nil {
		return ""
	}
	return strings.Join(parts, " ") + "\n\n"
}

// FieldRow is one field of a schema as the field reference lists it.
type FieldRow struct {
	// Name is the dotted name of the field: a[].b for a field of an array's items.
	Name string
	// Type is the schema's type, the name a $ref points at, or enum.
	Type string
	// Since is the contract version the field came in, "" when the schema names none.
	Since string
	// Default is the JSON of the default, or "required" when there is none.
	Default string
}

const tableHead = "| Field | Type | Since | Default | Derivation |\n|---|---|---|---|---|\n"

func fieldTable(section string, node *ordered.Map, shown map[string]string) string {
	var b strings.Builder
	tables := derivationTables()
	b.WriteString(tableHead)
	for _, r := range Rows(node) {
		def := r.Default
		if def != "required" {
			def = "`" + def + "`"
		}
		kind := tables.of(section, r.Name)
		if file := shown[section+"/"+r.Name]; file != "" && tables.Rules[section+"/"+r.Name] != "" {
			kind += " ([shown](fixture/" + file + "))"
		}
		b.WriteString("| " + r.Name + " | " + r.Type + " | " + r.Since + " | " + def + " | " + kind + " |\n")
	}
	return b.String()
}

// Rows are the fields of one parsed schema, sorted by name at each level.
func Rows(node *ordered.Map) []FieldRow {
	var out []FieldRow
	collect(&out, node, "")
	return out
}

func collect(out *[]FieldRow, node *ordered.Map, prefix string) {
	props := node.Sub("properties")
	if props == nil {
		return
	}
	keys := slices.Clone(props.Keys())
	slices.Sort(keys)
	for _, k := range keys {
		p := notNull(props.Sub(k))
		typ := p.Str("type")
		if ref := p.Str("$ref"); ref != "" {
			typ = strings.TrimSuffix(strings.TrimPrefix(ref, "common.schema.json#/$defs/"), ".schema.json")
		}
		if _, ok := p.Get("enum"); ok {
			typ = "enum"
		}
		def := "required"
		if d, has := props.Sub(k).Get("default"); has {
			def = ordered.JSON(d, 0)
		}
		*out = append(*out, FieldRow{Name: prefix + k, Type: typ, Since: props.Sub(k).Str("x-introduced"), Default: def})
		if typ == "object" {
			collect(out, p, prefix+k+".")
		}
		if items := p.Sub("items"); items != nil && items.Sub("properties") != nil {
			collect(out, items, prefix+k+"[].")
		}
	}
}

// listedObject says value is an object whose members are rows of their own
// though it may be null: its member p says so with x-listed.
func listedObject(p, value *ordered.Map) bool {
	listed, _ := p.Get("x-listed")
	return listed == true && value.Str("type") == "object"
}

// notNull is the schema of a number, a list or a listed object that may be
// null, without the null, and any other member's as it is.
func notNull(p *ordered.Map) *ordered.Map {
	branches, _ := p.Get("anyOf")
	list, isList := branches.([]any)
	if !isList || len(list) != 2 {
		return p
	}
	value, isMap := list[0].(*ordered.Map)
	null, isNull := list[1].(*ordered.Map)
	if !isMap || !isNull || null.Str("type") != "null" || value.Str("type") != "integer" && value.Str("type") != "array" && !listedObject(p, value) {
		return p
	}
	return value
}

package contract

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// Shown says which fixture document shows each field, by section and dotted
// name: the first, by file name, that holds a value for it. A document is read
// by the schema its name says, and a $ref to an entity opens that entity's
// section.
func Shown(all map[string]*ordered.Map, fixture map[string][]byte) (map[string]string, error) {
	out := map[string]string{}
	files := make([]string, 0, len(fixture))
	for file := range fixture {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		base, ok := strings.CutSuffix(file, ".json")
		if !ok || strings.Contains(file, "/") {
			continue
		}
		if strings.HasPrefix(base, "report-") {
			base = "report"
		}
		section := "document-" + base
		schema := all[section+".schema.json"]
		if schema == nil {
			return nil, fmt.Errorf("fixture %s: no schema %s", file, section)
		}
		doc, err := ordered.ParseStrict(fixture[file])
		if err != nil {
			return nil, fmt.Errorf("fixture %s: %w", file, err)
		}
		(&shownWalk{all: all, out: out, file: file}).object(section, "", schema, doc)
	}
	return out, nil
}

type shownWalk struct {
	all  map[string]*ordered.Map
	out  map[string]string
	file string
}

func (w *shownWalk) object(section, prefix string, node *ordered.Map, value any) {
	v, ok := value.(*ordered.Map)
	props := node.Sub("properties")
	if !ok || props == nil {
		return
	}
	for _, k := range v.Keys() {
		p := props.Sub(k)
		child, _ := v.Get(k)
		if p == nil || isEmpty(child) {
			continue
		}
		if key := section + "/" + prefix + k; w.out[key] == "" {
			w.out[key] = w.file
		}
		w.value(section, prefix+k, p, child)
	}
}

func (w *shownWalk) value(section, name string, node *ordered.Map, value any) {
	if entity, ok := strings.CutSuffix(node.Str("$ref"), ".schema.json"); ok && w.all[entity+".schema.json"] != nil {
		w.object(entity, "", w.all[entity+".schema.json"], value)
		return
	}
	if list, ok := value.([]any); ok {
		if items := node.Sub("items"); items != nil {
			for _, item := range list {
				w.value(section, name+"[]", items, item)
			}
		}
		return
	}
	w.object(section, name+".", node, value)
}

// isEmpty says that a value shows nothing of its field.
func isEmpty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case *ordered.Map:
		return len(v.Keys()) == 0
	}
	return false
}

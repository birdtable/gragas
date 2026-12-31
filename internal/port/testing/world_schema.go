package porttest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"sync"

	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// historySchema is the one schema the fake checks as gragas does: a line of a
// history that only the real schema refuses fails a test and not a person.
const historySchema = "v3/history.schema.json"

// embeddedSchemas compiles the embedded schemas at its first call: a world
// keeps one, outside its lock.
func embeddedSchemas() func() port.Schema {
	return sync.OnceValue(func() port.Schema { return jsonschema.Embedded(assets.New(), "format/schema") })
}

// plant is a finding the Schema answers for one document.
type plant struct {
	name string
	doc  []byte
	out  []model.Problem
}

// SeedSchemas makes each name a schema that was compiled: a document checked
// against it is valid unless a Plant says otherwise, and one checked against
// the history's has the problems of the embedded file.
func (w *World) SeedSchemas(names ...string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, n := range names {
		w.schemas[n] = true
	}
}

// Plant makes Check of exactly doc against the schema name answer problems.
func (w *World) Plant(name string, doc []byte, problems ...model.Problem) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.plants = append(w.plants, plant{name: name, doc: slices.Clone(doc), out: slices.Clone(problems)})
}

type schemaPort struct{ w *World }

// Check holds the world's lock only for the world's own fields: the say of a
// refusal reads the names list through the same world, which takes it again.
func (x schemaPort) Check(name string, doc []byte, say func(string) string) ([]model.Problem, error) {
	out, answered, err := x.w.seededSchema(name, doc)
	if answered || err != nil || name != historySchema {
		return out, err
	}
	return x.w.history().Check(name, doc, say)
}

// seededSchema is what the world itself answers for doc, and whether it does:
// an unseeded schema and a planted document are answered.
func (w *World) seededSchema(name string, doc []byte) ([]model.Problem, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.schemas[name] {
		return []model.Problem{{Msg: fmt.Sprintf("the schema %q was not compiled", name)}}, true, nil
	}
	if !json.Valid(doc) {
		return nil, false, fmt.Errorf("the document is not JSON")
	}
	for _, p := range w.plants {
		if p.name == name && bytes.Equal(p.doc, doc) {
			out := slices.Clone(p.out)
			sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
			return out[:min(len(out), 10)], true, nil
		}
	}
	return nil, false, nil
}

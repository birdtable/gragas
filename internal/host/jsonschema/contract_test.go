package jsonschema_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

func TestTheSchemaAdapterPassesTheSchemaSuite(t *testing.T) {
	t.Parallel()
	contracttest.Schema(t, func(t *testing.T, c contracttest.SchemaCase) port.Schema {
		t.Helper()
		s, err := jsonschema.New([]model.File{{Path: c.Name, Data: []byte(c.Text)}})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return s
	})
}

func TestASchemaThatDoesNotCompileIsNoAdapter(t *testing.T) {
	t.Parallel()
	if !refusesAnUncompilableSchema(jsonschema.New) {
		t.Error("New took a schema that does not compile")
	}
	t.Run("an adapter that takes it is caught", func(t *testing.T) {
		t.Parallel()
		lenient := func([]model.File) (struct{}, error) { return struct{}{}, nil }
		if refusesAnUncompilableSchema(lenient) {
			t.Error("an adapter that takes any schema passed the guard")
		}
	})
}

// refusesAnUncompilableSchema is true when newFn answers a schema that does
// not compile with an error.
func refusesAnUncompilableSchema[S any](newFn func([]model.File) (S, error)) bool {
	_, err := newFn([]model.File{{Path: "bad.schema.json", Data: []byte(`{"type": 5}`)}})
	return err != nil
}

func TestACheckSaysTheLineOfTheProblem(t *testing.T) {
	t.Parallel()
	s, err := jsonschema.New([]model.File{{Path: "d.schema.json", Data: []byte(`{"type":"object","properties":{"a":{"type":"integer"}}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Check("d.schema.json", []byte("{\n\"a\": \"x\"\n}"), nil)
	if err != nil || len(got) != 1 || got[0].Line != 2 {
		t.Errorf("Check = %v, %v, want one problem on line 2", got, err)
	}
}

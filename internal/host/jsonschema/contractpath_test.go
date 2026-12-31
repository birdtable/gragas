package jsonschema_test

import (
	"encoding/json"
	"os"
	"path"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

// pathShapes is the schema of each of the two shapes a path field takes: a
// document that is one value of the shape.
func pathShapes(t *testing.T) *jsonschema.Schema {
	t.Helper()
	common, err := disk{t}.Read(path.Join(contractRoot, "v3/common.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := jsonschema.New([]model.File{
		{Path: "common.schema.json", Data: common},
		{Path: "path.schema.json", Data: []byte(`{"$ref": "common.schema.json#/$defs/path"}`)},
		{Path: "pathOrEmpty.schema.json", Data: []byte(`{"$ref": "common.schema.json#/$defs/pathOrEmpty"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A path field of a document refuses an absolute path, by a drive or a leading
// slash, and a ".." segment, and nothing more: a backslash is a legal byte of a
// name, and "a..b" and "..a" are names.
func TestAContractPathIsRelativeAndClimbsNowhere(t *testing.T) {
	t.Parallel()
	s := pathShapes(t)
	data, err := os.ReadFile("testdata/contract-paths.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct{ Taken, Refused []string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Taken) == 0 || len(cases.Refused) == 0 {
		t.Fatal("control: the cases hold none taken or none refused")
	}
	for _, shape := range []string{"path", "pathOrEmpty"} {
		check := func(p string) int {
			doc, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Check(shape+".schema.json", doc, nil)
			if err != nil {
				t.Fatal(err)
			}
			return len(got)
		}
		for _, p := range cases.Taken {
			if check(p) != 0 {
				t.Errorf("%s refuses %q, a path of the repository", shape, p)
			}
		}
		for _, p := range cases.Refused {
			if check(p) == 0 {
				t.Errorf("%s takes %q, which is absolute or climbs", shape, p)
			}
		}
		if empty := check("") == 0; empty != (shape == "pathOrEmpty") {
			t.Errorf("%s takes the empty string: %t", shape, empty)
		}
	}
}

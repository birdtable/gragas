package jsonschema_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestCheckParsedSaysWhatCheckSays: a document parsed strictly by the caller
// is held to its schema with the same problems, places and lines as its bytes.
func TestCheckParsedSaysWhatCheckSays(t *testing.T) {
	t.Parallel()
	s, err := jsonschema.New([]model.File{{Path: "s.json", Data: []byte(`{"type":"object","required":["a"],"additionalProperties":false,"properties":{"a":{"type":"integer"},"b":{"type":"string","maxLength":2}}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{
		"{\n  \"a\": 1\n}\n",
		"{\n  \"a\": \"1\",\n  \"b\": \"long\",\n  \"c\": null\n}\n",
		"{\n  \"b\": \"2026-12-22\"\n}\n",
	} {
		parsed, err := ordered.ParseStrict([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		for _, say := range []func(string) string{nil, strings.ToUpper} {
			want, err := s.Check("s.json", []byte(doc), say)
			if err != nil {
				t.Fatal(err)
			}
			if got := s.CheckParsed("s.json", parsed, say); !slices.Equal(got, want) {
				t.Errorf("%q: CheckParsed = %v, Check = %v", doc, got, want)
			}
		}
	}
}

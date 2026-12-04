package jsonschema_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/port"
)

// The pin's schema, read where it stands beside host/assets,
// which embeds it, and compiled through the same adapter as the format's.

// pinSchema is the pin's schema, by the name the Schema port knows it.
const pinSchema = "v1/pin.schema.json"

// cleanPinJSON is internal/core/project/testdata/pin/clean.yaml as JSON: the
// clean pin, which each row of TestPinSchema breaks in one key.
const cleanPinJSON = `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base", "go", "web"], "format": 1}`

func projectSchema(t *testing.T) port.Schema {
	t.Helper()
	s, err := jsonschema.FromAssets(disk{}, "project/schema")
	if err != nil {
		t.Fatalf("the project schemas do not compile: %v", err)
	}
	return s
}

func TestPinSchema(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, doc := range []string{
		cleanPinJSON,
		`{"rulebook": "fixture-base", "source": ".", "parts": ["base"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": "books/main", "parts": ["base"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": ".hidden/...x", "parts": ["base"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 2}`,
		`{"rulebook": "rulebook", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "rulebook", "source": "ssh://git@example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0-rc.1", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "rulebook", "source": "/mirrors/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 3, "kinds": ["service"]}`,
		`{"rulebook": "rulebook", "source": "https://example.com/r.git", "parts": ["base"], "format": 3, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "kinds": ["service", "library"], "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"}`,
	} {
		if probs, err := s.Check(pinSchema, []byte(doc)); err != nil || len(probs) != 0 {
			t.Errorf("the pin schema refuses %s: %v, %v", doc, probs, err)
		}
	}
	for name, doc := range map[string]string{
		"rulebook missing":      `{"source": "rulebook", "parts": ["base"], "format": 1}`,
		"rulebook empty":        `{"rulebook": " ", "source": "rulebook", "parts": ["base"], "format": 1}`,
		"rulebook a number":     `{"rulebook": 3, "source": "rulebook", "parts": ["base"], "format": 1}`,
		"source missing":        `{"rulebook": "fixture-base", "parts": ["base"], "format": 1}`,
		"source empty":          `{"rulebook": "fixture-base", "source": "", "parts": ["base"], "format": 1}`,
		"source leaves":         `{"rulebook": "fixture-base", "source": "../rulebook", "parts": ["base"], "format": 1}`,
		"source leaves below":   `{"rulebook": "fixture-base", "source": "books/..", "parts": ["base"], "format": 1}`,
		"source absolute":       `{"rulebook": "fixture-base", "source": "/books/rulebook", "parts": ["base"], "format": 1}`,
		"source a git host":     `{"rulebook": "fixture-base", "source": "https://example.com/r.git", "parts": ["base"], "format": 1}`,
		"source unclean":        `{"rulebook": "fixture-base", "source": "./rulebook", "parts": ["base"], "format": 1}`,
		"source a slash last":   `{"rulebook": "fixture-base", "source": "rulebook/", "parts": ["base"], "format": 1}`,
		"parts missing":         `{"rulebook": "fixture-base", "source": "rulebook", "format": 1}`,
		"parts empty":           `{"rulebook": "fixture-base", "source": "rulebook", "parts": [], "format": 1}`,
		"a part empty":          `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base", ""], "format": 1}`,
		"parts a string":        `{"rulebook": "fixture-base", "source": "rulebook", "parts": "base", "format": 1}`,
		"format missing":        `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"]}`,
		"format newer":          `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 4}`,
		"format zero":           `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 0}`,
		"format a string":       `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": "1"}`,
		"a key it lacks":        `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 2, "kinds": ["service"]}`,
		"kinds in format 2":     `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 2, "kinds": []}`,
		"a kind twice":          `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 3, "kinds": ["service", "service"]}`,
		"a key with no version": `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 3, "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"}`,
		"a key cut short":       `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 3, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ"}`,
		"a key of stray bits":   `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 3, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wB"}`,
		"a release in format 1": `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"version with no hash":  `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0"}`,
		"hash with no version":  `{"rulebook": "r", "source": "rulebook", "parts": ["base"], "format": 2, "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"version with a v":      `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "v1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"version cut short":     `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash upper case":       `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`,
		"a release of a folder": `{"rulebook": "r", "source": "rulebook", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash of 63 digits":     `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash of 65 digits":     `{"rulebook": "r", "source": "https://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:00000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/r.git?private_token=x": `{"rulebook": "r", "source": "https://example.com/r.git?private_token=x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/r.git#x":               `{"rulebook": "r", "source": "https://example.com/r.git#x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/x%40y/r.git":           `{"rulebook": "r", "source": "https://example.com/x%40y/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git@example.com/r.git?x":             `{"rulebook": "r", "source": "ssh://git@example.com/r.git?x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com?private_token=x":       `{"rulebook": "r", "source": "https://example.com?private_token=x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com#x":                     `{"rulebook": "r", "source": "https://example.com#x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://exa%6Dple.com/r.git":               `{"rulebook": "r", "source": "https://exa%6Dple.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git@example.com?x":                   `{"rulebook": "r", "source": "ssh://git@example.com?x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ../rulebook":                               `{"rulebook": "r", "source": "../rulebook", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from rulebook/":                                 `{"rulebook": "r", "source": "rulebook/", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from a//b":                                      `{"rulebook": "r", "source": "a//b", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from http://example.com/r.git":                  `{"rulebook": "r", "source": "http://example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from file:///mirrors/r.git":                     `{"rulebook": "r", "source": "file:///mirrors/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ext::sh -c x":                              `{"rulebook": "r", "source": "ext::sh -c x", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from example.com:r.git":                         `{"rulebook": "r", "source": "example.com:r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://u:secret@example.com/r.git":        `{"rulebook": "r", "source": "https://u:secret@example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://u@example.com/r.git":               `{"rulebook": "r", "source": "https://u@example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git:secret@example.com/r.git":        `{"rulebook": "r", "source": "ssh://git:secret@example.com/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from /mirrors/../etc/r.git":                     `{"rulebook": "r", "source": "/mirrors/../etc/r.git", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from /mirrors/r.git/":                           `{"rulebook": "r", "source": "/mirrors/r.git/", "parts": ["base"], "format": 2, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
	} {
		if probs, err := s.Check(pinSchema, []byte(doc)); err != nil || len(probs) == 0 {
			t.Errorf("the pin schema accepts a pin with its %s: %s (%v)", name, doc, err)
		}
	}
}

func TestPinSchemaRefusesAnEmptyDocument(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, doc := range []string{`{}`, `null`, `[]`} {
		if probs, err := s.Check(pinSchema, []byte(doc)); err != nil || len(probs) == 0 {
			t.Errorf("the pin schema accepts %s: %v", doc, err)
		}
	}
}

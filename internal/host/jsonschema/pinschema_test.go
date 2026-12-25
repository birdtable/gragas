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
const cleanPinJSON = `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "part:go", "part:web"], "format": 1}`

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
		`{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "language:go"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": ".", "tags": ["part:base"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": "books/main", "tags": ["part:base"], "format": 1}`,
		`{"rulebook": "fixture-base", "source": ".hidden/...x", "tags": ["part:base"], "format": 1}`,
		`{"rulebook": "rulebook", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "rulebook", "source": "ssh://git@example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0-rc.1", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "rulebook", "source": "/mirrors/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		`{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 1, "tags": ["part:base", "kind:service"]}`,
		`{"rulebook": "rulebook", "source": "https://example.com/r.git", "tags": ["part:base", "kind:service", "kind:library"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"}`,
		`{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": ["@oak", "birch.2"]}`,
	} {
		if probs, err := s.Check(pinSchema, []byte(doc), nil); err != nil || len(probs) != 0 {
			t.Errorf("the pin schema refuses %s: %v, %v", doc, probs, err)
		}
	}
	for name, doc := range map[string]string{
		"rulebook missing":        `{"source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"rulebook empty":          `{"rulebook": " ", "source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"rulebook an address":     `{"rulebook": "https://someone:made-up@host.example/r", "source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"rulebook a wide space":   `{"rulebook": "\u00a0", "source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"tag a wide space":        `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:\u00a0"], "format": 1}`,
		"rulebook a number":       `{"rulebook": 3, "source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"source missing":          `{"rulebook": "fixture-base", "tags": ["part:base"], "format": 1}`,
		"source empty":            `{"rulebook": "fixture-base", "source": "", "tags": ["part:base"], "format": 1}`,
		"source leaves":           `{"rulebook": "fixture-base", "source": "../rulebook", "tags": ["part:base"], "format": 1}`,
		"source leaves below":     `{"rulebook": "fixture-base", "source": "books/..", "tags": ["part:base"], "format": 1}`,
		"source absolute":         `{"rulebook": "fixture-base", "source": "/books/rulebook", "tags": ["part:base"], "format": 1}`,
		"source a git host":       `{"rulebook": "fixture-base", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1}`,
		"source unclean":          `{"rulebook": "fixture-base", "source": "./rulebook", "tags": ["part:base"], "format": 1}`,
		"source a slash last":     `{"rulebook": "fixture-base", "source": "rulebook/", "tags": ["part:base"], "format": 1}`,
		"parts missing":           `{"rulebook": "fixture-base", "source": "rulebook", "format": 1}`,
		"tags empty":              `{"rulebook": "fixture-base", "source": "rulebook", "tags": [], "format": 1}`,
		"a tag of no name":        `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "part:"], "format": 1}`,
		"a tag of no dimension":   `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "go"], "format": 1}`,
		"a dimension of a space":  `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", " :go"], "format": 1}`,
		"a tag of an empty value": `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "language:"], "format": 1}`,
		"no part tag":             `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["kind:cli"], "format": 1}`,
		"tags a string":           `{"rulebook": "fixture-base", "source": "rulebook", "tags": "part:base", "format": 1}`,
		"parts, the old form":     `{"rulebook": "fixture-base", "source": "rulebook", "parts": ["base"], "format": 1}`,
		"format missing":          `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"]}`,
		"format newer":            `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 2}`,
		"format of YAML":          `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 3}`,
		"format zero":             `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 0}`,
		"format a string":         `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": "1"}`,
		"a tag twice":             `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base", "part:base"], "format": 1}`,
		"publishers alone":        `{"rulebook": "r", "source": "rulebook", "tags": ["part:base"], "format": 1, "publishers": ["@oak"]}`,
		"publishers a string":     `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": "@oak"}`,
		"publishers empty":        `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": []}`,
		"a publisher twice":       `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": ["@oak", "@oak"]}`,
		"a publisher in caps":     `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": ["Oak"]}`,
		"a publisher too long":    `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "publishers": ["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`,
		"a key with no version":   `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 1, "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"}`,
		"a key cut short":         `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ"}`,
		"a key of stray bits":     `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wB"}`,
		"version with no hash":    `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0"}`,
		"hash with no version":    `{"rulebook": "r", "source": "rulebook", "tags": ["part:base"], "format": 1, "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"version with a v":        `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "v1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"version cut short":       `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash upper case":         `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}`,
		"a release of a folder":   `{"rulebook": "r", "source": "rulebook", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash of 63 digits":       `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:000000000000000000000000000000000000000000000000000000000000000"}`,
		"hash of 65 digits":       `{"rulebook": "r", "source": "https://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:00000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/r.git?private_token=x": `{"rulebook": "r", "source": "https://example.com/r.git?private_token=x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/r.git#x":               `{"rulebook": "r", "source": "https://example.com/r.git#x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com/x%40y/r.git":           `{"rulebook": "r", "source": "https://example.com/x%40y/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git@example.com/r.git?x":             `{"rulebook": "r", "source": "ssh://git@example.com/r.git?x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com?private_token=x":       `{"rulebook": "r", "source": "https://example.com?private_token=x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://example.com#x":                     `{"rulebook": "r", "source": "https://example.com#x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://exa%6Dple.com/r.git":               `{"rulebook": "r", "source": "https://exa%6Dple.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git@example.com?x":                   `{"rulebook": "r", "source": "ssh://git@example.com?x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ../rulebook":                               `{"rulebook": "r", "source": "../rulebook", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from rulebook/":                                 `{"rulebook": "r", "source": "rulebook/", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from a//b":                                      `{"rulebook": "r", "source": "a//b", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from http://example.com/r.git":                  `{"rulebook": "r", "source": "http://example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from file:///mirrors/r.git":                     `{"rulebook": "r", "source": "file:///mirrors/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ext::sh -c x":                              `{"rulebook": "r", "source": "ext::sh -c x", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from example.com:r.git":                         `{"rulebook": "r", "source": "example.com:r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://u:secret@example.com/r.git":        `{"rulebook": "r", "source": "https://u:secret@example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from https://u@example.com/r.git":               `{"rulebook": "r", "source": "https://u@example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from ssh://git:secret@example.com/r.git":        `{"rulebook": "r", "source": "ssh://git:secret@example.com/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from /mirrors/../etc/r.git":                     `{"rulebook": "r", "source": "/mirrors/../etc/r.git", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
		"a release from /mirrors/r.git/":                           `{"rulebook": "r", "source": "/mirrors/r.git/", "tags": ["part:base"], "format": 1, "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}`,
	} {
		if probs, err := s.Check(pinSchema, []byte(doc), nil); err != nil || len(probs) == 0 {
			t.Errorf("the pin schema accepts a pin with its %s: %s (%v)", name, doc, err)
		}
	}
}

func TestPinSchemaRefusesAnEmptyDocument(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, doc := range []string{`{}`, `null`, `[]`} {
		if probs, err := s.Check(pinSchema, []byte(doc), nil); err != nil || len(probs) == 0 {
			t.Errorf("the pin schema accepts %s: %v", doc, err)
		}
	}
}

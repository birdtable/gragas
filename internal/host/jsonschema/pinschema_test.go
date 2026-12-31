package jsonschema_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/port"
)

// The pin's schema, read where it stands beside host/assets,
// which embeds it, and compiled through the same adapter as the format's.

// pinSchema is the pin's schema, by the name the Schema port knows it.
const pinSchema = "v1/pin.schema.json"

// cleanPinJSON is internal/core/project/testdata/pin/clean.json: the
// clean pin, which each row of TestPinSchema breaks in one member.
const cleanPinJSON = `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "part:go", "part:web"], "format": 1}`

func projectSchema(t *testing.T) port.Schema {
	t.Helper()
	s, err := jsonschema.FromAssets(disk{t}, "project/schema")
	if err != nil {
		t.Fatalf("the project schemas do not compile: %v", err)
	}
	return s
}

// withSkip is the clean pin with one line of skip.
func withSkip(line string) string {
	return strings.TrimSuffix(cleanPinJSON, "}") + `, "skip": [` + line + "]}"
}

// withChange is the clean pin with lines of change.
func withChange(lines string) string {
	return strings.TrimSuffix(cleanPinJSON, "}") + `, "change": [` + lines + "]}"
}

// withLevel is the clean pin with lines of level.
func withLevel(lines string) string {
	return strings.TrimSuffix(cleanPinJSON, "}") + `, "level": [` + lines + "]}"
}

// withSame is the clean pin with pairs of same.
func withSame(pairs string) string {
	return strings.TrimSuffix(cleanPinJSON, "}") + `, "same": [` + pairs + "]}"
}

func TestPinSchema(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	for _, doc := range []string{
		cleanPinJSON,
		`{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "language:go"], "format": 1}`,
		`{"rulebooks": [{"name": "fixture-base", "source": "."}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "a", "source": "a"}, {"name": "b", "source": "b"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "fixture-base", "source": "books/main"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "fixture-base", "source": ".hidden/...x"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "rulebook", "source": "https://example.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "rulebook", "source": "ssh://git@example.com/r.git", "version": "1.0.0-rc.1"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "rulebook", "source": "/mirrors/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		`{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"], "format": 1, "tags": ["part:base", "kind:service"]}`,
		`{"rulebooks": [{"name": "rulebook", "source": "https://example.com/r.git", "version": "1.0.0"}], "tags": ["part:base", "kind:service", "kind:library"], "format": 1}`,
		`{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": ["@oak", "birch.2"]}], "tags": ["part:base"], "format": 1}`,
		withSkip(`{"rule": "go.errors.1", "in": ["internal/legacy", ".hidden", "...x", "app/[id]", "a b"], "reason": "r", "until": "2027-06-30", "owner": "o", "approved_by": "a", "review_by": "2027-01-01"}`),
		withSkip(`{"tag": "part:supply", "reason": "r"}`),
		withSkip(`{"tag": "kind:cli", "in": ["tools"], "reason": "r", "until": "2027-06-30", "owner": "o"}`),
		withSkip(`{"subject": "style", "reason": "r"}`),
		`{"rulebooks": [{"name": "r", "source": "rulebook", "take": [{"subject": "security"}, {"rule": "go.errors.1", "in": ["cmd"]}]}], "tags": ["part:base"], "format": 1}`,
		withLevel(`{"for": "all", "is": "report"}, {"for": "new", "is": "warn"}, {"for": "rule:go.errors.1", "is": "error", "in": ["cmd"], "until": "2027-06-30", "reason": "r"}`),
		withLevel(`{"for": "subject:security", "is": "warn"}`),
		withSame(`{"old": "acme.errors.1", "new": "go.errors.1"}`),
		withChange(`{"rule": "go.size.1", "value": 400, "reason": "r"}, {"rule": "go.size.2", "tool": "t", "key": "k", "value": {"max": 1}, "in": ["cmd"], "reason": "r", "owner": "o", "approved_by": "a", "review_by": "2027-01-01"}`),
		withChange(`{"rule": "go.size.1", "sentence": "Keep it.", "reason_text": "Why.", "examples": {"good": "docs/good.go", "bad": "docs/bad.go"}, "was_words": {"sentence": "Was."}, "reason": "r"}`),
	} {
		if probs, err := s.Check(pinSchema, []byte(doc), nil); err != nil || len(probs) != 0 {
			t.Errorf("the pin schema refuses %s: %v, %v", doc, probs, err)
		}
	}
	for name, doc := range map[string]string{
		"change empty":            withChange(``),
		"change with no reason":   withChange(`{"rule": "go.size.1", "value": 1}`),
		"change with no value":    withChange(`{"rule": "go.size.1", "reason": "r"}`),
		"change to null":          withChange(`{"rule": "go.size.1", "value": null, "reason": "r"}`),
		"change with until":       withChange(`{"rule": "go.size.1", "value": 1, "reason": "r", "until": "2027-01-01"}`),
		"change a tool, no key":   withChange(`{"rule": "go.size.1", "value": 1, "reason": "r", "tool": "t"}`),
		"change a key, no tool":   withChange(`{"rule": "go.size.1", "value": 1, "reason": "r", "key": "k"}`),
		"change of words with in": withChange(`{"rule": "go.size.1", "sentence": "Keep it.", "in": ["cmd"], "reason": "r"}`),
		"change a was, no value":  withChange(`{"rule": "go.size.1", "sentence": "Keep it.", "was": 1, "reason": "r"}`),
		"change one example":      withChange(`{"rule": "go.size.1", "examples": {"good": "a.go"}, "reason": "r"}`),
		"change example leaves":   withChange(`{"rule": "go.size.1", "examples": {"good": "../a.go", "bad": "b.go"}, "reason": "r"}`),
		"same empty":              withSame(``),
		"same with no new":        withSame(`{"old": "a.b.1"}`),
		"same with a reason":      withSame(`{"old": "a.b.1", "new": "a.b.2", "reason": "r"}`),
		"level empty":             withLevel(``),
		"level with no is":        withLevel(`{"for": "all"}`),
		"level a word of none":    withLevel(`{"for": "all", "is": "off"}`),
		"level for of none":       withLevel(`{"for": "tag:go", "is": "warn"}`),
		"level for of no name":    withLevel(`{"for": "rule: ", "is": "warn"}`),
		"level an unknown member": withLevel(`{"for": "all", "is": "warn", "who": "o"}`),
		"entry members on top":    `{"rulebook": "fixture-base", "source": "rulebook", "tags": ["part:base"], "format": 1}`,
		"rulebooks missing":       `{"tags": ["part:base"], "format": 1}`,
		"rulebooks empty":         `{"rulebooks": [], "tags": ["part:base"], "format": 1}`,
		"rulebook missing":        `{"rulebooks": [{"source": "rulebook"}], "tags": ["part:base"], "format": 1}`,
		"rulebook empty":          `{"rulebooks": [{"name": " ", "source": "rulebook"}], "tags": ["part:base"], "format": 1}`,
		"rulebook an address":     `{"rulebooks": [{"name": "https://someone:made-up@host.example/r", "source": "rulebook"}], "tags": ["part:base"], "format": 1}`,
		"rulebook a wide space":   `{"rulebooks": [{"name": "\u00a0", "source": "rulebook"}], "tags": ["part:base"], "format": 1}`,
		"tag a wide space":        `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:\u00a0"], "format": 1}`,
		"rulebook a number":       `{"rulebooks": [{"name": 3, "source": "rulebook"}], "tags": ["part:base"], "format": 1}`,
		"source missing":          `{"rulebooks": [{"name": "fixture-base"}], "tags": ["part:base"], "format": 1}`,
		"source empty":            `{"rulebooks": [{"name": "fixture-base", "source": ""}], "tags": ["part:base"], "format": 1}`,
		"source leaves":           `{"rulebooks": [{"name": "fixture-base", "source": "../rulebook"}], "tags": ["part:base"], "format": 1}`,
		"source leaves below":     `{"rulebooks": [{"name": "fixture-base", "source": "books/.."}], "tags": ["part:base"], "format": 1}`,
		"source absolute":         `{"rulebooks": [{"name": "fixture-base", "source": "/books/rulebook"}], "tags": ["part:base"], "format": 1}`,
		"source a git host":       `{"rulebooks": [{"name": "fixture-base", "source": "https://example.com/r.git"}], "tags": ["part:base"], "format": 1}`,
		"source unclean":          `{"rulebooks": [{"name": "fixture-base", "source": "./rulebook"}], "tags": ["part:base"], "format": 1}`,
		"source a slash last":     `{"rulebooks": [{"name": "fixture-base", "source": "rulebook/"}], "tags": ["part:base"], "format": 1}`,
		"parts missing":           `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "format": 1}`,
		"tags empty":              `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": [], "format": 1}`,
		"a tag of no name":        `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "part:"], "format": 1}`,
		"a tag of no dimension":   `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "go"], "format": 1}`,
		"a dimension of a space":  `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", " :go"], "format": 1}`,
		"a tag of an empty value": `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "language:"], "format": 1}`,
		"no part tag":             `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["kind:cli"], "format": 1}`,
		"tags a string":           `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": "part:base", "format": 1}`,
		"parts for tags":          `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "parts": ["base"], "format": 1}`,
		"a skip of no rule":       withSkip(`{"reason": "r"}`),
		"a skip with no reason":   withSkip(`{"rule": "go.errors.1"}`),
		"a skip of both":          withSkip(`{"rule": "a.b.1", "tag": "part:base", "reason": "r"}`),
		"a skip of two names":     withSkip(`{"rule": "a.b.1", "subject": "style", "reason": "r"}`),
		"an empty take":           `{"rulebooks": [{"name": "r", "source": "rulebook", "take": []}], "tags": ["part:base"], "format": 1}`,
		"a take of both":          `{"rulebooks": [{"name": "r", "source": "rulebook", "take": [{"rule": "a.b.1", "subject": "style"}]}], "tags": ["part:base"], "format": 1}`,
		"a take with a reason":    `{"rulebooks": [{"name": "r", "source": "rulebook", "take": [{"subject": "style", "reason": "r"}]}], "tags": ["part:base"], "format": 1}`,
		"a tag with no reason":    withSkip(`{"tag": "part:base"}`),
		"a skip's tag, no name":   withSkip(`{"tag": "part:", "reason": "r"}`),
		"a skip of another key":   withSkip(`{"rule": "a.b.1", "kind": "x"}`),
		"an until with no owner":  withSkip(`{"rule": "a.b.1", "until": "2027-06-30", "reason": "r"}`),
		"an until that is no day": withSkip(`{"rule": "a.b.1", "until": "soon", "reason": "r", "owner": "o"}`),
		"an empty in":             withSkip(`{"rule": "a.b.1", "in": []}`),
		"an in of the root":       withSkip(`{"rule": "a.b.1", "in": ["."]}`),
		"an in that leaves":       withSkip(`{"rule": "a.b.1", "in": ["a/../b"]}`),
		"an in of a pattern":      withSkip(`{"rule": "a.b.1", "in": ["src/**"]}`),
		"an in of a backslash":    withSkip(`{"rule": "a.b.1", "in": ["a\\b"]}`),
		"an in after a space":     withSkip(`{"rule": "a.b.1", "in": [" gen"]}`),
		"an in before a space":    withSkip(`{"rule": "a.b.1", "in": ["gen "]}`),
		"format missing":          `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"]}`,
		"format newer":            `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"], "format": 2}`,
		"format of YAML":          `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"], "format": 3}`,
		"format zero":             `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"], "format": 0}`,
		"format a string":         `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base"], "format": "1"}`,
		"a tag twice":             `{"rulebooks": [{"name": "fixture-base", "source": "rulebook"}], "tags": ["part:base", "part:base"], "format": 1}`,
		"publishers alone":        `{"rulebooks": [{"name": "r", "source": "rulebook", "publishers": ["@oak"]}], "tags": ["part:base"], "format": 1}`,
		"publishers a string":     `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": "@oak"}], "tags": ["part:base"], "format": 1}`,
		"publishers empty":        `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": []}], "tags": ["part:base"], "format": 1}`,
		"a publisher twice":       `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": ["@oak", "@oak"]}], "tags": ["part:base"], "format": 1}`,
		"a publisher in caps":     `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": ["Oak"]}], "tags": ["part:base"], "format": 1}`,
		"a publisher too long":    `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "publishers": ["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}], "tags": ["part:base"], "format": 1}`,
		"a key":                   `{"rulebooks": [{"name": "fixture-base", "source": "rulebook", "key": "SHA256:IO3hwopf6CEo8MIkiWWZ/yfXqJ/prEGFU6WEg0el+wA"}], "tags": ["part:base"], "format": 1}`,
		"a content hash":          `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0.0", "content_hash": "t2:0000000000000000000000000000000000000000000000000000000000000000"}], "tags": ["part:base"], "format": 1}`,
		"version with a v":        `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "v1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"version cut short":       `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git", "version": "1.0"}], "tags": ["part:base"], "format": 1}`,
		"a release of a folder":   `{"rulebooks": [{"name": "r", "source": "rulebook", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://example.com/r.git?private_token=x": `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git?private_token=x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://example.com/r.git#x":               `{"rulebooks": [{"name": "r", "source": "https://example.com/r.git#x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://example.com/x%40y/r.git":           `{"rulebooks": [{"name": "r", "source": "https://example.com/x%40y/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from ssh://git@example.com/r.git?x":             `{"rulebooks": [{"name": "r", "source": "ssh://git@example.com/r.git?x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://example.com?private_token=x":       `{"rulebooks": [{"name": "r", "source": "https://example.com?private_token=x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://example.com#x":                     `{"rulebooks": [{"name": "r", "source": "https://example.com#x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://exa%6Dple.com/r.git":               `{"rulebooks": [{"name": "r", "source": "https://exa%6Dple.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from ssh://git@example.com?x":                   `{"rulebooks": [{"name": "r", "source": "ssh://git@example.com?x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from ../rulebook":                               `{"rulebooks": [{"name": "r", "source": "../rulebook", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from rulebook/":                                 `{"rulebooks": [{"name": "r", "source": "rulebook/", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from a//b":                                      `{"rulebooks": [{"name": "r", "source": "a//b", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from http://example.com/r.git":                  `{"rulebooks": [{"name": "r", "source": "http://example.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from file:///mirrors/r.git":                     `{"rulebooks": [{"name": "r", "source": "file:///mirrors/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from ext::sh -c x":                              `{"rulebooks": [{"name": "r", "source": "ext::sh -c x", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from example.com:r.git":                         `{"rulebooks": [{"name": "r", "source": "example.com:r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://u:secret@example.com/r.git":        `{"rulebooks": [{"name": "r", "source": "https://u:secret@example.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from https://u@example.com/r.git":               `{"rulebooks": [{"name": "r", "source": "https://u@example.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from ssh://git:secret@example.com/r.git":        `{"rulebooks": [{"name": "r", "source": "ssh://git:secret@example.com/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from /mirrors/../etc/r.git":                     `{"rulebooks": [{"name": "r", "source": "/mirrors/../etc/r.git", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
		"a release from /mirrors/r.git/":                           `{"rulebooks": [{"name": "r", "source": "/mirrors/r.git/", "version": "1.0.0"}], "tags": ["part:base"], "format": 1}`,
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

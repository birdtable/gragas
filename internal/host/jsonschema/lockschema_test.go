package jsonschema_test

import (
	"strings"
	"testing"
)

// lockSchema is the project lock's schema, by the name the Schema port knows it.
const lockSchema = "v1/lock.schema.json"

// TestLockSchemaOfFormTwo: the lock's schema takes and refuses the documents
// of form 2 that the lock's reader does (lock_test.go of internal/core/project),
// as far as a schema can say it.
// Risk: an editor or a checker taking a lock that gragas refuses.
func TestLockSchemaOfFormTwo(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	one := `{"commit":"","files":[],"fingerprint":"t2:` + strings.Repeat("0", 64) + `","format":1,"plugins":[{"digest":"` + digest("b") +
		`","name":"docs","version":"1.0.0"}],"release":"demo","tools":[],"version":"1.4.0"}`
	entry := func(p, c string) string { return `{"digest":"` + digest(c) + `","path":"` + p + `","plugin":"docs"}` }
	two := strings.Replace(one, `"format":1`, `"format":2`, 1)
	two = strings.TrimSuffix(two, "}") + `,"written":[` + entry(".claude/rules/a.md", "a") + "," + entry("AGENTS.md", "c") + "]}"
	change := func(doc, old, new string) string { return strings.Replace(doc, old, new, 1) }
	for name, c := range map[string]struct {
		doc   string
		taken bool
	}{
		"form 1":             {one, true},
		"form 2":             {two, true},
		"a list in form 1":   {change(two, `"format":2`, `"format":1`), false},
		"an empty list in 1": {change(one, `"version":"1.4.0"`, `"version":"1.4.0","written":[]`), false},
		"form 2 with none":   {change(one, `"format":1`, `"format":2`), false},
		"form 2, list empty": {change(change(one, `"format":1`, `"format":2`), `"version":"1.4.0"`, `"version":"1.4.0","written":[]`), false},
		"an escaping path":   {change(two, ".claude/rules/a.md", "../a.md"), false},
		"a short digest":     {change(two, digest("c"), "sha256:ab"), false},
		// these the schema cannot say, so the reader alone refuses them
		"reader's alone: a plugin the lock does not name": {change(two, `"plugin":"docs"`, `"plugin":"other"`), true},
		"reader's alone: two cases of one path":           {change(two, "AGENTS.md", ".claude/rules/A.md"), true},
		"reader's alone: entries out of byte order":       {change(two, "AGENTS.md", ".a.md"), true},
		"reader's alone: a path of gragas's own":          {change(two, "AGENTS.md", ".gragas/pin.json"), true},
	} {
		probs, err := s.Check(lockSchema, []byte(c.doc), nil)
		if err != nil || (len(probs) == 0) != c.taken {
			t.Errorf("%s: taken %t, want %t (%v, %v): %s", name, len(probs) == 0, c.taken, probs, err, c.doc)
		}
	}
}

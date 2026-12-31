package jsonschema_test

import (
	"strings"
	"testing"
)

// lockSchema is the project lock's schema, by the name the Schema port knows it.
const lockSchema = "v1/lock.schema.json"

// TestLockSchemaTakesWhatTheReaderDoes: the lock's schema takes and refuses the
// documents that the lock's reader does (lock_test.go of internal/core/project),
// as far as a schema can say it.
// Risk: an editor or a checker taking a lock that gragas refuses.
func TestLockSchemaTakesWhatTheReaderDoes(t *testing.T) {
	t.Parallel()
	s := projectSchema(t)
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	one := `{"format":5,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"rulebooks":[{"commit":"","files":[],"fingerprint":"t2:` + strings.Repeat("0", 64) + `","package":"","plugins":[{"digest":"` + digest("b") +
		`","name":"docs","version":"1.0.0"}],"release":"demo","version":"1.4.0"}],"tools":[],"written":[]}`
	from, to := strings.Index(one, `{"commit"`), strings.Index(one, `],"tools"`)
	emptied, doubled := one[:from]+one[to:], one[:to]+","+one[from:to]+one[to:]
	entry := func(p, c string) string { return `{"digest":"` + digest(c) + `","path":"` + p + `","plugin":"docs"}` }
	change := func(doc, old, new string) string { return strings.Replace(doc, old, new, 1) }
	two := change(one, `"written":[]`, `"written":[`+entry(".claude/rules/a.md", "a")+","+entry("AGENTS.md", "c")+"]")
	at := func(place string) string { return change(one, `"package":""`, `"package":"`+place+`"`) }
	waits := func(row string) string { return change(one, `"written":[]`, `"waits":[`+row+`],"written":[]`) }
	row := `{"key":"max","rule":"go/a","since":"2026-12-30","target":"rule","tool":"lint","waiting":{"severity":"error","value":[]}}`
	for name, c := range map[string]struct {
		doc   string
		taken bool
	}{
		"none written":       {one, true},
		"a rule that waits":  {waits(row), true},
		"an empty waits":     {waits(""), false},
		"a wait with no day": {waits(change(row, `"since":"2026-12-30",`, "")), false},
		"an unknown level":   {waits(change(row, `"error"`, `"loud"`)), false},
		"two written":        {two, true},
		"no list":            {change(one, `,"written":[]`, ""), false},
		"a lower form":       {change(one, `"format":5`, `"format":4`), false},
		"a higher form":      {change(one, `"format":5`, `"format":6`), false},
		"no release":         {emptied, false},
		"two releases":       {doubled, false},
		"a row half filled":  {change(one, `"version":""}`, `"version":"0.8.0"}`), false},
		"no package member":  {change(one, `"package":"",`, ""), false},
		"a package":          {at("node_modules/@house/rules"), true},
		"a name like git's":  {at("vendor/.github"), true},
		"a package above":    {at("a/../../x"), false},
		"from the root":      {at("/x"), false},
		"the project":        {at("."), false},
		"an empty step":      {at("a//b"), false},
		"a slash at the end": {at("a/"), false},
		"a backslash":        {at(`a b\\c`), false},
		"a control":          {at(`a b\u001b`), false},
		"a later control":    {at(`a b\u0085`), false},
		"of git":             {at("a/.GIT./b"), false},
		"of gragas":          {at(".Gragas"), false},
		"a drive":            {at("ab:/x"), false},
		"a second stream":    {at("a/b:c"), false},
		"up and a space":     {at("a/.. /x"), false},
		"up and a dot":       {at("a/.../x"), false},
		"a dot at the end":   {at("a/x."), false},
		"a step and a space": {at("a /x"), false},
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

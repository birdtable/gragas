package jsonschema_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
)

const saidSchema = `{"type": "object", "additionalProperties": false, "properties": {
	"tool": {"type": "string", "pattern": "^ok?$"},
	"list": {"type": "string"},
	"held": {"type": "object", "additionalProperties": {"type": "integer"}},
	"twice": {"type": "array", "uniqueItems": true}}}`

var listed = regexp.MustCompile(`\bzorbquux\b`)

// hides is a say as a caller gives one: a word holding a login is not shown,
// and a listed name is masked where it stands as a word.
func hides(s string) string {
	if strings.Contains(s, "zq@") {
		return "[login]"
	}
	return listed.ReplaceAllString(s, "[name]")
}

// TestAProblemSaysTheDocumentsWordsAsTheCallerSaysThem: a problem's words of
// the document are given to say as they were read, before any is escaped or
// cut. Risk: a password or a listed name is printed in part, or behind an
// escape where it is not found.
func TestAProblemSaysTheDocumentsWordsAsTheCallerSaysThem(t *testing.T) {
	t.Parallel()
	s, err := jsonschema.New([]model.File{{Path: "s.json", Data: []byte(saidSchema)}})
	if err != nil {
		t.Fatal(err)
	}
	long := `"https://bob:zq1x` + strings.Repeat("x", 220) + `zq@example.com/x"`
	for name, c := range map[string]struct{ doc, says string }{
		"a login past the cut":         {`{"tool": ` + long + `}`, "schema at tool: '[login]'"},
		"a name across the cut":        {`{"tool": "` + strings.Repeat("y", 180) + ` zorbquux"}`, "[name]"},
		"a name behind an escape":      {`{"tool": "a\nzorbquux"}`, `a\n[name]`},
		"a list":                       {`{"list": ["https://bob:zq@example.com/x"]}`, "['[login]'] is not of type 'string'"},
		"an unknown key":               {`{"https://bob:zq@example.com/x": 1}`, "('[login]' was unexpected)"},
		"a key on the way":             {`{"held": {"https://bob:zq@example.com/x": "a"}}`, "schema at held/[login]: 'a'"},
		"the library's own sentence":   {`{"twice": ["https://bob:zq@example.com/x", "https://bob:zq@example.com/x"]}`, "schema at twice: "},
		"an ordinary value":            {`{"tool": "no"}`, "schema at tool: 'no' does not match '^ok?$'"},
		"an ordinary long word is cut": {`{"tool": "` + strings.Repeat("y", 300) + `"}`, "schema at tool: '" + strings.Repeat("y", 100)},

		"a login split over a list":      {`{"tool": ["https://bob:zq1x", "zq@example.com"]}`, "tool: a value that is not shown is not of type"},
		"a name plain and escaped, list": {`{"tool": ["zorbquux", "a\nzorbquux"]}`, "tool: a value that is not shown is not of type"},
		"a name plain in one of a list":  {`{"tool": ["zorbquux", "ok"]}`, "['[name]', 'ok'] is not of type"},
		"ordinary words of a list":       {`{"tool": ["ok", "no"]}`, "['ok', 'no'] is not of type"},
		"a login split over two keys":    {`{"tool": {"https://bob:zq1x": null, "zq@example.com": null}}`, "tool: a value that is not shown is not of type"},
		"a name plain and escaped, keys": {`{"tool": {"zorbquux": 1, "a\nzorbquux": 2}}`, "tool: a value that is not shown is not of type"},
		"a name plain in one key":        {`{"tool": {"zorbquux": "ok"}}`, "{'[name]': 'ok'} is not of type"},
		"ordinary words of a mapping":    {`{"tool": {"ok": "no"}}`, "{'ok': 'no'} is not of type"},

		"a login split over unknown keys":   {`{"https://bob:zq1x": 1, "zq@example.com": 1}`, "(a value that is not shown were unexpected)"},
		"a name plain and escaped, unknown": {`{"zorbquux": 1, "a\nzorbquux": 2}`, "(a value that is not shown were unexpected)"},
		"ordinary unknown keys, both said":  {`{"aa": 1, "bb": 2}`, "('aa', 'bb' were unexpected)"},
	} {
		got, err := s.Check("s.json", []byte(c.doc), hides)
		if err != nil || len(got) != 1 || !strings.Contains(got[0].Msg, c.says) ||
			strings.Contains(got[0].Msg, "zq") || strings.Contains(got[0].Msg, "zor") {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

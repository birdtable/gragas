package canon_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
)

// TestLocateSaysWhereEachMemberStands reads objects and cuts their text by the answer.
//
// Risk: a writer that changes one value cuts into the text beside it.
func TestLocateSaysWhereEachMemberStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text   string
		from   int
		inside string
		want   []string
	}{
		"none":              {" {} ", 0, "", nil},
		"none, with blanks": {"{\r\n}", 0, "\r\n", nil},
		"two":               {`{ "a" : 1.50, "b":"x" }`, 0, ` "a" : 1.50, "b":"x" `, []string{`a|"a"|1.50`, `b|"b"|"x"`}},
		"braces in texts":   {`{"a}":"{,","b":{"c":[1,{}]}}`, 0, `"a}":"{,","b":{"c":[1,{}]}`, []string{`a}|"a}"|"{,"`, `b|"b"|{"c":[1,{}]}`}},
		"an escaped key":    {`{"\u0061\"":null}`, 0, `"\u0061\"":null`, []string{`a"|"\u0061\""|null`}},
		"one inside":        {`{"a": {"b": true}}`, 5, `"b": true`, []string{`b|"b"|true`}},
		"a key twice":       {`{"a":1,"a":2}`, 0, `"a":1,"a":2`, []string{`a|"a"|1`, `a|"a"|2`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := canon.Locate([]byte(c.text), c.from)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, m := range got.Members {
				said = append(said, m.Name+"|"+c.text[m.Key.From:m.Key.To]+"|"+c.text[m.Value.From:m.Value.To])
			}
			if inside := c.text[got.Inside.From:got.Inside.To]; inside != c.inside || !slices.Equal(said, c.want) {
				t.Errorf("inside %q and members %q, want %q and %q", inside, said, c.inside, c.want)
			}
		})
	}
}

// TestLocateRefusesWhatIsNoObject reads texts that are cut short or are something else.
//
// Risk: a writer is given places in a text that nobody else reads the same way.
func TestLocateRefusesWhatIsNoObject(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"nothing": "", "a list": "[]", "no end": "{", "no key": "{1:2}", "no colon": `{"a" 1}`, "no value": `{"a":}`,
		"no comma": `{"a":1 "b":2}`, "a comma at the end": `{"a":1,}`, "a key cut short": `{"a`, "a key alone": `{"a"`, "no brace behind": `{"a":1`,
		"another brace": `["a":1}`, "a key with one quote": `{xa":1}`, "a letter for the colon": `{"a"x1}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := canon.Locate([]byte(text), 0)
			var refused *canon.Error
			if !errors.As(err, &refused) || refused.Kind != canon.BadSyntax || got.Members != nil {
				t.Errorf("Locate(%q) = %+v, %v, want it refused as bad syntax", text, got, err)
			}
		})
	}
}

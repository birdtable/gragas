package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestALoginWithNoSchemeIsFoundInAQuery: a user, a password and a host with no
// scheme before them are found in a SELECT and in a value given by name. A cast
// or a time with a mail address in another word is none, and no version is.
// Risk: the database quotes a piece of a login, or every query with a cast and a
// mail address in it loses its error and its next command.
func TestALoginWithNoSchemeIsFoundInAQuery(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"SELECT someone:kumquat@host.example":                                 true,
		"SELECT someone:kumquat@localhost":                                    true,
		"SELECT someone:$kumquat@host.example, $s":                            true,
		"SELECT split_part('someone:kumquat@host.example', '@', 1)::INTEGER":  true,
		`SELECT * FROM "someone:kumquat@host.example"`:                        true,
		"SELECT 1\nWHERE a = 'see someone:kumquat@host.example'":              true,
		"SELECT rule_id::TEXT FROM rules WHERE statement = 'a@b.example'":     false,
		"SELECT 'a@b.example', '10:20'::TIME":                                 false,
		"SELECT '10:20'::TIME, 'a@b.example'":                                 false,
		"SELECT body->>'$.a.b', x[1:2] FROM t WHERE mail = 'a@b.example'":     false,
		`SELECT json_extract('{"a": "b@c.example"}', '$.a')::INTEGER`:         false,
		"SELECT 'npm:alias@1.2.3'::INTEGER":                                   false,
		"SELECT rule_id FROM rules WHERE statement = 'go: say why, a@b.test'": false,
		"SELECT 'golangci-lint:errcheck'::INTEGER":                            false,
		"SELECT 'https://host.example:8080/@scope/pkg'::INTEGER":              false,
		"SELECT 'https://host.example/r?id=3&token=a@b'::INTEGER":             false,
		"SELECT rule_id FROM rules":                                           false,
	} {
		q := model.QueryAsk{SQL: text}
		if got := typedLogin(q); got != want {
			t.Errorf("%q holds a login = %v, want %v", text, got, want)
		}
		cut := model.QueryCut{}
		if holdNext(nil, q, &cut, ""); cut.NextHidden != want {
			t.Errorf("%q: the next command is hidden = %v, want %v", text, cut.NextHidden, want)
		}
		const said = `Binder Error: Referenced column "kumquat" was not found`
		says := said
		if want {
			says = "Binder Error: " + wordsHidden
		}
		if got := shownWhy(q, said); got != says {
			t.Errorf("%q is refused with %q, want %q", text, got, says)
		}
	}
	for value, want := range map[string]bool{
		"someone:kumquat@host.example":         true,
		"at someone:kumquat@host.example":      true,
		"someone:kum quat@host.example":        true,
		"a@b.example":                          false,
		"10:20":                                false,
		"npm:alias@1.2.3":                      false,
		"golangci-lint:errcheck":               false,
		"https://host.example/?id=4":           false,
		"https://host.example:8080/@scope/pkg": false,
	} {
		if got := typedLogin(model.QueryAsk{SQL: "SELECT $s", Params: []model.QueryParam{{Name: "s", Value: value}}}); got != want {
			t.Errorf("the value %q holds a login = %v, want %v", value, got, want)
		}
	}
}

// TestTheDatabasesWordsOfALoginWithNoSchemeAreNotShown: words of the database
// that hold a login with no scheme are left out, and words with a colon and an @
// of other things are said whole.
// Risk: a row of the rulebook brings a login into a refusal, or a person is not
// told what is wrong with an ordinary SELECT.
func TestTheDatabasesWordsOfALoginWithNoSchemeAreNotShown(t *testing.T) {
	t.Parallel()
	plain := model.QueryAsk{SQL: "SELECT statement::INTEGER FROM rules"}
	for why, want := range map[string]string{
		"Conversion Error: Could not convert string 'see someone:kumquat@host.example x' to INT32":                   "Conversion Error: " + wordsHidden,
		"no table someone:kumquat@host.example":                                                                      wordsHidden,
		"Conversion Error: Could not convert string 'a@b.example' to INT32":                                          "",
		"Conversion Error: Could not convert string 'npm:alias@1.2.3' to INT32":                                      "",
		"Conversion Error: time field value out of range: \"10:70\", expected format is ([YYY-MM-DD ]HH:MM:SS[.MS])": "",
		`Binder Error: No function matches '@(UNKNOWN, VARCHAR)'. Candidate functions: "@"(x TINYINT) -> TINYINT`:    "",
	} {
		if want == "" {
			want = why
		}
		if got := shownWhy(plain, why); got != want {
			t.Errorf("%q is said as %q, want %q", why, got, want)
		}
	}
}

// TestNoNameIsReadOutOfALoginWithNoScheme: a password that starts as a $name
// does is not named as one with no value.
// Risk: the sentence that helps with a forgotten value says a password.
func TestNoNameIsReadOutOfALoginWithNoScheme(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string]string{
		"SELECT someone:$kumquat@host.example, $s":          "",
		"SELECT $s::TEXT FROM t WHERE mail = 'a@b.example'": "no value is given for $s: add --param name=value for each",
	} {
		if got := unmatched(model.QueryAsk{SQL: sql}); got != want {
			t.Errorf("%q: said %q, want %q", sql, got, want)
		}
		general := "the query was not run; check that each $name in it has a value and that each value has its $name: " + wordsHidden
		if want != "" {
			general = "the query was not run; " + want
		}
		if got := notAnswered(t.Context(), model.QueryAsk{SQL: sql}, errors.New("have 0 want 1")); got.Error() != (&model.QueryRefused{Msg: general}).Error() {
			t.Errorf("%q is refused with %q, want %q", sql, got, general)
		}
	}
}

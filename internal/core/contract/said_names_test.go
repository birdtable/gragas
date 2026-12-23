package contract

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namedSchema is a Schema with a say of its own, as one under a names list is.
// It finds nothing, but for the login where finds is set.
type namedSchema struct {
	port.Schema
	finds bool
}

func (n namedSchema) Check(_ string, _ []byte, say func(string) string) ([]model.Problem, error) {
	return n.CheckParsed("", nil, say), nil
}

func (n namedSchema) CheckParsed(_ string, _ any, say func(string) string) []model.Problem {
	if !n.finds {
		return nil
	}
	return heard{}.CheckParsed("", nil, say)
}

func (namedSchema) Say(word string) string { return strings.ReplaceAll(word, "zorbquux", "[name]") }

// TestAReadUnderASchemaWithASayGivesItEveryWord: where the caller gives no
// say, a word of a document is judged for a login and then given to the
// schema's.
func TestAReadUnderASchemaWithASayGivesItEveryWord(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	head := `{"contract": "` + Current().String() + `", `
	for name, c := range map[string]struct {
		doc, says string
		finds     bool
	}{
		"a schema finding, the login first": {head + `"a": 1}`, wordNotShown, true},
		"an unknown key behind an escape":   {head + `"a\nzorbquux": 1}`, keyNotShown, false},
		"a health name":                     {head + `"health": {"numbers": [{"name": "a\nzorbquux", "value": 0}]}}`, `[name]`, false},
		"the contract field, at the cut":    {`{"contract": "` + strings.Repeat("x", 58) + ` zorbquux"}`, `...`, false},
	} {
		s.Check = namedSchema{finds: c.finds}
		got, err := Validate(Bundle, []byte(c.doc), s)
		said := ""
		if err != nil {
			said = err.Error()
		}
		for _, f := range got.Findings {
			said += f.Msg
		}
		if _, err := ReadBundle([]byte(c.doc), s); err != nil {
			said += err.Error()
		}
		if strings.Contains(said, "zorb") || !strings.Contains(said, c.says) {
			t.Errorf("%s: %s", name, said)
		}
	}
}

// refusing is a decoder that refuses with msg.
type refusing struct{ msg string }

func (r refusing) FromCanon(canon.Value) error { return errors.New(r.msg) }

// TestARefusalOfAKeySaysNoneItWouldHide: where the say changes a key of the
// object, at any depth, the refusal is fixed words; where it changes none, the
// key is named. A repeated key of an upstream list is never named.
func TestARefusalOfAKeySaysNoneItWouldHide(t *testing.T) {
	t.Parallel()
	s := Schemas{Check: namedSchema{}}
	for name, c := range map[string]struct {
		obj       canon.Object
		msg, says string
	}{
		"an unknown key":   {canon.Object{"a\nzorbquux": canon.Int(1)}, `the document has no field "a\nzorbquux"`, "a key in it is not shown"},
		"a login as a key": {canon.Object{login: canon.Int(1)}, `the document has no field "` + login + `"`, "a key in it is not shown"},
		"an ordinary key":  {canon.Object{"extra": canon.Int(1)}, `the document has no field "extra"`, `"extra"`},
	} {
		err := strict(Bundle, c.obj, refusing{c.msg}, s.say)
		var refused *Refused
		if !errors.As(err, &refused) {
			t.Fatalf("%s: %v", name, err)
		}
		said := err.Error() + refused.Err.Error()
		if strings.Contains(said, "zorb") || strings.Contains(said, "bob") || !strings.Contains(said, c.says) {
			t.Errorf("%s: %s", name, said)
		}
	}
	for name, c := range map[string]struct{ doc, says string }{
		"a repeated key":                 {`{"a\nzorbquux": 1, "a\nzorbquux": 1}`, "duplicate key at byte"},
		"a login as a key written twice": {`{"` + login + `": 1, "` + login + `": 1}`, "duplicate key at byte"},
		"an unknown key":                 {`{"version": 1, "tool": "t", "observed": [], "sets": [], "a\nzorbquux": 1}`, "a key in it is not shown"},
		"an unknown key in a set":        {`{"version": 1, "tool": "t", "observed": [], "sets": [{"preset": "p", "entries": [], "a\nzorbquux": 1}]}`, "a key in it is not shown"},
		"a login as a key":               {`{"version": 1, "tool": "t", "observed": [], "sets": [], "` + login + `": 1}`, "a key in it is not shown"},
		"an ordinary unknown key, named": {`{"version": 1, "tool": "t", "observed": [], "sets": [], "extra": 1}`, `"extra"`},
	} {
		for _, say := range []Schemas{s, {}} {
			_, err := ReadUpstream("t", []byte(c.doc), say)
			// with no list a listed name is a word like any other
			if say.Check == nil && !strings.Contains(c.doc, login) && c.says != "duplicate key at byte" {
				continue
			}
			if err == nil || strings.Contains(err.Error(), "zorb") || strings.Contains(err.Error(), "bob") || !strings.Contains(err.Error(), c.says) {
				t.Errorf("upstream, %s: %v", name, err)
			}
		}
	}
}

// TestTheSchemasOwnSayGoesOnTopOfTheCallers: a caller that sets a say of its
// own keeps the names list's.
func TestTheSchemasOwnSayGoesOnTopOfTheCallers(t *testing.T) {
	t.Parallel()
	s := Schemas{Check: namedSchema{}, Say: func(w string) string { return "<" + w + ">" }}
	if got := s.say("zorbquux"); got != "<[name]>" {
		t.Errorf("say = %q", got)
	}
}

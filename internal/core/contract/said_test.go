package contract

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const login = "https://bob:zq@example.com/x"

// heard is a Schema that answers one problem holding a word it was given to
// say, or an error.
type heard struct {
	port.Schema
	err error
}

func (h heard) Check(_ string, _ []byte, say func(string) string) ([]model.Problem, error) {
	if h.err != nil {
		return nil, h.err
	}
	return h.CheckParsed("", nil, say), nil
}

func (heard) CheckParsed(_ string, _ any, say func(string) string) []model.Problem {
	if say == nil {
		return []model.Problem{{Msg: login}}
	}
	return []model.Problem{{Msg: say(login)}}
}

// TestTheSchemaIsGivenTheSayOfTheRead: the caller's say, or the one that hides
// a login where it gives none.
func TestTheSchemaIsGivenTheSayOfTheRead(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	for name, c := range map[string]struct {
		say  func(string) string
		want string
	}{
		"none":  {nil, wordNotShown},
		"given": {func(string) string { return "said" }, "said"},
	} {
		in := Schemas{Check: heard{}, Files: s.Files, Say: c.say}
		got, err := Validate(Bundle, []byte(`{"contract": "`+Current().String()+`"}`), in)
		if err != nil {
			t.Fatal(name, err)
		}
		if len(got.Findings) != 1 || got.Findings[0].Msg != c.want {
			t.Errorf("%s: findings %v, want one saying %q", name, got.Findings, c.want)
		}
	}
}

// TestASchemaPortsErrorKeepsTheDocumentsWordsOut: the error a read wraps the
// port's in adds none of the document.
func TestASchemaPortsErrorKeepsTheDocumentsWordsOut(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	broken := errors.New("broken")
	_, err := Validate(Bundle, []byte(`{"contract": "`+Current().String()+`", "a": "`+login+`"}`), Schemas{Check: heard{err: broken}, Files: s.Files})
	if !errors.Is(err, broken) || strings.Contains(err.Error(), "bob") {
		t.Errorf("err = %v", err)
	}
}

// TestADeprecatedPlaceDoesNotSayALogin: a key of the document on the way to a
// deprecated shape is said as every word of a finding is.
func TestADeprecatedPlaceDoesNotSayALogin(t *testing.T) {
	t.Parallel()
	_, s := world(t, deprecatedFiles())
	for name, c := range map[string]struct {
		say  func(string) string
		want string
	}{
		"none": {nil, "plan /map/" + wordNotShown + "/gone"},
		"given": {func(w string) string {
			if w == login {
				return "a/b"
			}
			return w
		}, "plan /map/a~1b/gone"},
	} {
		in := s
		in.Say = c.say
		got, err := Validate(Plan, []byte(`{"contract": "3.2", "map": {"`+login+`": {"gone": 1}}}`), in)
		if err != nil {
			t.Fatal(name, err)
		}
		if len(got.Findings) != 1 || got.Findings[0].Entity != c.want || strings.Contains(got.Findings[0].Msg, "bob") {
			t.Errorf("%s: findings %v, want one at %q", name, got.Findings, c.want)
		}
	}
}

// TestARefusalAfterTheSchemaDoesNotSayALogin: what the reader says itself of
// a document the schema let through.
func TestARefusalAfterTheSchemaDoesNotSayALogin(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	head := `{"contract": "` + Current().String() + `", `
	for name, doc := range map[string]string{
		"a key no field has":         head + `"` + login + `": 1}`,
		"a health name":              head + `"health": {"numbers": [{"name": "` + login + `", "value": 0}]}}`,
		"a health name, empty why":   head + `"health": {"numbers": [{"name": "` + login + `", "reason": ""}]}}`,
		"a health reason":            head + `"health": {"numbers": [{"name": "rules-held", "reason": "` + login + `"}]}}`,
		"the contract field, at cut": `{"contract": "` + strings.Repeat("x", 40) + " " + login + `"}`,
	} {
		_, err := ReadBundle([]byte(doc), s)
		if err == nil || strings.Contains(err.Error(), "bob") || !strings.Contains(err.Error(), "not shown") {
			t.Errorf("%s: err = %v", name, err)
		}
		if cause := errors.Unwrap(err); cause != nil && strings.Contains(cause.Error(), "bob") {
			t.Errorf("%s: cause = %v", name, cause)
		}
	}
}

// TestAnUpstreamRefusalDoesNotSayALogin: the flattened upstream set has no
// say, so a login is hidden.
func TestAnUpstreamRefusalDoesNotSayALogin(t *testing.T) {
	t.Parallel()
	set := `{"preset": "` + login + `", "entries": []}`
	twice := `{"preset": "` + login + `", "entries": ["a", "a"]}`
	const head, tail = `{"version": 1, "tool": "t", "observed": [], "sets": [`, `]}`
	for name, doc := range map[string]string{
		"a preset twice":            head + set + "," + set + tail,
		"an entry twice":            head + twice + tail,
		"a key the set has none of": `{"version": 1, "tool": "t", "observed": [], "sets": [], "` + login + `": 1}`,
	} {
		_, err := ReadUpstream("t", []byte(doc), Schemas{})
		if err == nil || strings.Contains(err.Error(), "bob") || !strings.Contains(err.Error(), "not shown") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

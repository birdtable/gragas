package link

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestAWordOutsideItsSetIsSaidMasked: oneOf writes what said gives for the
// word, masked before it is quoted. No caller hands a record's reader a mask
// yet, so the reader is made here.
func TestAWordOutsideItsSetIsSaidMasked(t *testing.T) {
	t.Parallel()
	r := &reader{path: "r.yaml", kind: "a record", kinds: "records", said: func(v any) any {
		if v == "x\tzorbquux" {
			return "<name>"
		}
		return v
	}}
	m := ordered.NewMap(1)
	m.Set("severity", "x\tzorbquux", 1)
	oneOf(r, m, "", "severity", model.Severities(), true)
	if len(r.out) != 1 || strings.Contains(r.out[0].Msg, "zorbquux") || !strings.Contains(r.out[0].Msg, "<name>") {
		t.Errorf("said: %+v", r.out)
	}
}

// wordSchema refuses every document with the message msg makes under say.
type wordSchema func(say func(string) string) string

func (s wordSchema) Check(_ string, _ []byte, say func(string) string) ([]model.Problem, error) {
	if say == nil {
		say = func(w string) string { return w }
	}
	return []model.Problem{{Line: 1, Msg: s(say)}}, nil
}

// TestASchemasMessageIsSaidMaskedTwice: a checker declaration's schema is
// given the mask for each word before it quotes it, and the finished message
// is masked too, for a login a key and its value tell only together. Planted
// failure: either mask left out.
func TestASchemasMessageIsSaidMaskedTwice(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		msg  wordSchema
		held string
	}{
		"a word before it is quoted":        {func(say func(string) string) string { return fmt.Sprintf("%q", say("x\tzorbquux")) }, "x\tzorbquux"},
		"a plain value under a login's key": {func(func(string) string) string { return "held/api_token: 'madeup'" }, "held/api_token: 'madeup'"},
	} {
		r := &reader{path: "r.yaml", kind: "a record", kinds: "records", said: func(v any) any {
			if v == c.held {
				return "<hidden>"
			}
			return v
		}}
		r.schema(c.msg, "checker", ordered.NewMap(0))
		if len(r.out) != 1 || strings.Contains(r.out[0].Msg, "zorbquux") || strings.Contains(r.out[0].Msg, "madeup") {
			t.Errorf("%s: said %+v", name, r.out)
		}
	}
}

// TestAYAMLRefusalIsSaidByItsWords: the reader's refusal of a document is said
// with the mask on each word of it, as the word was read. Planted failure: the
// finished sentence alone masked.
func TestAYAMLRefusalIsSaidByItsWords(t *testing.T) {
	t.Parallel()
	r := &reader{path: "r.yaml", kind: "a record", kinds: "records", said: func(v any) any {
		if v == "x\tzorbquux" {
			return "<name>"
		}
		return v
	}}
	_, err := ordered.ParseStrict([]byte("\"x\\tzorbquux\": 1\n\"x\\tzorbquux\": 2\n"))
	r.yaml(err)
	if len(r.out) != 1 || strings.Contains(r.out[0].Msg, "zorbquux") || !strings.Contains(r.out[0].Msg, "the key <name> is written again") {
		t.Errorf("said: %+v", r.out)
	}
}

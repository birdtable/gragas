package coreapi_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// saysOne is a schema whose one problem is the word doc holds, as say gives it.
type saysOne struct{}

func (saysOne) Check(_ string, doc []byte, say func(string) string) ([]model.Problem, error) {
	word := string(doc)
	if say != nil {
		word = say(word)
	}
	return []model.Problem{{Msg: word}}, nil
}

// saysParsed is saysOne that takes a parsed document too.
type saysParsed struct{ saysOne }

func (s saysParsed) CheckParsed(name string, doc any, say func(string) string) []model.Problem {
	word, _ := doc.(string)
	out, _ := s.Check(name, []byte(word), say)
	return out
}

type namesList struct {
	text string
	err  error
}

func (n namesList) ReadOwned(string) ([]byte, error) { return []byte(n.text), n.err }

// Risk: a finding about a document says a listed name, or the wrapper loses
// the caller's own say or the parsed way in.
func TestASchemaUnderTheNamesListSaysNoListedName(t *testing.T) {
	t.Parallel()
	const word = "a\nzorbquux"
	listed := namesList{text: "zorbquux\n"}
	upper := func(w string) string { return "<" + w + ">" }
	for name, c := range map[string]struct {
		list namesList
		say  func(string) string
		want func(got string) bool
	}{
		"a listed name, no say of the caller": {listed, nil, func(got string) bool { return !strings.Contains(got, "zorbquux") && strings.HasPrefix(got, "a\n") }},
		"the caller's say goes first":         {listed, upper, func(got string) bool { return !strings.Contains(got, "zorbquux") && strings.HasPrefix(got, "<a") }},
		"a list that cannot be read":          {namesList{err: errors.New("no")}, nil, func(got string) bool { return !strings.Contains(got, "a\n") && !strings.Contains(got, "zorbquux") }},
		"no list":                             {namesList{err: fs.ErrNotExist}, nil, func(got string) bool { return got == word }},
		"no list, the caller's say":           {namesList{err: fs.ErrNotExist}, upper, func(got string) bool { return got == "<"+word+">" }},
	} {
		under := coreapi.SaidSchema(saysParsed{}, c.list, "/names")
		found, err := under.Check("x", []byte(word), c.say)
		if err != nil || len(found) != 1 || !c.want(found[0].Msg) {
			t.Errorf("%s: %v, %v", name, found, err)
		}
		parsed, ok := under.(interface {
			CheckParsed(name string, doc any, say func(string) string) []model.Problem
		})
		if !ok {
			t.Fatalf("%s: the parsed way in is lost", name)
		}
		if got := parsed.CheckParsed("x", word, c.say); len(got) != 1 || !c.want(got[0].Msg) {
			t.Errorf("%s, parsed: %v", name, got)
		}
	}
	if _, ok := coreapi.SaidSchema(saysOne{}, listed, "/names").(interface {
		CheckParsed(name string, doc any, say func(string) string) []model.Problem
	}); ok {
		t.Error("a schema with no parsed way in was given one")
	}
	if coreapi.SaidSchema(nil, listed, "/names") != nil {
		t.Error("a nil schema did not stay nil")
	}
}

// TestASchemaSaysNoLoginWithNoNamesList: a word a schema quotes of a document
// is said with no login in it where no names list is set.
func TestASchemaSaysNoLoginWithNoNamesList(t *testing.T) {
	t.Parallel()
	under := coreapi.SaidSchema(saysParsed{}, namesList{err: fs.ErrNotExist}, "/names")
	found, err := under.Check("x", []byte("https://someone:madeupsecret@example.test/r"), nil)
	if err != nil || len(found) != 1 || strings.Contains(found[0].Msg, "madeupsecret") {
		t.Errorf("%v, %v", found, err)
	}
}

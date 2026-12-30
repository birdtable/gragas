package coreapi

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestALoginIsFoundWhereverItStands: an address with a user or a password
// before its host is found in any place of a text, whole or cut, and a link, a
// port or an address of mail is none.
// Risk: a login inside a SELECT is passed over, or every query with a link in
// it loses its error.
func TestALoginIsFoundWhereverItStands(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"https://someone:kumquat@host.example/r":                  true,
		"SELECT 'https://someone:kumquat@host.example/r'":         true,
		"SELECT 1 WHERE a = 'ssh://someone@host.example'":         true,
		`SELECT "HTTPS:\\someone:kumquat@host.example"`:           true,
		"SELECT 'https:/someone:kumquat@host.example'":            true,
		"SELECT 'https://some''one:kumquat@host.example'":         true,
		"SELECT 'https://host.example/a', 'ssh://me@b.example'":   true,
		"the excerpt ends at https://someone:kum":                 true,
		"://someone:kumquat@host.example":                         true,
		"SELECT 'https://host.example/r?id=3&token=a@b'":          false,
		"SELECT 'https://host.example:8080'::INTEGER":             false,
		"see (https://host.example:8080), then https://[::1]:80":  false,
		"SELECT 'someone@host.example', a::TEXT, x[1:2]":          false,
		"SELECT 'https://host.example' WHERE a = 'b@c.example'":   false,
		"SELECT rule_id FROM rules":                               false,
		"https://someone:12/34@host.example":                      true,
		"https://someone:12/34/56@10.0.0.5/r":                     true,
		"https://someone:/kumquat@host.example":                   true,
		"ssh://someone:12?x@host.example":                         true,
		"https://someone:12#x@localhost/r":                        true,
		"https://someone:12/x@db:5432/r":                          true,
		"SELECT 'https://some''one:12/34@host.example'":           true,
		"https://host.example:8080/@scope/pkg":                    false,
		"https://registry.example:443/@types/node":                false,
		"https://host.example:8080/me@home/x":                     false,
		"https://host.example:8080/pkg@1.2.3/x":                   false,
		"http://localhost:5173/@vite/client":                      false,
		"./pkgs/me@home/x.go":                                     false,
		"@types/node":                                             false,
		"see:/work/me@home.example/x":                             false,
		"SELECT 'https://host.example:8080'::TEXT, 'b@c.example'": false,
	} {
		if got := holdsLogin(text); got != want {
			t.Errorf("%q holds a login = %v, want %v", text, got, want)
		}
	}
	// the tier table's judge of a word takes any @ in an address
	for text, want := range map[string]bool{"curl https://someone:12/34@host.example": true, "curl https://someone:/kumquat@host.example": true} {
		if got := holdsLoginWord(text); got != want {
			t.Errorf("%q holds a login as a word = %v, want %v", text, got, want)
		}
	}
	if holdsLogin("") {
		t.Error("a text of nothing holds a login, want none")
	}
}

// TestARefusedQueryRepeatsNoLogin: where the database's words, the SELECT or a
// value holds a login, the refusal says the kind of error and that the words
// are not shown. An error of no known kind is never said in its own words, so
// a login in a form no check knows is not repeated either. What a refusal wraps
// is the kind alone. Every other refusal, and one in gragas's own words, is
// said whole.
// Risk: the database quotes a login, whole or cut, into an answer that is kept
// or passed on.
func TestARefusedQueryRepeatsNoLogin(t *testing.T) {
	t.Parallel()
	const login = "https://someone:kumquat@host.example/r"
	typed := model.QueryAsk{SQL: "SELECT '" + login + "'::INTEGER"}
	bound := model.QueryAsk{SQL: "SELECT $s::INTEGER", Params: []model.QueryParam{{Name: "s", Value: "at " + login}}}
	plain := model.QueryAsk{SQL: "SELECT statement::INTEGER FROM rules"}
	link := model.QueryAsk{SQL: "SELECT 'https://host.example/r?id=3'::INTEGER"}
	const limit = "the answer has more rows than a query may give"
	unknown := errors.New("no argument for https://someone")
	const advice = "the query was not run; check that each $name in it has a value and that each value has its $name: " + wordsHidden
	const oneSelect = "a query is one SELECT that only reads the tables: it parses, it changes nothing, it opens no file and no address, and it calls no function that runs other SQL"
	const reaches = "the query was refused: it needs more memory than a query may take, or it reads a file or an address, which no query may; ask for fewer rows, columns or files"
	stopped := func(why string) error { return &model.QueryStopped{Why: why, Err: errors.New(why)} }
	for name, c := range map[string]struct {
		q    model.QueryAsk
		err  error
		want string
	}{
		"a value of the SELECT":       {typed, stopped("Conversion Error: Could not convert string '" + login + "' to INT32"), "Conversion Error: " + wordsHidden},
		"a value given by name":       {bound, stopped("Conversion Error: Could not convert string 'at " + login + "' to INT32"), "Conversion Error: " + wordsHidden},
		"an excerpt cut before the @": {typed, stopped("Parser Error: syntax error LINE 1: ...SELECT 'https://some"), "Parser Error: " + wordsHidden},
		"an excerpt cut at its start": {typed, stopped("Out of Memory Error: at LINE 1: ...one:kumquat@host.example/r'::INTEGER"), "Out of Memory Error: " + wordsHidden},
		"a cell of the rulebook":      {plain, stopped("Conversion Error: Could not convert string '" + login + "' to INT32"), "Conversion Error: " + wordsHidden},
		"words that name no kind":     {plain, stopped("no table " + login), wordsHidden},
		"a kind that is no kind":      {plain, stopped(login + " Error: is not there"), wordsHidden},
		"a link":                      {link, stopped("Conversion Error: Could not convert string 'https://host.example/r?id=3' to INT32"), "Conversion Error: Could not convert string 'https://host.example/r?id=3' to INT32"},
		"a limit":                     {typed, stopped(limit), limit},
		"not one SELECT":              {typed, errors.Join(port.ErrNotSelect, errors.New(login)), oneSelect},
		"not one SELECT, an excerpt":  {plain, errors.Join(port.ErrNotSelect, unknown), oneSelect},
		"a file or memory":            {typed, errors.Join(port.ErrNotSelect, port.ErrReachesFile, errors.New(login)), reaches},
		"past its time, an excerpt":   {plain, errors.Join(context.DeadlineExceeded, unknown), "the query ran longer than a query may"},
		"a limit, an excerpt":         {plain, &model.QueryStopped{Why: limit, Err: unknown}, limit},
		"an error of no type":         {typed, errors.New("no argument for " + login), advice},
		"no type, an excerpt":         {plain, unknown, advice},
		"no type and no login":        {plain, errors.New("have 0 want 1"), advice},
	} {
		got, ok := errors.AsType[*model.QueryRefused](notAnswered(t.Context(), c.q, c.err))
		if !ok || got.Msg != c.want {
			t.Errorf("%s: %+v, want a refusal that says %q", name, got, c.want)
			continue
		}
		var kind error
		for _, k := range []error{port.ErrNotSelect, port.ErrReachesFile, context.DeadlineExceeded} {
			if errors.Is(c.err, k) {
				kind = k
			}
		}
		if fmt.Sprint(got.Err) != fmt.Sprint(kind) {
			t.Errorf("%s: the refusal wraps %v, want its kind alone, %v", name, got.Err, kind)
		}
	}
}

// TestAQueryWithoutAValueNamesIt: where the store answers with an error of no
// known kind, each $name with no value and each value no $name reads is named,
// letter for letter as the store compares them, and no value is repeated. Where
// every name has its match, or a name may be a piece of a text or of a longer
// name, the general advice stands.
// Risk: a forgotten value is answered with words about addresses, or the answer
// repeats a value, a piece of a text or half of a listed name.
func TestAQueryWithoutAValueNamesIt(t *testing.T) {
	t.Parallel()
	const general = "check that each $name in it has a value and that each value has its $name: " + wordsHidden
	given := func(names ...string) (out []model.QueryParam) {
		for _, n := range names {
			out = append(out, model.QueryParam{Name: n, Value: "https://someone:kumquat@host.example"})
		}
		return out
	}
	for name, c := range map[string]struct {
		q    model.QueryAsk
		want string
	}{
		"one forgotten":              {model.QueryAsk{SQL: "SELECT $s"}, "no value is given for $s: add --param name=value for each"},
		"two of three":               {model.QueryAsk{SQL: "SELECT $a, $b, $c", Params: given("b")}, "no value is given for $a, $c: add --param name=value for each"},
		"another letter case":        {model.QueryAsk{SQL: "SELECT $S", Params: given("s")}, "no value is given for $S: write $S in lower case, since --param takes no capital, and add --param name=value for each; the SELECT does not read $s, which --param gives"},
		"a capital among others":     {model.QueryAsk{SQL: "SELECT $a, $bC, $D"}, "no value is given for $a, $bC, $D: write $bC, $D in lower case, since --param takes no capital, and add --param name=value for each"},
		"a name in a comment":        {model.QueryAsk{SQL: "SELECT /* /* */ $x */ $s"}, "no value is given for $s: add --param name=value for each"},
		"a value nothing reads":      {model.QueryAsk{SQL: "SELECT ?", Params: given("s")}, "the SELECT does not read $s, which --param gives"},
		"no path":                    {model.QueryAsk{SQL: "SELECT $files"}, "no path is given for $files: add --file"},
		"paths given":                {model.QueryAsk{SQL: "SELECT $files, $s", Files: []string{"a.go"}}, "no value is given for $s: add --param name=value for each"},
		"a list of no path":          {model.QueryAsk{SQL: "SELECT $files", Files: []string{}}, general},
		"a place and no name":        {model.QueryAsk{SQL: "SELECT $1"}, general},
		"each has its match":         {model.QueryAsk{SQL: "SELECT $s", Params: given("s")}, general},
		"a name no --param can give": {model.QueryAsk{SQL: "SELECT $zo\u00eb"}, general},
		"a piece of an escaped text": {model.QueryAsk{SQL: `SELECT E'it\'s $kumquat', ?`}, general},
		"a login in the SELECT":      {model.QueryAsk{SQL: "SELECT 'https://someone:kumquat@host.example', $s"}, general},
	} {
		got, ok := errors.AsType[*model.QueryRefused](notAnswered(t.Context(), c.q, errors.New("have 0 want 1")))
		if want := "the query was not run; " + c.want; !ok || got.Msg != want || got.Err != nil {
			t.Errorf("%s: %+v, want a refusal that says %q", name, got, want)
		}
	}
}

// TestTheNextCommandOfALoginIsNotWritten: a cut answer's next command is marked
// hidden where the SELECT or a value holds a login, with no list of names too,
// and is written for a link.
// Risk: the line to paste repeats a login into a log or a chat.
func TestTheNextCommandOfALoginIsNotWritten(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		q    model.QueryAsk
		want bool
	}{
		"in the SELECT":    {model.QueryAsk{SQL: "SELECT 'ssh://someone@host.example'"}, true},
		"in a value":       {model.QueryAsk{SQL: "SELECT $s", Params: []model.QueryParam{{Name: "s", Value: "at https://someone:kumquat@host.example"}}}, true},
		"a link in either": {model.QueryAsk{SQL: "SELECT 'https://host.example/?id=3', $s", Params: []model.QueryParam{{Name: "s", Value: "https://host.example/?id=4"}}}, false},
	} {
		cut := model.QueryCut{}
		if holdNext(nil, c.q, &cut, ""); cut.NextHidden != c.want {
			t.Errorf("%s: the next command is hidden = %v, want %v", name, cut.NextHidden, c.want)
		}
	}
	holdNext(nil, model.QueryAsk{SQL: "SELECT 'ssh://someone@host.example'"}, nil, "")
}

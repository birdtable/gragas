package root

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheAnswersNextIsTheLineTheRunCarries proves the answer's next and its
// error's hint come from the line the ending or the failure carries, and are
// never read back out of the message: a message that holds a
// line in backticks and carries none gives an answer with no next.
//
// Risk: an agent reading --json is handed as its next whatever a message
// happens to quote, such as a path or a value in backticks from a deeper
// error, and runs it.
func TestTheAnswersNextIsTheLineTheRunCarries(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	quoted := "the step stopped at `rm -rf work` and nothing was written"

	cases := []struct {
		name string
		s    *session
		want string
	}{
		{"an ending that carries no line", &session{rec: &recorder{}, ended: &ending{word: model.Failed, what: quoted}}, ""},
		{"an ending whose sentence says its line", &session{rec: &recorder{}, ended: &ending{word: model.Failed, what: quoted, said: "gragas gen --apply"}}, "gragas gen --apply"},
		{"an ending with a line under the word", &session{rec: &recorder{}, ended: &ending{word: model.Failed, what: quoted, next: "gragas check", said: "gragas gen --apply"}}, "gragas check"},
		{"a failure that carries no line", &session{rec: &recorder{}, fault: quoted}, ""},
		{"a failure that says its line", &session{rec: &recorder{}, fault: quoted, faultNext: "gragas --help"}, "gragas --help"},
	}
	for _, c := range cases {
		r := result(c.s, tree, nil, nil, exit.Failed)
		if r.Next != c.want || r.Error == nil || r.Error.Hint != c.want {
			t.Errorf("%s: next %q, error %+v; want next and hint %q", c.name, r.Next, r.Error, c.want)
		}
	}
}

// TestTheAnswerHoldsTheStepsOfAFixAsOneString: the answer's next and its
// error's hint are one string each, the steps of a fix joined by newlines,
// and a fix of one step is that step byte for byte, as the bytes of the
// document show. Risk: a script that reads next finds a list, or half a fix.
// Planted: the steps joined by a space, or the first alone given.
func TestTheAnswerHoldsTheStepsOfAFixAsOneString(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	cases := []struct {
		name  string
		steps []string
		want  string
	}{
		{"one step", []string{"chmod o-w a.txt"}, `"chmod o-w a.txt"`},
		{"two steps", []string{"chmod o-w a.txt", "chmod o-w b.txt"}, `"chmod o-w a.txt\nchmod o-w b.txt"`},
	}
	for _, c := range cases {
		s := &session{rec: &recorder{}, ended: &ending{word: model.Refused, what: "others can write it", steps: c.steps}}
		r := result(s, tree, nil, nil, exit.Refused)
		doc, err := renderJSON(r)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"next", "hint"} {
			if want := `"` + field + `": ` + c.want; !strings.Contains(string(doc), want) {
				t.Errorf("%s: the document is %s, want %s in it", c.name, doc, want)
			}
		}
	}
}

// TestAHooksAnswerIsTheOneAScriptGets: a run that ends not ready and exits 0,
// as a hook's does, gives the document that the same end gives with its own
// code, its error in it.
// Risk: a hook that reads --json is told that all is done. Planted: the error
// left out whenever the code is 0.
func TestAHooksAnswerIsTheOneAScriptGets(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	s := &session{rec: &recorder{}, ended: &ending{word: model.NotReady, what: "the release is not fetched", next: "gragas fetch --apply"}}
	own, hooked := result(s, tree, nil, nil, exit.NotReady), result(s, tree, nil, nil, exit.Done)
	if own.Error == nil || !reflect.DeepEqual(hooked, own) {
		t.Errorf("a hook is answered %+v with the error %+v, want %+v with %+v", hooked, hooked.Error, own, own.Error)
	}
	if r := result(&session{rec: &recorder{}, ended: &ending{word: model.Done, what: "all"}}, tree, nil, nil, exit.Done); r.Error != nil {
		t.Errorf("a run that is done has the error %+v", r.Error)
	}
}

// TestAMistypedLineCarriesTheLineItSays proves each usage message carries the
// one line it says in backticks, so the answer's next is the line a person
// reads on stderr.
//
// Risk: the stderr line and the --json next drift apart, and an agent is
// handed a different command than a person is.
func TestAMistypedLineCarriesTheLineItSays(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}, p: Process{Flags: outputFlags}}).newRoot(t.Context())
	cases := []struct {
		args []string
		err  string
		want string
	}{
		{[]string{"chek"}, `unknown command "chek" for "gragas"`, "gragas check"},
		{[]string{"zzzzzz"}, `unknown command "zzzzzz" for "gragas"`, "gragas --help"},
		{[]string{"check", "--jsn"}, "unknown flag: --jsn", "gragas check --json"},
		{[]string{"check", "--qqqqqqq"}, "unknown flag: --qqqqqqq", "gragas check --help"},
	}
	for _, c := range cases {
		lines, next := usageMessage(tree, c.args, errors.New(c.err), func(text string) string { return text })
		msg := lines[len(lines)-1]
		if next != c.want || !strings.HasSuffix(strings.TrimSuffix(msg, "?"), "`"+c.want+"`") {
			t.Errorf("%v: %q, next %q; want the message to end on `%s` and next %q", c.args, msg, next, c.want, c.want)
		}
	}
}

// TestAnAnswerGivesAValueAsItIsNotQuoted: a name that holds a space other than
// U+0020 is quoted in a drawn table and is in the --json document as it is.
// Risk: a script reads a name that no file has.
func TestAnAnswerGivesAValueAsItIsNotQuoted(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"bbbb\u00a0cccc", "bbbb\u202fcccc", "bbbb\u3000cccc"} {
		doc, err := renderJSON(map[string]string{"name": name})
		if err != nil {
			t.Fatal(err)
		}
		if want := `"name": "` + name + `"`; !strings.Contains(string(doc), want) {
			t.Errorf("the document is %s, want %q in it", doc, want)
		}
		// --json answers through document, which marshals and masks by itself.
		j := newJournal(t, nil, "check")
		var out strings.Builder
		j.p.Stdout = &out
		s := &session{p: j.p, json: true}
		s.document(model.QueryDoc{Command: name})
		if want := `"command": "` + name + `"`; !strings.Contains(out.String(), want) {
			t.Errorf("the answer is %s, want %q in it", out.String(), want)
		}
	}
}

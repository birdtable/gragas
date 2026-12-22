package journal_test

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/journal"
	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// session answers a recovery with got, and keeps how the command ended. The
// rest of kit.Session is nil: a call to it fails the test.
type session struct {
	kit.Session
	got    model.Recovery
	json   bool
	apply  bool
	data   any
	doc    any
	ending *kit.Ending
	code   int
}

func (s *session) JournalRecover(context.Context) (model.Recovery, error) { return s.got, nil }
func (s *session) JSON() bool                                             { return s.json }
func (s *session) ApplyFlag() *bool                                       { return &s.apply }
func (s *session) Applying() bool                                         { return s.apply }
func (s *session) Data(v any)                                             { s.data = v }
func (s *session) Document(v any)                                         { s.doc = v }
func (s *session) WithRun(what string) string                             { return what }
func (s *session) Change(verb, path string) string                        { return verb + " " + path }
func (s *session) Exit(code int) error                                    { s.code = code; return nil }
func (s *session) End(e kit.Ending) int {
	s.ending = &e
	code, _ := exit.Code(e.Word)
	return code
}

// TestARecoveryEndsDoneOnTheWordDoneAlone: every word a recovery can answer,
// and one that is no closing word, ends the command on that word or on
// failed, with --json and without, and the document a script reads holds the
// word the exit code says. Risk: a word the command has no case for read as
// "done: no run was open", while the run is still open.
func TestARecoveryEndsDoneOnTheWordDoneAlone(t *testing.T) {
	t.Parallel()
	type end struct{ word, want model.Word }
	ends := map[string]end{
		"a word outside the set": {"no such word", model.Failed},
		"no word at all":         {"", model.Failed},
	}
	for _, w := range model.Words() {
		ends[string(w)] = end{w, model.Failed}
	}
	for _, w := range []model.Word{model.Done, model.Busy, model.Refused} {
		ends[string(w)] = end{w, w}
	}
	for name, tc := range ends {
		word, want := tc.word, tc.want
		for _, asJSON := range []bool{false, true} {
			name := name
			if asJSON {
				name += " --json"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				s := &session{json: asJSON, got: model.Recovery{Word: word, Observed: "what was seen", Hint: "the line to type", Why: "what broke"}}
				c := journal.New(s)
				c.SetArgs([]string{"recover", "--apply"})
				c.SilenceUsage, c.SilenceErrors = true, true
				if err := c.Execute(); err != nil {
					t.Fatal(err)
				}
				code, _ := exit.Code(want)
				if s.code != code {
					t.Errorf("exit %d, want %d (%s)", s.code, code, want)
				}
				if s.ending != nil && s.ending.Word != want {
					t.Errorf("ended %q: %s, want %q", s.ending.Word, s.ending.What, want)
				}
				if s.ending == nil && (s.doc == nil || want != model.Done) {
					t.Errorf("the command said no ending, want %q", want)
				}
				held := s.data
				if held == nil {
					held = s.doc
				}
				if got, ok := held.(model.Recovery); !ok || got.Word != want {
					t.Errorf("the document holds %+v, want the word %q", held, want)
				}
				if word == "no such word" && (s.ending == nil || !strings.Contains(s.ending.What, string(word))) {
					t.Errorf("ended %+v, want the word it does not know named", s.ending)
				}
			})
		}
	}
}

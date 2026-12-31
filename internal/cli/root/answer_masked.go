package root

import (
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/spf13/cobra"
)

// hidden is doc, the run's answer under --json or --sarif, with each listed name
// hidden; kind is the Go type that is its schema. It is false where the list
// cannot be read: under --json the list's fault is then the whole answer,
// under --sarif there is no document, and in neither does the run end done. A
// query's --answer-at document is made without --json and passes here as it
// is: its names are hidden in core/api before its text is made. Where the
// settings did not take the list's path, their refusal stands for the list's
// fault (pathRefused); had is the run's Result where doc is one.
func (s *session) hidden(kind string, doc []byte, had coreapi.Result) ([]byte, bool) {
	if !s.json && !s.sarif {
		return doc, true
	}
	command := ""
	if c := s.running; c != nil {
		command = strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), c.Root().Name()))
	}
	mask, err := coreapi.DocumentMask(s.p.World.Owned, s.p.Config.NamesFile)
	if err == nil && s.json {
		// before the mask, which hides a listed name in it as in the rest
		doc, err = coreapi.SayUnblocked(doc, s.ranUnblocked())
	}
	if err == nil {
		var out []byte
		if out, _, err = mask(kind, command, doc, s.json); err == nil {
			return out, true
		}
	}
	s.unsaid = model.Failed
	if errors.Is(err, coreapi.ErrNotReady) {
		s.unsaid = model.NotReady
	}
	if !s.json {
		s.diag("error: ", "no SARIF document was written: "+err.Error())
		return nil, false
	}
	msg, next, refused := s.pathRefused(had)
	if !refused {
		msg = err.Error()
	}
	r := coreapi.Result{Schema: coreapi.ResultSchema, Command: command, Ended: string(s.unsaid), Run: s.runSaid(), Msg: msg, Next: next}
	if s.unwritten {
		r.Msg += "; nothing was written"
	}
	if s.applied && !s.unwritten {
		// the run may have written: "not ready" alone would have it run again
		r.Apply = &s.applied
		r.Msg += "; the change may have been made: the run's record says what was"
	}
	if len(s.ranUnblocked()) > 0 {
		r.Msg += "; " + someUnblocked
	}
	r.Error = &coreapi.Error{Kind: kindOf(codeOf(s.unsaid), string(s.unsaid)), Msg: r.Msg, Hint: r.Next}
	s.alone(r)
	return nil, false
}

// pathRefused is what the settings say of a names file's path they did not
// take, and its next line: no list is named then, so this is said and not that
// one could not be read. Where had, the answer given up, ends on a word other
// than done, that word and its next line stand, as the run's code does; a run
// that comes to its answer without the settings' step, as help does, is
// refused. Neither text holds a part of the path.
func (s *session) pathRefused(had coreapi.Result) (msg, next string, refused bool) {
	p := config.NamesPathProblem(s.p.Config.NamesFile)
	if p == nil {
		return "", "", false
	}
	s.unsaid, next = model.Refused, p.Next
	if had.Ended != "" && had.Ended != string(model.Done) {
		s.unsaid, next = model.Word(had.Ended), had.Next
	}
	return p.What, next, true
}

// kindName is the name of v's type, without its package, pointer or slice.
func kindName(v any) string {
	name := fmt.Sprintf("%T", v)
	return name[strings.LastIndex(name, ".")+1:]
}

// unsaidCode is code, or, where the run's answer could not be given and code is
// done, the code of the word that answer says.
func (s *session) unsaidCode(code int) int {
	if s.unsaid != "" && code == exit.Done {
		return codeOf(s.unsaid)
	}
	return code
}

// runSaid is the run's id, "" for a session with no record: a closed form that
// needs no mask, and what a reader looks the run up by.
func (s *session) runSaid() string {
	if s.rec == nil {
		return ""
	}
	return s.rec.id()
}

// listFirst is run, which a --json run given --apply starts only once the names
// list could be read: one that cannot be ends the run with nothing written.
// journal recover is never stopped: it rolls an interrupted run back.
func (s *session) listFirst(run func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	if run == nil {
		return nil
	}
	return func(c *cobra.Command, args []string) error {
		if s.json && applyGiven(c) && c.CommandPath() != c.Root().Name()+" journal recover" {
			if _, err := coreapi.DocumentMask(s.p.World.Owned, s.p.Config.NamesFile); err != nil {
				s.applied, s.unwritten = false, true // the flag alone set applied
				return exitErr(s.end(ending{word: model.NotReady, what: err.Error()}))
			}
		}
		return run(c, args)
	}
}

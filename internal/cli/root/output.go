package root

// What a run says to a person: the screens on the Terminal port, the closing
// word each ends on, and the diagnostics on standard error (cli.output.7).
// Nothing here draws; the adapter behind the port does.

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ending is how a run ended: the word, the sentence beside it and the line to
// type, which is the answer's "next" whether or not the screen shows it. said
// is the line to type when the sentence already says it, in backticks: the
// answer's next when next is empty, and not drawn a second time under the word.
// steps is a refusal's fix, one line a step, in place of next.
type ending struct {
	word             model.Word
	what, next, said string
	steps            []string
	// prose says next is advice and no line to type, so the names mask hides
	// the name in it and keeps it.
	prose bool
}

// lines is what is typed next, one line a step.
func (e ending) lines() []string {
	if len(e.steps) > 0 {
		return e.steps
	}
	return []string{e.next}
}

// codeOf is the exit code a word ends the old commands on: the table of
// internal/exit, refused on 5 and declined on 6.
func codeOf(w model.Word) int {
	c, _ := exit.Code(w)
	return c
}

// end draws the lead blocks and the closing word, and returns the exit code.
// Under --json nothing is drawn: the document is the answer. Under --sarif it
// is drawn on standard error, since the SARIF document holds no closing word.
func (s *session) end(e ending, lead ...model.Block) int {
	given := e
	e = s.masked(e)
	closing, err := model.NewClosing(e.word, e.what, e.lines()...)
	// A word that refuses carries a line to type. A command that gave none
	// gets its own help, here, so no run ends on a fault of its closing.
	if errors.Is(err, model.ErrNoNext) && s.running != nil {
		e.next = helpLine(s.running)
		closing, err = model.NewClosing(e.word, e.what, e.next)
	}
	s.ended = &e
	if err != nil {
		return s.die("the run could not say how it ended: %v. %s", err, e.what)
	}
	if s.quiet && codeOf(e.word) != exit.Done {
		s.diag("gragas: ", strings.SplitN(e.what, "\n", 2)[0])
		return codeOf(e.word)
	}
	// Every screen follows the banner or the reading line, and the look keeps a
	// blank line between that and what the screen says.
	closing = s.screenClosing(given, closing)
	if s.elsewhere != "" {
		// after the lead, whose first line names the folders of a tried run
		lead = append(slices.Clip(lead), model.Note{Text: "The lines this run prints are typed in " + s.elsewhere + ", not in the working folder."})
	}
	if line := s.unblockedLine(); line != "" {
		lead = append(slices.Clip(lead), model.Note{Text: line})
	}
	screen, err := model.NewScreen(append(append([]model.Block{gap()}, lead...), closing)...)
	if err != nil {
		return s.die("the run could not draw its ending: %v. %s", err, e.what)
	}
	if term := s.person(); !s.json && term != nil {
		if err := term.Show(screen); err != nil {
			s.warn("the answer could not be written: %v", err)
		}
	}
	return codeOf(e.word)
}

// ranUnblocked is the tools that ran without the network block so far, none
// where the settings turn no block on.
func (s *session) ranUnblocked() []string {
	if s.unblocked == nil {
		return nil
	}
	return s.unblocked()
}

// someUnblocked is said for the tools' names where the names list cannot be
// read, and so no name can be shown.
const someUnblocked = "some tools ran without the network block, with your account's own rights"

// unblockedLine says which tools ran without the network block and what that
// means, each listed name hidden, and that some did where the names list cannot
// be read; "" where none did.
func (s *session) unblockedLine() string {
	tools := s.ranUnblocked()
	if len(tools) == 0 {
		return ""
	}
	mask, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return "The names file can't be read, so no tool is named: " + someUnblocked + "."
	}
	return mask("Ran without the network block, with your account's own rights: " + strings.Join(tools, ", ") + ".")
}

// say writes a line a person reads, apart from a screen; under --json it is
// not written, and under --sarif it is written on standard error. The
// terminal breaks a line wider than it, at the line's indent.
func (s *session) say(line string) {
	term := s.person()
	if s.json || term == nil {
		return
	}
	if err := term.Say(line); err != nil {
		s.warn("the answer could not be written: %v", err)
	}
}

// person is the terminal what a person reads is drawn on: standard error
// under --sarif, where stdout holds the document alone, and stdout otherwise.
func (s *session) person() port.Terminal {
	if s.sarif {
		return s.p.Diagnostics
	}
	return s.p.World.Terminal
}

// warn reports something true that did not stop the run, on standard error. An
// error is the last value, so errors our code joined are a line each (messageLines).
func (s *session) warn(format string, a ...any) {
	s.diag("warning: ", messageLines(format, a)...)
}

// die reports a failure that has no screen, on standard error, and returns the
// code. Under --json the answer says it, and nothing is written here. An error
// is the last value, as warn takes it.
func (s *session) die(format string, a ...any) int {
	return s.dieSaying("", messageLines(format, a)...)
}

// dieSaying is die for a failure whose message says the line to type in
// backticks: next is that line, the answer's next under --json. Each of lines
// is one line on the screen (diag).
func (s *session) dieSaying(next string, lines ...string) int {
	msg := strings.Join(lines, "\n")
	s.died, s.fault, s.faultNext = msg, msg, next
	switch {
	case s.hooked:
		// a hook is told in one line, and standard output stays empty
		s.quiet = true
		s.diag("gragas: ", lines[0])
	case !s.json:
		s.diag("error: ", lines...)
	}
	return exit.Failed
}

// diag writes lines after label on standard error, each after the first
// indented under it. The caller says where a line ends, and no text is split
// here: an outside value in a line may hold a newline, which the terminal
// escapes, so it starts no line of its own.
func (s *session) diag(label string, lines ...string) {
	if s.p.Diagnostics == nil {
		return
	}
	lines = coreapi.HideLines(s.p.World.Owned, s.p.Config.NamesFile, lines)
	indent := strings.Repeat(" ", len(label))
	for i, line := range lines {
		if i == 0 {
			line = label + line
		} else {
			line = indent + line
		}
		if err := s.p.Diagnostics.Say(line); err != nil {
			return // standard error is gone; there is nowhere to say so
		}
	}
}

// messageLines is format and its values as the lines a person reads: one, and
// where the last value is an error, one for each more error our code joined
// in it (errorLines).
func messageLines(format string, a []any) []string {
	if len(a) > 0 {
		if err, ok := a[len(a)-1].(error); ok {
			lines := errorLines(err)
			said := append(slices.Clone(a[:len(a)-1]), lines[0])
			return append([]string{fmt.Sprintf(format, said...)}, lines[1:]...)
		}
	}
	return []string{fmt.Sprintf(format, a...)}
}

// errorLines is err as the lines a person reads: one for each error
// errors.Join holds, and one for any other error, whatever its text holds. A
// join is known by its type and never by the newlines in its text, which may
// be an outside value's. A join inside another error's text stays in that
// error's one line, since no error's text is cut here (go.errors.8).
func errorLines(err error) []string {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || reflect.TypeOf(err) != reflect.TypeOf(errors.Join(err)) {
		return []string{err.Error()}
	}
	var lines []string
	for _, inner := range joined.Unwrap() {
		lines = append(lines, errorLines(inner)...)
	}
	return lines
}

// change records one line of what the run writes, or would write, and gives
// the line a person reads in the gutter the plan uses. The line is also
// handed to the run record when the run really writes.
func (s *session) change(verb, path string) string { return s.changeShown(verb, path, path) }

// changeShown is change where the answer says path as shown. The run record
// holds path itself. A login in either is hidden (coreapi.SaidPath).
func (s *session) changeShown(verb, path, shown string) string {
	path, shown = coreapi.SaidPath(path), coreapi.SaidPath(shown)
	line := verb + " " + path
	s.changes = append(s.changes, verb+" "+shown)
	col := len("quarantine") + 1
	if !s.applied {
		verb, col = "would "+verb, len("would quarantine")+1
	} else {
		s.rec.change(line)
	}
	return verb + strings.Repeat(" ", max(col-len(verb), 1)) + shown
}

// gap is the blank line the look keeps between the line that says what was
// read and what follows it: a Note with no text draws as one.
func gap() model.Block { return model.Note{} }

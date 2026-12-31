package term

import (
	"bytes"
	"io"
	"strings"

	"github.com/birdtable/go-console/ui"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// Look is one way of drawing: the width a table fits, whether colour is
// painted, and whether the banner is left out for a reader that does not see
// it. Its methods answer text for Say and never write.
//
// The look is the shared kit's: its roles, its helpers, its banner. Nothing is
// copied from it (arch.shared.7). Where the kit has no draw for a thing, a
// local one is built from the kit's helpers and named here.
type Look struct {
	// Width is the columns drawn to: the terminal's, else COLUMNS, never above
	// 96 (cli.environment.2). 0 is unknown, and nothing is wrapped.
	Width int
	// Terminal is the columns of the terminal drawn to, never above 96, and 0
	// off one, whatever COLUMNS says. Copied lines are broken at it alone.
	Terminal int
	// Rich paints colour. NO_COLOR, a pipe, TERM=dumb and --no-color are not
	// Rich.
	Rich bool
	// Accessible leaves out the banner, which is decoration, and never paints.
	Accessible bool
}

// draw runs f over a session of the kit of its own, made with opts and writing
// into a buffer, painted or plain as l says, and answers what was written. A
// session is one draw, so two draws share nothing and may run at once.
func (l Look) draw(f func(s *ui.Session), opts ...ui.SessionOption) string {
	var b bytes.Buffer
	s := l.session(&b, false, opts...)
	s.Capture(&b, func() { f(s) })
	return b.String()
}

// session is the kit's session over w as l draws: colour only where l
// paints, l's width, at most 96 (cli.environment.2), and the fixed palette
// on a dark ground, as the kit drew before it could be told the ground. The
// terminal draws UTF-8, as the look always has: no locale is read.
// shown is true only for the banner, which the kit draws on a terminal alone.
func (l Look) session(w io.Writer, shown bool, opts ...ui.SessionOption) *ui.Session {
	rich := l.Rich && !l.Accessible
	return ui.New(append([]ui.SessionOption{ui.Out(w), ui.Err(w), ui.MaxWidth(maxLine), ui.WithTheme(ui.Contrast()),
		ui.On(ui.Terminal{Colour: rich, ErrColour: rich, Width: widthOf(l), Interactive: shown, Accessible: l.Accessible, Dark: true, Unicode: true})}, opts...)...)
}

// wrapSaid is a line Say writes, broken by the kit's Wrap at the spaces so
// that none is wider than l's width in cells: each piece at the line's own
// indent, the spaces inside a piece kept, a word wider than the room left
// whole. A line that fits, and a width of 0, are as they are.
func (l Look) wrapSaid(line string) string {
	body := strings.TrimLeft(line, " ")
	indent := len(line) - len(body)
	return line[:indent] + l.session(io.Discard, false).Wrap(indent, body)
}

// gragas is the identity the banner and the help draw: the name and its row,
// with no picture beside them.
func gragas() ui.Brand {
	return ui.Brand{
		Name: "gragas",
		Row:  "the rulebook, as presets you import",
	}
}

// Banner is the wordmark and the version, or one plain heading line where
// there is no room, no colour or no one to see it.
func (l Look) Banner(version string) string {
	if l.Accessible || !l.Rich {
		return "gragas  " + version + "\n"
	}
	var b bytes.Buffer
	s := l.session(&b, true)
	if s.Capture(&b, func() { s.Arrive(gragas(), version) }); b.Len() > 0 {
		return b.String()
	}
	return "gragas  " + version + "\n"
}

// Column is one column of a Table.
type Column struct {
	Title string
	// Priority orders what goes when the width is short: the lowest goes
	// first, the rightmost of equals first. The last one standing is never
	// dropped; it wraps.
	Priority int
}

// Table is cols and rows as the kit's table (Session.Table), with no rule or
// box in any mode (cli.look.7). Every cell is a name from outside, so its
// control characters are shown, not sent; the kit quotes a space other than
// U+0020 too, so a name that holds one is seen to. A cell too long for its
// column wraps onto lines under it. When the width is short the column with the
// lowest priority is dropped, and the last line says which were not shown.
func (l Look) Table(cols []Column, rows [][]string) string {
	if len(cols) == 0 {
		return ""
	}
	heads := make([]ui.TableColumn, len(cols))
	for i, c := range cols {
		heads[i] = ui.TableColumn{Title: Strip(c.Title), Priority: c.Priority}
	}
	body := make([][]string, len(rows))
	for i, r := range rows {
		for _, cell := range r {
			body[i] = append(body[i], Strip(cell))
		}
	}
	var b strings.Builder
	// the kit's painted table pads each line to its width, its plain one does
	// not: the pad is cut, so a pipe and a terminal get the same lines
	for line := range strings.SplitSeq(l.session(io.Discard, false, ui.NoHeaderRule()).Table(heads, body), "\n") {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return b.String()
}

// widthOf is the width the look draws to: its own, at most 96.
func widthOf(l Look) int { return min(max(l.Width, 0), maxLine) }

// Ending is how a run ends as the look draws it: the word, the sentence
// beside it, and the lines to type, one a step, when the word has any.
type Ending struct {
	Word model.Word
	What string
	Next []string
}

// Closing is e as the last lines of a run: the word in its colour, the
// sentence beside it, the line to type under it (cli.look.5). It is the kit's
// own ending (Session.End) over gragas's eight (endKinds), with no help line
// put under a refusal or a failure that gives none. The kit takes one line to
// type, so each step after the first is drawn under it, in the same column and
// colour. A step is a line because it is an element of e.Next: each is
// stripped on its own and nothing is split, so a newline a path or a name holds
// is drawn escaped, inside its step. A word outside the eight
// is drawn as failed: the closed set stays closed. In the accessible form
// the kit draws the word's symbol before it. Off a terminal no step is broken,
// whatever the width: a line to type is copied or read by a script, and half a
// command is no command. The kit breaks its line at the width, so there every
// step is written here, after the kit's ending.
func (l Look) Closing(e Ending) string {
	word := string(displayWord(e.Word))
	table, err := exit.NewTable()
	if err != nil { // main runs nothing on a table that is not whole
		return "  " + word + "  " + Strip(e.What) + "\n"
	}
	first, rest, whole := "", e.Next, l.Terminal == 0
	if !whole && len(rest) > 0 {
		first, rest = Strip(rest[0]), rest[1:]
	}
	end := table.End(word, e.What, first)
	var steps strings.Builder
	drawn := l.draw(func(s *ui.Session) {
		if err := s.End(end); err != nil { // the kit answers nil
			s.Log("  %s  %s", word, Strip(e.What))
		}
		for _, step := range rest {
			if whole {
				steps.WriteString("    " + s.Action(Strip(step)) + "\n")
				continue
			}
			s.Log("    %s", s.Action(Strip(step)))
		}
	}, ui.Endings(table, endKinds()), ui.NoHelpLine())
	return drawn + steps.String()
}

// displayWord is the word as drawn: outside the eight it is failed.
func displayWord(w model.Word) model.Word {
	if model.Known(w) {
		return w
	}
	return model.Failed
}

// Problem is a message with the line to type in it, as it reaches stderr: each
// of lines wrapped to the width, and what is in backticks shown in the action
// colour. No line is split: a newline in one is an outside value's, and Strip
// escapes it.
func (l Look) Problem(lines ...string) string {
	return l.draw(func(s *ui.Session) {
		for _, line := range lines {
			s.Log("%s", Strip(line))
		}
	})
}

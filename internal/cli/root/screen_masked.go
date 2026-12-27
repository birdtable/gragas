package root

// What a command reports to a person, with each listed name hidden. A plan is
// drawn by internal/cli/run and is not masked here.

import (
	"slices"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// approves is whether the run draws what a person approves: its blocks are
// drawn whole, and the words it ends done on (screenClosing). A refusal or a
// failure of it, what the run keeps and standard error are masked. A line it
// comes to say by sayReport would be masked too: it is not to be.
func (s *session) approves() bool {
	c := s.running
	return c != nil && c.CommandPath() == c.Root().Name()+" plugin approve"
}

// sayReport says lines of a command's report. The list is read once for them,
// so they are said whole or not at all. Where it cannot be read none is said, the
// run keeps why (cutBy), which its ending says, and the answer is false; so it is
// for every line after that one.
func (s *session) sayReport(lines ...string) bool {
	return s.sayBy(coreapi.MaskWords, lines)
}

// sayQuoted is sayReport for a line that quotes what a system or a program said:
// each login in it is hidden first, with a list and with none.
func (s *session) sayQuoted(line string) {
	s.sayBy(coreapi.MaskEnding, []string{line})
}

// sayBy says lines, each through the mask read gives.
func (s *session) sayBy(read func(port.Owned, string) (func(string) string, error), lines []string) bool {
	if s.json {
		return true
	}
	mask, unread := read(s.p.World.Owned, s.p.Config.NamesFile)
	return s.sayThrough(mask, unread, lines)
}

// sayThrough says lines, each through mask, or, where the list was not read,
// none (sayReport).
func (s *session) sayThrough(mask func(string) string, unread error, lines []string) bool {
	if s.json {
		return true
	}
	if s.cutBy != nil {
		return false
	}
	if unread != nil {
		s.cutBy = unread
		return false
	}
	for _, line := range lines {
		s.say(mask(line))
	}
	return true
}

// notWhole is said of a report a line of which was withheld.
const notWhole = "the report is not shown whole: "

// unended is code for a run that drew no ending: where a line of its report was
// withheld, it says so in the report itself, or on standard error where the list
// still cannot be read, and is not done. A hook's cut answer ends so; its run
// still ends 0 for what calls it.
func (s *session) unended(code int) int {
	if s.cutBy == nil || s.ended != nil || s.died != "" {
		return code
	}
	why := s.cutBy
	s.cutBy = nil // this one sentence is said after the cut
	if !s.sayReport(notWhole + why.Error()) {
		s.diag("gragas: ", notWhole+s.cutBy.Error())
	}
	s.cutBy = why
	if code == exit.Done {
		return exit.NotReady
	}
	return code
}

// reported ends a run whose lead blocks are a report. Where the list cannot be
// read, or a line said before was withheld for that, no block is drawn, a run
// that would end done ends not ready, and the ending says why. Only a run with
// such a line, a block or a SARIF document has a report to say is not shown.
func (s *session) reported(e ending, lead ...model.Block) int {
	if s.json || s.approves() {
		return s.end(e, lead...)
	}
	mask, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err == nil {
		err = s.cutBy
	}
	if err != nil {
		done := e.word == model.Done
		if done {
			e.word = model.NotReady
		}
		switch {
		case s.cutBy != nil:
			e.what += "; " + notWhole + err.Error()
		case len(lead) > 0 || s.sarif:
			e.what += "; the report is not shown: " + err.Error()
		case done:
			e.what += "; " + err.Error()
		}
		return s.end(e)
	}
	shown := make([]model.Block, len(lead))
	for i, b := range lead {
		shown[i] = maskedBlock(mask, b)
	}
	return s.end(e, shown...)
}

// maskedBlock is b with each of its words through mask; b's own slices are
// left as they are. The closing and the footer are made after, in end.
func maskedBlock(mask func(string) string, b model.Block) model.Block {
	all := func(words []string) []string {
		out := slices.Clone(words)
		for i, w := range out {
			out[i] = mask(w)
		}
		return out
	}
	switch x := b.(type) {
	case model.Heading:
		x.Text = mask(x.Text)
		return x
	case model.Reads:
		x.What = mask(x.What)
		return x
	case model.List:
		x.Items = all(x.Items)
		return x
	case model.Copied:
		x.Lines = all(x.Lines)
		return x
	case model.Note:
		x.Text = mask(x.Text)
		return x
	case model.Table:
		x.Columns = slices.Clone(x.Columns)
		for i := range x.Columns {
			x.Columns[i].Title = mask(x.Columns[i].Title)
		}
		x.Rows = slices.Clone(x.Rows)
		for i, row := range x.Rows {
			x.Rows[i] = all(row)
		}
		return x
	}
	return b
}

// unhidden says on standard error, once in a run, that the list that is set
// hides nothing, or which of its lines may not find their name.
func (s *session) unhidden() {
	if s.saidUnhidden {
		return
	}
	why := coreapi.UnsureNames(s.p.World.Owned, s.p.Config.NamesFile)
	if unused := coreapi.UnusedNames(s.p.World.Owned, s.p.Config.NamesFile); unused != "" {
		why = []string{unused}
	}
	for _, w := range why {
		s.saidUnhidden = true
		s.diag("warning: ", w)
	}
}

// screenClosing is the closing the screen draws: closing, or, where plugin
// approve ends done, the one made of given's words as they are. A list that
// cannot be read keeps closing.
func (s *session) screenClosing(given ending, closing model.Closing) model.Closing {
	if !s.approves() || s.json || given.word != model.Done {
		return closing
	}
	if _, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile); err != nil {
		return closing
	}
	whole, err := model.NewClosing(given.word, given.what, given.lines()...)
	if err != nil {
		return closing
	}
	return whole
}

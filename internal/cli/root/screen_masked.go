package root

// What a command reports to a person, with each listed name hidden. A plan is
// drawn by internal/cli/run and is not masked here.

import (
	"slices"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// approves is whether the run draws what a person approves: its blocks are
// drawn whole, and the words it ends done on (screenClosing). A refusal or a
// failure of it, what the run keeps and standard error are masked. A line it
// comes to say by sayReport would be masked too: it is not to be.
func (s *session) approves() bool {
	c := s.running
	return c != nil && c.CommandPath() == c.Root().Name()+" plugin approve"
}

// sayReport says a line of a command's report. Where the list cannot be read
// the line is not said: the run's ending says why.
func (s *session) sayReport(line string) {
	if s.json {
		return
	}
	mask, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err == nil {
		s.say(mask(line))
	}
}

// reported ends a run whose lead blocks are a report. Where the list cannot be
// read no block is drawn, and a run that would end done ends not ready.
func (s *session) reported(e ending, lead ...model.Block) int {
	if s.json || s.approves() {
		return s.end(e, lead...)
	}
	mask, err := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		if e.word == model.Done {
			e.word = model.NotReady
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

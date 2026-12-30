package run

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// filesTitle heads the part of a plan that says its files.
const filesTitle = "what is written where"

// masked is s as p's names list lets it be said.
func (p Plan) masked(s string) string {
	if p.Mask == nil {
		return s
	}
	return p.Mask(s)
}

// maskedPath is a file's path as p's names list lets it be said: each part on
// its own, so the others stand, and then the whole, for a name that spans two.
func (p Plan) maskedPath(at string) string {
	parts := strings.Split(at, "/")
	for i, part := range parts {
		parts[i] = p.masked(part)
	}
	return p.masked(strings.Join(parts, "/"))
}

// hidesPath is whether the names list leaves no part of a file's path as it is,
// so that its row says a verb and no file.
func (p Plan) hidesPath(at string) bool {
	shown := strings.Split(p.maskedPath(at), "/")
	return !slices.ContainsFunc(strings.Split(at, "/"), func(part string) bool { return slices.Contains(shown, part) })
}

// declined ends p's run with nothing written, what saying why. Its next line is
// the one that applies the plan. One that holds a listed name is not given: a
// person would type the mask.
func (p Plan) declined(what string) Ending {
	if p.Held || p.masked(p.Next) != p.Next {
		return Ending{Word: model.Declined, What: what + "; the command that applies it holds a name on the names list and is not given"}
	}
	return Ending{Word: model.Declined, What: what, Next: p.Next}
}

// unanswered is how p's run ends where its plan holds something a yes to it
// alone doesn't take, and whether it does: declined, with nothing written.
func (p Plan) unanswered() (Ending, bool) {
	a, ok := p.Change.(answerer)
	if !ok {
		return Ending{}, false
	}
	why, next, advice := a.Unanswered()
	if why == "" {
		return Ending{}, false
	}
	what := "nothing was changed: " + p.masked(why)
	if !advice && (p.Held || p.masked(next) != next) {
		return Ending{Word: model.Declined, What: what + "; the command that applies it holds a name on the names list and is not given"}, true
	}
	return Ending{Word: model.Declined, What: what, Next: next, Prose: advice}, true
}

// unaskable is why a person cannot be asked about a plan, "" for one they can
// be: a yes is to the words that were shown, so the names list may hide none of
// them, and none of the name to type. hidden is whether it hides a line, as
// planBlocks says.
func (p Plan) unaskable(hidden bool) string {
	const nothing = "nothing was asked and nothing was changed: "
	switch {
	case hidden:
		return nothing + "a line of this plan can't be shown under the names list"
	case p.masked(p.Name) != p.Name:
		return nothing + "the " + p.What + " to type can't be shown under the names list"
	}
	return ""
}

// show says the blocks of a plan as lines, before the question: a screen
// ends on its closing word, and the plan at a terminal ends on the question.
func show(h Host, blocks []model.Block) {
	for _, b := range blocks {
		switch x := b.(type) {
		case model.Heading:
			h.Say(x.Text)
		case model.List:
			for _, it := range x.Items {
				h.Say("  " + it)
			}
		}
	}
}

// planBlocks is made as a person reads it (15.3): each section under its
// title, then what is written where, file by file, the record last. hidden is
// whether the names list hides a line of it: it changed a section's title or a
// line of one, or left no part of a file's path standing.
func (p Plan) planBlocks(made model.Plan) (blocks []model.Block, hidden bool) {
	said := false
	for _, sec := range made.Sections {
		title, lines := p.section(sec)
		blocks = append(blocks, model.Heading{Text: title}, model.List{Items: lines})
		hidden = hidden || title != sec.Title || !slices.Equal(lines, sec.Lines)
		// the true title says what the section is, whatever is shown of it
		said = said || strings.EqualFold(sec.Title, filesTitle)
	}
	if said {
		// the plan already says it, file by file, in its own words
		return blocks, hidden
	}
	hidden = hidden || slices.ContainsFunc(filesOf(made), func(t model.Target) bool { return p.hidesPath(t.Path) })
	return append(blocks, model.Heading{Text: filesTitle}, model.List{Items: p.fileRows("", made)}), hidden
}

// section is sec's title and lines as they are drawn: the shown form where
// there is one, else the true text, and either masked as finished text.
func (p Plan) section(sec model.Section) (title string, lines []string) {
	var shown model.Section
	if sec.Shown != nil {
		shown = *sec.Shown
	}
	title = sec.Title
	if shown.Title != "" {
		title = shown.Title
	}
	for i, line := range sec.Lines {
		if i < len(shown.Lines) && shown.Lines[i] != "" {
			line = shown.Lines[i]
		}
		lines = append(lines, p.masked(line))
	}
	return p.masked(title), lines
}

// wouldWrite is what the plan would write, a line a file, for the answer.
func (p Plan) wouldWrite(made model.Plan) []string { return p.fileRows("would ", made) }

// fileRows is a row for each file of made, the record last, after lead. Two
// files keep two rows though the names list makes them read the same.
func (p Plan) fileRows(lead string, made model.Plan) []string {
	var out []string
	for _, t := range filesOf(made) {
		out = append(out, lead+verbOf(t)+" "+p.maskedPath(t.Path))
	}
	return out
}

// filesOf is each file p writes or removes, the records last.
func filesOf(p model.Plan) []model.Target {
	if p.Record == nil {
		return p.Files
	}
	return slices.Concat(p.Files, p.Further, []model.Target{*p.Record})
}

// verbOf says what a target does to its file.
func verbOf(t model.Target) string {
	switch {
	case t.Delete:
		return "remove"
	case t.Append:
		return "append to"
	case t.Before == "":
		return "make"
	default:
		return "replace"
	}
}

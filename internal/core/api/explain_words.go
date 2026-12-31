package coreapi

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// addWords puts the project's own words in place of the rulebook's in the
// rules of out, and keeps the rulebook's beside them. The words are the
// project's, so each is masked here.
func (r *projectRead) addWords(ctx context.Context, out *model.ProjectExplained) error {
	if !slices.ContainsFunc(r.l.Pin.Changes, func(k model.PinChange) bool { return k.Sentence != "" || k.ReasonText != "" || k.Examples != nil }) {
		return nil
	}
	book, err := r.book()
	if err != nil {
		return err
	}
	// the lines of the packages' pins join the project's, as check judges them;
	// with no path asked, they may not be read yet
	l := r.l.WithPackages(r.l.Packages)
	if len(l.Packages) == 0 {
		if _, l, err = verifyUnits(ctx, r.p, r.l, r.ask, book); err != nil {
			return err
		}
	}
	words, err := wordedBy(l.PinPath, l.Pin, book, dateOf(r.ask.Today))
	if err != nil {
		return err
	}
	say := loginsThen(r.names.Mask)
	if out.Says != nil {
		wordedText(out.Says, words[out.Says.Rule], say)
		if err := r.ownExample(ctx, out.Says, book, words[out.Says.Rule].Examples, say); err != nil {
			return err
		}
	}
	for i := range out.Rules {
		row := &out.Rules[i]
		if k := words[row.Rule]; k.Sentence != "" {
			row.Rulebook = &model.RulebookWords{Statement: row.Statement}
			row.Statement = say(k.Sentence)
		}
	}
	return nil
}

// wordedText gives t the words of k as say has them.
func wordedText(t *model.RuleText, k model.PinChange, say func(string) string) {
	if k.Sentence == "" && k.ReasonText == "" {
		return
	}
	old := model.RulebookWords{}
	if k.Sentence != "" {
		old.Statement, t.Statement = t.Statement, say(k.Sentence)
	}
	if k.ReasonText != "" {
		old.Reasoning, t.Reasoning = t.Reasoning, &model.Reasoning{Definition: say(k.ReasonText)}
	}
	t.Rulebook = &old
}

// ownExample gives t the project's examples in place of the rulebook's pair of
// their language, as say has them, and says which of the rulebook's files they
// stand for and which stay. Examples that cannot stand change nothing.
func (r *projectRead) ownExample(ctx context.Context, t *model.RuleText, book model.Book, examples *model.PinExamples, say func(string) string) error {
	i := slices.IndexFunc(book.Rules, func(rule model.Rule) bool { return rule.ID == t.Rule })
	if examples == nil || i < 0 {
		return nil
	}
	release, pairs, _, err := ownOf{r.p, r.l, r.ask.OpenHistory}.replaced(ctx, say, projectExamples(r.l), book.Rules[i:i+1], map[model.RuleID]model.PinExamples{t.Rule: *examples})
	if err != nil {
		return err
	}
	var old model.RulebookWords
	var shown *model.RulePair
	// the release writes the rule under its own id
	_, local := projectExamples(r.l)(t.Rule)
	for n, pair := range pairs {
		was := release[n]
		at := fmt.Sprintf("%s/%s/%d/", proof.PairsDir, local, was.Number)
		switch {
		case pair.Own == nil:
			old.Stay = append(old.Stay, at+was.Good.Name, at+was.Bad.Name)
		case shown == nil:
			old.Examples = &model.PinExamples{Good: at + was.Good.Name, Bad: at + was.Bad.Name}
			shown = &model.RulePair{
				Number: pair.Number,
				Good:   model.PairText{File: say(examples.Good), Text: say(string(pair.Good.Data))},
				Bad:    model.PairText{File: say(examples.Bad), Text: say(string(pair.Bad.Data))},
			}
		}
	}
	if shown == nil {
		return nil
	}
	if t.Rulebook != nil {
		old.Statement, old.Reasoning = t.Rulebook.Statement, t.Rulebook.Reasoning
	}
	t.Pair, t.NoPair, t.Rulebook = shown, "", &old
	return nil
}

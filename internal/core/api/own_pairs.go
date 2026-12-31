package coreapi

// The project's own examples, which a line of change gives a rule in place of
// the rulebook's.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ownOf is the project whose own examples are read: l, through p, and open,
// which asks git what it tracks.
type ownOf struct {
	p    port.Ports
	l    project.Loaded
	open func() (port.History, error)
}

// reader reads the examples of the project: files of its own folder that git
// tracks, none in a project nested in it. A file git does not track may hold a
// secret, and what is read here is written into files the project commits, so
// where git cannot be asked none is read. A reason names a path as say has it.
func (o ownOf) reader(ctx context.Context, say func(string) string) proof.Own {
	index := sync.OnceValues(func() ([]model.Entry, error) {
		h, err := historyOf(o.open)
		if err != nil {
			return nil, err
		}
		return indexFiles(ctx, h, o.l.Root)
	})
	shown := func(s string) string { return model.Shown(say(s)) }
	return proof.Own{Tree: o.p.Tree, Root: o.l.Root, Folder: o.l.Folder, Say: say, Barred: func(file string) string {
		at := path.Join(o.l.Folder, file)
		nested := project.NestedAbove(o.p.Tree, o.p.FileNames, o.l, path.Dir(at))
		if len(nested.Projects) > 0 {
			return "lies in " + shown(nested.Projects[0]) + ", a project of its own"
		}
		entries, err := index()
		if err != nil {
			return "is not read, as git cannot be asked whether it tracks it"
		}
		if slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == at }) {
			return ""
		}
		if i := slices.IndexFunc(entries, func(e model.Entry) bool { return sameNames(e.Path, at) }); i >= 0 {
			return "differs by case alone from " + shown(entries[i].Path) + ", which git tracks"
		}
		switch _, err := o.p.Tree.Stat(o.l.Root, at); {
		case errors.Is(err, fs.ErrNotExist):
			return "is not there"
		case errors.Is(err, port.ErrLinked):
			return "is a link, or lies behind one"
		}
		return "is not tracked: add it to git"
	}}
}

// ownExamples are the examples worded's lines give, by rule.
func ownExamples(worded map[model.RuleID]model.PinChange) map[model.RuleID]model.PinExamples {
	out := map[model.RuleID]model.PinExamples{}
	for id, k := range worded {
		if k.Examples != nil {
			out[id] = *k.Examples
		}
	}
	return out
}

// withOwnPairs is inner, which reads the pairs where finds them, with
// the project's examples in their place where they stand. A rule whose
// examples cannot stand keeps the release's. The project's paths and code are
// said as said has its words said.
func (said AgentSaid) withOwnPairs(ctx context.Context, of ownOf, where examplesOf, book model.Book, day string, inner pairsFunc) (pairsFunc, error) {
	inner = shownPairs(book.Rules, inner)
	worded, err := wordedBy(of.l.PinPath, of.l.Pin, book, day)
	if err != nil {
		return nil, err
	}
	examples := ownExamples(worded)
	if len(examples) == 0 {
		return inner, nil
	}
	_, pairs, _, err := of.replaced(ctx, said.say, where, book.Rules, examples)
	if err != nil {
		return nil, err
	}
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		for _, pair := range pairs {
			if pair.Rule == id && pair.Number == n && pair.Own != nil {
				return &model.RulePair{
					Number: n,
					Good:   model.PairText{File: said.say(pair.Own.Good), Text: said.say(string(pair.Good.Data))},
					Bad:    model.PairText{File: said.say(pair.Own.Bad), Text: said.say(string(pair.Bad.Data))},
				}, nil
			}
		}
		return inner(id, n)
	}, nil
}

// shownPairs is inner with no pair of a rule of rules whose texts are held:
// a pair is read from the release's files, which no shown book covers.
func shownPairs(rules []model.Rule, inner pairsFunc) pairsFunc {
	return func(id model.RuleID, n int) (*model.RulePair, error) {
		if slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == id && r.Held }) {
			return nil, nil
		}
		return inner(id, n)
	}
}

// ownExampleChecks adds to out a finding for each line of l's change whose
// examples cannot stand in place of the release's, its words as mask has them.
func ownExampleChecks(ctx context.Context, of ownOf, book model.Book, day string, mask func(string) string, out model.ProjectCheck) (model.ProjectCheck, error) {
	l := of.l
	worded, err := wordedBy(l.PinPath, l.Pin, book, day)
	if err != nil {
		return out, err
	}
	_, _, findings, err := of.replaced(ctx, mask, projectExamples(l), book.Rules, ownExamples(worded))
	if err != nil {
		return out, err
	}
	for _, f := range findings {
		entity := "change of " + mask(string(f.Rule))
		out.Findings = append(out.Findings, gateFinding(model.GateExemption, entity, l.PinPath, worded[f.Rule].Line,
			mask(entity+": "+f.Msg+": the release's examples hold until it is mended"), "mend the examples the line names in "+l.PinPath+", or take them out of the line"))
	}
	return out, nil
}

// replaced are the pairs, read where of finds them, of the rules examples
// names, as the release has them and with the project's in their place, and why
// each rule whose examples cannot stand keeps the release's.
func (o ownOf) replaced(ctx context.Context, say func(string) string, of examplesOf, book []model.Rule, examples map[model.RuleID]model.PinExamples) (release, pairs []proof.Pair, findings []proof.Finding, err error) {
	if len(examples) == 0 {
		return nil, nil, nil, nil
	}
	var rules []model.Rule
	for _, r := range book {
		if _, ok := examples[r.ID]; ok {
			rules = append(rules, r)
		}
	}
	loaded, err := loadPairs(o.p, say, of, rules)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load the proof pairs: %w", err)
	}
	pairs, findings, err = o.reader(ctx, say).Replace(loaded.Pairs, examples)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read the project's examples: %w", err)
	}
	return loaded.Pairs, pairs, findings, nil
}

package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// What the project check compares with the merge base: the project's file sets
// and its own checks.

// baseRules is what the two comparisons ask of the rules and the names list.
type baseRules struct {
	book model.Book
	seat func(string) project.Seat
	// bare is seat without the project's own file sets.
	bare func(string) project.Seat
	list NameList
	// names is what the words of the project's own checks are said through.
	names *format.Names
}

// inForce is whether a set of the rule id is held here.
func (b baseRules) inForce(l project.Loaded, id string) bool {
	part, _, _ := strings.Cut(id, ".")
	return slices.Contains(l.Pin.Parts(), part) && slices.ContainsFunc(b.book.Rules, func(r model.Rule) bool {
		return string(r.ID) == id && (r.Status == model.Active || r.Status == model.Trial)
	})
}

// wentOut is the line for an entry taken out whose rule is not in force now:
// gragas reads no rules of the merge base, so it cannot say it was then.
func wentOut(what, rule, did string) model.NotChecked {
	return model.NotChecked{Msg: what + " for " + rule + " was " + did + " since the merge base; the rule is not in force here now, and whether it was then was not checked"}
}

// baseChecks holds the layout file and the checks file to the merge base's.
// Where a base ref is named and no merge base is found, one line says so for
// both and for the project's tags (scopeBaseChecks), also with neither file
// there: without the base nobody can say that none was taken out.
func baseChecks(ctx context.Context, l project.Loaded, rules baseRules, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	out = lockBaseChecks(ctx, l, rules.list, ask, out)
	out = placesBaseChecks(ctx, l, rules, ask, out)
	if ask.BaseRef != "" {
		if _, _, why := mergeBase(ctx, l, ask); why != "" {
			return unbased(rules.list, why, out)
		}
	}
	if ask.Files.Layout == "" && ask.Files.Checks == "" {
		return out
	}
	out = layoutBaseChecks(ctx, l, rules, ask, out)
	return checksBaseChecks(ctx, l, rules, ask, out)
}

// tagsUnbased is what a row says that names the project's tags among what was
// not compared, which baseFound looks for.
const tagsUnbased = "its tags or a package's parts got fewer, since the merge base was not checked: "

// unbased says that neither file was compared, nor the tags, in the line the
// baselines gave for the same reason where there is one.
func unbased(list NameList, why string, out model.ProjectCheck) model.ProjectCheck {
	const both = "a file set or a check of the project's was taken out, or " + tagsUnbased
	for i, n := range out.NotChecked {
		if rest, ok := strings.CutPrefix(n.Msg, notCheckedGrowth); ok {
			out.NotChecked[i].Msg = "whether a baseline grew, or " + both + rest
			return out
		}
	}
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether " + both + maskName(list, why)})
	return out
}

// refusedAtBase is err, the refusal of a project file as the merge base has it,
// on a line: each login and each name of the list is hidden in what it quotes
// before that is escaped, and then in the whole.
func refusedAtBase(list NameList, err error) string {
	say := loginsThen(func(text string) string { return maskName(list, text) })
	quotes, _ := apart(err)
	for _, q := range quotes {
		q.Mask(say)
	}
	return model.Shown(say(err.Error()))
}

// noSuchRef starts mergeBase's answer for a base ref this clone does not have,
// which baseFix reads.
const noSuchRef = "no merge base, for this clone has no ref "

// mergeBase is the history and the merge base of HEAD and the base ref, or why
// there is none.
func mergeBase(ctx context.Context, l project.Loaded, ask ProjectAsk) (h port.History, base, why string) {
	h, base, why, err := askBase(ctx, l, ask)
	if err != nil { // why says it too
		return nil, "", why
	}
	return h, base, why
}

// askBase is mergeBase, with the error of a history that is there and failed to
// be read for it, nil where there is no merge base to ask.
func askBase(ctx context.Context, l project.Loaded, ask ProjectAsk) (h port.History, base, why string, failed error) {
	if ask.OpenHistory == nil {
		return nil, "", "this build reads no git history", nil
	}
	if ask.BaseRef == "" {
		return nil, "", "no base ref is named: set " + BaseRefKey + " in the settings file, or " + BaseRefVar, nil
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return nil, "", "the history could not be opened: " + err.Error(), nil
	}
	base, err = h.Base(ctx, l.Root, ask.BaseRef, "HEAD")
	if err != nil {
		if errors.Is(err, port.ErrNoRev) {
			return nil, "", noSuchRef + ask.BaseRef + ": " + err.Error(), nil
		}
		if !errors.Is(err, port.ErrNoBase) {
			failed = err
		}
		return nil, "", "no merge base of " + ask.BaseRef + " and HEAD: " + err.Error(), failed
	}
	return h, base, "", nil
}

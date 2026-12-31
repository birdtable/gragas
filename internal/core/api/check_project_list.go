package coreapi

// gragas check --list: each rule once, with the state the holds are counted by.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// listedRules are the rows of the list, nil where a tool could not be asked:
// then no state is known, as no record is written.
func listedRules(l project.Loaded, from holdsFrom) ([]model.ListedRule, error) {
	if from.refused != "" || len(from.unopened) > 0 {
		return nil, nil
	}
	differences, err := pinDifferences(l, from.book, from)
	if err != nil {
		return nil, err
	}
	skips := project.LineSkips(project.TakeOf(l.Pin, from.book.Rules), l.Pin.Skips, from.book.Rules)
	waiting := waitingPlaces(from.book, l.Pin.Places)
	out := project.ListRules(from.book.Rules, project.Listing{
		Applies: func(r model.Rule) bool {
			return slices.ContainsFunc(from.units, func(u unit) bool {
				return u.scope.Applies(r).Verdict == project.InScope
			})
		},
		NotHeld:  notHeldIn(from),
		Recorded: proof.IsRecorded,
		Waits: func(id model.RuleID, b model.Binding) []string {
			return waiting[waitingBinding{string(id), b.Tool, b.Key}]
		},
		LeftOut: func(id model.RuleID) bool { return leftOutForGood(skips, id) },
		Parts:   l.Pin.Parts(),
	})
	owned := project.OwnDifferences(from.own, from.mask)
	for i := range out {
		out[i].From = ruleFrom(from.book, out[i].Rule)
		out[i].Differences = append(differences(out[i].Rule), owned[out[i].Rule]...)
	}
	return listedOwn(out, l.Pin.Name, from), nil
}

// waitingPlaces are the places each binding of book waits for, as status says
// them; none where the pin's places are refused.
func waitingPlaces(book model.Book, pinned map[string]any) map[waitingBinding][]string {
	out := map[waitingBinding][]string{}
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return out
	}
	for _, rule := range book.Rules {
		f.filledFor(rule, func(bd model.Binding, filled link.Filled, err error) {
			if err == nil && len(filled.Waits) > 0 {
				out[waitingBinding{string(rule.ID), bd.Tool, bd.Key}] = filled.Waits
			}
		})
	}
	return out
}

// differencesOn are the pin's skip lines of rule that stand on the check's day.
func differencesOn(rule model.RuleID, skips []model.Skip, from holdsFrom) []model.RuleDifference {
	var out []model.RuleDifference
	for _, s := range skips {
		if s.Lift || s.Rule != string(rule) || s.Until != "" && (from.date == "" || s.Until < from.date) {
			continue
		}
		kind := model.DiffLeftOut
		if s.Until != "" {
			kind = model.DiffWaived
		}
		folders := s.In
		if len(folders) == 0 {
			folders = []string{"."}
		}
		for _, f := range folders {
			out = append(out, model.RuleDifference{
				Package: from.mask(s.Package), Lifted: from.mask(strings.Join(s.Except, ", ")),
				Kind: kind, Path: from.mask(strings.TrimSpace(f)), Reason: from.mask(s.Reason), Owner: from.mask(s.Owner),
				ApprovedBy: from.mask(s.ApprovedBy), Until: s.Until,
			})
		}
	}
	return out
}

// ruleFrom is the rulebook id is taken from: the first of the pin's rulebooks
// that has it where the pin lists several, else book itself.
func ruleFrom(book model.Book, id model.RuleID) string {
	i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == id })
	if i >= 0 && len(book.Rules[i].Books) > 0 && book.Rules[i].Books[0] != book.Identity.Name {
		return book.Rules[i].Books[0]
	}
	return book.Identity.Name
}

// RulesDocument is the document check --list answers with under --json.
func RulesDocument(p model.ProjectCheck) ([]byte, error) {
	doc, err := contract.EncodeRules(p.PinRulebook, p.PinVersion, p.ListedSince, p.Listed)
	if err != nil {
		return nil, fmt.Errorf("write the answer: %w", err)
	}
	return doc, nil
}

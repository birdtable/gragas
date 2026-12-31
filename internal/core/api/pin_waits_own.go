package coreapi

// The project's own values where a rule waits.

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// ownAlone is e as mine, the own rules' bindings at it, set it with no other.
func ownAlone(e plugin.BuildEntry, mine []model.Binding) (plugin.BuildEntry, error) {
	s := plugin.Severity(loudest(model.SeverityOff, mine))
	e.Severity, e.Off = &s, nil
	var err error
	if e.Value, err = canonOrNone(ownValue(mine)); err != nil {
		return e, err
	}
	e.Options, err = canonOrNone(optionsOrNone(ownOptions(nil, mine)))
	return e, err
}

// ownAt are the bindings of the own rules of e at its key of tool that set it:
// those of the active ones, and of the trial ones where e is a trial.
func ownAt(own map[model.RuleID][]model.Binding, onTrial map[model.RuleID]bool, tool string, e plugin.BuildEntry) []model.Binding {
	var out []model.Binding
	for _, rule := range e.Rules {
		if onTrial[model.RuleID(rule)] && !e.Trial {
			continue
		}
		for _, b := range own[model.RuleID(rule)] {
			if b.Tool == tool && b.Key == e.Key && string(b.Target) == string(e.Target) {
				out = append(out, b)
			}
		}
	}
	return out
}

// loudest is the loudest of held and the severities of mine.
func loudest(held model.Severity, mine []model.Binding) model.Severity {
	order := []model.Severity{model.SeverityOff, model.SeverityInfo, model.SeverityWarning, model.SeverityError}
	for _, b := range mine {
		if slices.Index(order, b.Severity) > slices.Index(order, held) {
			held = b.Severity
		}
	}
	return held
}

// ownValue is the value mine, the own rules' bindings of one entry, set, nil
// for none. Bindings that joined hold equal values.
func ownValue(mine []model.Binding) any {
	for _, b := range mine {
		if b.Value != nil {
			return b.Value
		}
	}
	return nil
}

// ownOptions is the options of an entry as mine, the own rules' bindings at it,
// set them over held, joined as the linker joins (link.JoinOptions): the keys
// are the own rules', an option stands whole, and only the object of one its
// binding's MembersAdd names gets the held members beside the own ones, an own
// member first, and an object empty on either side the own one whole.
func ownOptions(held map[string]any, mine []model.Binding) map[string]any {
	out := map[string]any{}
	for _, b := range mine {
		for k, v := range b.Options {
			before, ok := out[k]
			if !ok {
				before = held[k]
			}
			from, fromObject := ordered.Plain(before).(map[string]any)
			own, ownObject := ordered.Plain(v).(map[string]any)
			// an empty object may ban everything, so it joins no filled one
			if !slices.Contains(b.MembersAdd, k) || !fromObject || !ownObject || len(from) == 0 || len(own) == 0 {
				out[k] = v
				continue
			}
			joined := maps.Clone(from)
			maps.Copy(joined, own)
			out[k] = joined
		}
	}
	return out
}

// optionsOrNone is options, nil where it holds no key.
func optionsOrNone(options map[string]any) any {
	if len(options) == 0 {
		return nil
	}
	return options
}

// canonOrNone is v as a plugin is given it, nil for none.
func canonOrNone(v any) (canon.Value, error) {
	if v == nil {
		return nil, nil
	}
	c, err := link.Canon(v)
	if err != nil {
		return nil, fmt.Errorf("canon: %w", err)
	}
	return c, nil
}

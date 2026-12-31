package coreapi

// The sections of a base's plan, and the rulebook.json a yes writes.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pinedit"
	"github.com/birdtable/gragas/internal/port"
)

// baseMoveSections are the plan's sections of move: first what is withdrawn of
// versions, then the rules and layers, the rulebook's lines and those to take out.
func baseMoveSections(move project.BaseMove, layers []string, list release.Withdrawn, versions []string, say func(string) string) []model.Section {
	var notices []string
	for _, v := range versions {
		if e, out := release.Listed(list, v); out {
			notices = append(notices, "release "+say(v)+" is withdrawn on "+say(e.Date)+": "+release.Shown(say(e.Reason)))
		}
	}
	var out []model.Section
	for _, s := range []model.Section{
		{Title: baseMoveNotices, Lines: notices},
		{Title: baseMoveRules, Lines: baseMoveLines(move.Rules, layers)},
		{Title: baseMoveOwn, Lines: move.Own},
		{Title: baseMoveOpen, Lines: move.Open},
	} {
		if s.Title == baseMoveRules || len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// layerMoves are the layers below the base that another release of it stands
// on, by the rows each release holds.
func layerMoves(old, now []model.Base, say func(string) string) []string {
	var out []string
	at := func(rows []model.Base, name string) (string, bool) {
		i := slices.IndexFunc(rows, func(b model.Base) bool { return b.Name == name })
		if i < 0 {
			return "", false
		}
		return rows[i].Version, true
	}
	for _, b := range now {
		was, ok := at(old, b.Name)
		switch {
		case !ok:
			out = append(out, "layer "+say(b.Name)+": added at "+say(b.Version))
		case was != b.Version:
			out = append(out, "layer "+say(b.Name)+": "+say(was)+" to "+say(b.Version))
		}
	}
	for _, b := range old {
		if _, ok := at(now, b.Name); !ok {
			out = append(out, "layer "+say(b.Name)+": gone")
		}
	}
	return out
}

func baseMoveLines(rules, layers []string) []string {
	out := append(slices.Clone(layers), rules...)
	if len(out) == 0 {
		return []string{"no rule changes"}
	}
	return out
}

// movedBase is data, the rulebook.json at file, with the base at version and
// hash, every other byte as it was.
func movedBase(p port.Ports, file string, data []byte, version, hash string) ([]byte, error) {
	judge := func(text []byte) error {
		if _, err := project.ParseBaseLines(p.FileNames, file, text); err != nil {
			return fmt.Errorf("read the lines on the base: %w", err)
		}
		return nil
	}
	out := data
	for _, m := range []struct{ name, value string }{{"version", version}, {"fingerprint", hash}} {
		value, err := json.Marshal(m.value)
		if err != nil {
			return nil, fmt.Errorf("write base.%s: %w", m.name, err)
		}
		if out, err = pinedit.Set(out, "/base", m.name, value, judge); err != nil {
			return nil, fmt.Errorf("write base.%s: %w", m.name, err)
		}
	}
	if !strings.Contains(string(out), hash) {
		return nil, errors.New("the new fingerprint did not reach the file")
	}
	return out, nil
}

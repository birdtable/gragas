package coreapi

// The files of a rulebook on a base, as one rulebook: the base's, with the
// rulebook's lines applied to its rules, and the rulebook's own. A release over
// a base holds them so, and every reader reads it as any rulebook.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// baseCompose is what the two sets of files are composed over.
type baseCompose struct {
	// at is the base the rulebook names, and below are its own bases.
	at    model.Base
	below []model.Base
	// kept and diffs are what project.OverBase said of the base's rules.
	kept  []model.Rule
	diffs []project.BaseDifference
}

// files are the files of the rulebook own holds, over those base holds, each by
// its path in a rulebook's folder. A file of both that is no table is refused
// where the two differ.
func (c baseCompose) files(own, base map[string][]byte) (map[string][]byte, error) {
	out := maps.Clone(own)
	for _, name := range slices.Sorted(maps.Keys(base)) {
		data := base[name]
		mine, both := own[name]
		switch {
		case name == format.RulebookFile || name == format.HistoryFile:
			// the rulebook's own identity and past
		case format.RuleFile("", name):
			over, err := overBaseLines(name, data, c.at.Name, c.kept, c.diffs)
			if err != nil {
				return nil, err
			}
			if len(over) > 0 {
				out[name] = appendLines(mine, over)
			}
		// a pair file is an example, whatever its name ends in
		case path.Ext(name) == ".jsonl" && !strings.HasPrefix(name, proof.PairsDir+"/"):
			over := c.ofKept(data)
			if len(over) > 0 || len(mine) > 0 {
				// own lines first, so a finding names the line the person wrote
				out[name] = appendLines(mine, linesNotIn(over, mine))
			}
		case both && !bytes.Equal(mine, data):
			return nil, fmt.Errorf("the rulebook and its base %s each hold %s, and the two differ: a release holds one", c.at.Name, name)
		default:
			out[name] = data
		}
	}
	identity, err := c.identity(own[format.RulebookFile])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", format.RulebookFile, err)
	}
	out[format.RulebookFile] = identity
	return out, nil
}

// ofKept are the lines of data, a base's table, but those that name a rule of
// the base the rulebook leaves out.
func (c baseCompose) ofKept(data []byte) []byte {
	var out []byte
	for _, line := range fileLines(data) {
		var r struct {
			Rule    model.RuleID `json:"rule_id"`
			Related model.RuleID `json:"related_rule_id"`
		}
		if json.Unmarshal(line, &r) != nil || (r.Rule == "" || keptName(c.kept, r.Rule)) && (r.Related == "" || keptName(c.kept, r.Related)) {
			out = append(out, line...)
		}
	}
	return out
}

// identity is rulebook.json, data, listing every layer below the rulebook: the
// base's bases, then the base itself.
func (c baseCompose) identity(data []byte) ([]byte, error) {
	row, err := rulebookObject(data)
	if err != nil {
		return nil, err
	}
	chain := append(slices.Clone(c.below), c.at)
	own, named := row["name"].(canon.String)
	if !named {
		return nil, errors.New("it has no name")
	}
	if err := wholeChain(string(own), chain); err != nil {
		return nil, err
	}
	layers := canon.Array{}
	for _, b := range chain {
		layer, err := layerRow(b)
		if err != nil {
			return nil, err
		}
		layers = append(layers, layer)
	}
	row["bases"] = layers
	out, err := canon.Encode(row, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write it with its bases: %w", err)
	}
	return out, nil
}

// layerRow is the row of bases for b: which release it is, and what it locks,
// allows and requires.
func layerRow(b model.Base) (canon.Value, error) {
	b.Source, b.Publishers = "", nil
	data, err := json.Marshal(b)
	if err == nil {
		var out canon.Value
		if out, err = canon.Decode(data); err == nil {
			return out, nil
		}
	}
	return nil, fmt.Errorf("write the layer %s: %w", model.Shown(b.Name), err)
}

// mostBases is how many rulebooks a rulebook may stand on, so that eight are
// combined at most.
const mostBases = 7

// wholeChain refuses bases, the layers below the rulebook own, where a name is
// in it twice, own's among them, or there are more than a release combines.
func wholeChain(own string, bases []model.Base) error {
	if len(bases) > mostBases {
		return fmt.Errorf("the rulebook would stand on %d rulebooks, and a release combines %d at most, itself among them", len(bases), mostBases+1)
	}
	seen := map[string]bool{own: true}
	for _, b := range bases {
		if seen[b.Name] {
			return fmt.Errorf("the rulebook %s would be combined twice: a rulebook stands on each rulebook once, and never on itself", model.Shown(b.Name))
		}
		seen[b.Name] = true
	}
	return nil
}

// appendLines is the lines of first followed by those of then.
func appendLines(first, then []byte) []byte {
	out := bytes.Clone(first)
	if len(out) > 0 && len(then) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, then...)
}

// linesNotIn are the lines of data that held has no line alike, so a row both
// layers write alike stands once. Two rows under one key that differ both stay,
// and the load refuses them.
func linesNotIn(data, held []byte) []byte {
	seen := map[string]bool{}
	for _, line := range fileLines(held) {
		seen[sameRow(line)] = true
	}
	var out []byte
	for _, line := range fileLines(data) {
		if !seen[sameRow(line)] {
			out = append(out, line...)
		}
	}
	return out
}

// sameRow is a table file's line in one form, whatever the order of its
// members.
func sameRow(line []byte) string {
	v, err := canon.Decode(bytes.TrimSpace(line))
	if err != nil {
		return string(line)
	}
	out, err := canon.Encode(v, canon.Line)
	if err != nil {
		return string(line)
	}
	return string(out)
}

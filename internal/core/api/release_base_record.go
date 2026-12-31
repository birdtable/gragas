package coreapi

// differences.json of a release over a base (docs/spec.md S4): each rule that
// differs from a base, with the rulebook whose lines made it differ. The rows
// of the layers below are kept, so whoever follows the release sees why any of
// them left a rule out or changed it.

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// folderDifferences is the file of a release over a base that holds them.
const folderDifferences = "differences.json"

// differences is what it holds.
type differences struct {
	Differences []differenceRow `json:"differences"`
}

// differenceRow is one row of it.
type differenceRow struct {
	Rulebook string `json:"rulebook"`
	Rule     string `json:"rule"`
	Kind     string `json:"kind"`
	Tool     string `json:"tool,omitempty"`
	Key      string `json:"key,omitempty"`
	Was      any    `json:"was,omitempty"`
	Is       any    `json:"is,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// ProvenAt is the value the rule's examples held at, where not at Is.
	ProvenAt any `json:"proven_at,omitempty"`
}

// baseRows are the rows of the release got of a base, none where it stands on
// none.
func baseRows(p port.Ports, got *pinnedRelease) ([]differenceRow, error) {
	var file differences
	i := slices.IndexFunc(got.held.List.Files, func(e release.Entry) bool { return e.Path == folderDifferences })
	if i < 0 {
		return nil, nil
	}
	tree := &heldTree{Tree: p.Tree, root: got.held.Root, sum: map[string]string{folderDifferences: got.held.List.Files[i].Digest}}
	data, err := tree.Read(got.held.Root, folderDifferences)
	if tree.refused != nil {
		return nil, tree.refused
	}
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s of the base: %w", folderDifferences, err)
	}
	return file.Differences, nil
}

// differenceRows are the rows of the base, then those of diffs, the lines of
// the rulebook own.
func differenceRows(below []differenceRow, own string, diffs []project.BaseDifference) []differenceRow {
	out := append([]differenceRow{}, below...)
	for _, d := range diffs {
		out = append(out, differenceRow{Rulebook: own, Rule: string(d.Rule), Kind: d.Kind,
			Tool: d.Tool, Key: d.Key, Was: d.Was, Is: d.Is, Reason: d.Reason})
	}
	return out
}

// differencesFile is that file holding rows, those of the rulebook own saying
// of a setting of proven the value it was proven at.
func differencesFile(rows []differenceRow, own string, proven map[baseSetting]any) ([]byte, error) {
	file := differences{Differences: slices.Clone(rows)}
	for i, r := range file.Differences {
		if r.Rulebook == own && r.Kind == project.DiffValue {
			file.Differences[i].ProvenAt = proven[baseSetting{model.RuleID(r.Rule), r.Tool, r.Key}]
		}
	}
	data, err := json.Marshal(file)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", folderDifferences, err)
	}
	v, err := canon.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", folderDifferences, err)
	}
	out, err := canon.Encode(v, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", folderDifferences, err)
	}
	return out, nil
}

// released are the files a release over the base holds beside the rulebook's:
// those of the taken checks, and the differences. None on no base.
func (c takenCode) released(proven map[baseSetting]any) ([]model.File, error) {
	if c.differ == nil {
		return c.files, nil
	}
	data, err := differencesFile(c.differ, c.own, proven)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(c.files), model.File{Path: folderDifferences, Data: data}), nil
}

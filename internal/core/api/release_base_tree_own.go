package coreapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// baseOwnLines are the ids and aliases of the rule lines in files, the
// rulebook's own. One that claims what only a release over a base writes is
// refused. A line that is none is left to the load, which says why.
func baseOwnLines(files map[string][]byte) ([]model.Rule, error) {
	var out []model.Rule
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !format.RuleFile("", name) {
			continue
		}
		for _, line := range fileLines(files[name]) {
			var r struct {
				ID      model.RuleID    `json:"id"`
				Aliases []model.RuleID  `json:"aliases"`
				From    json.RawMessage `json:"from"`
				Level   json.RawMessage `json:"level"`
			}
			if json.Unmarshal(line, &r) != nil {
				continue
			}
			if r.From != nil || r.Level != nil {
				return nil, fmt.Errorf("%s: the rule %s holds from or level, which a release over a base writes: take them off its line", name, model.Shown(string(r.ID)))
			}
			out = append(out, model.Rule{ID: r.ID, Aliases: r.Aliases})
		}
	}
	return out, nil
}

// releaseFiles are the book files of the release got, each held to the digest
// its list gives.
func releaseFiles(p port.Ports, got *pinnedRelease) (map[string][]byte, error) {
	tree := got.tree(p)
	var out map[string][]byte
	paths, err := format.ReleaseBookFiles(tree, got.held.Root, standingTables())
	if err == nil {
		out, err = bookData(tree, got.held.Root, "", paths)
	}
	if tree.refused != nil {
		return nil, tree.refused
	}
	return out, err
}

// basePairs are the proof pairs the release got holds of the rules kept of it,
// which the release over it proves them with.
func basePairs(p port.Ports, got *pinnedRelease, kept []model.Rule) (map[string][]byte, error) {
	var paths []string
	for _, e := range got.held.List.Files {
		rest, under := format.Below(proof.PairsDir, e.Path)
		if rule, _, in := strings.Cut(rest, "/"); under && in && keptName(kept, model.RuleID(rule)) {
			paths = append(paths, e.Path)
		}
	}
	tree := got.tree(p)
	out, err := bookData(tree, got.held.Root, "", paths)
	if tree.refused != nil {
		return nil, tree.refused
	}
	return out, err
}

// tree reads the files of the release got, each held to the digest its list
// gives.
func (got *pinnedRelease) tree(p port.Ports) *heldTree {
	sum := map[string]string{}
	for _, e := range got.held.List.Files {
		sum[e.Path] = e.Digest
	}
	return &heldTree{Tree: p.Tree, root: got.held.Root, sum: sum}
}

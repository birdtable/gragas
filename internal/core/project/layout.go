package project

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// LayoutFormat is the layout file's own version.
const LayoutFormat = 1

// maxLayoutFile is the longest layout file read, in bytes.
const maxLayoutFile = 1 << 20

// ParseLayout reads a project's layout file: its list of sets, each with the
// rule it is of. What a set may say is judged where it is held to.
func ParseLayout(file string, data []byte) (model.ProjectLayout, error) {
	var out model.ProjectLayout
	members, err := readFile(file, "the layout file", LayoutFormat, data, &out)
	if err != nil {
		return model.ProjectLayout{}, err
	}
	c := &faults{file: file}
	if members["sets"] == nil {
		c.fail("", "has no sets: write it")
	}
	for i, s := range out.Sets {
		c.str(named("set of", s.Rule, i), "rule", s.Rule)
	}
	if c.err != nil {
		return model.ProjectLayout{}, c.err
	}
	out.Sets = some(out.Sets)
	return out, nil
}

// BoundSets is the sets a rule's layout binding writes as its value. A set
// written there takes its rule from the binding and names none.
func BoundSets(value any) ([]model.FolderSet, error) {
	if value == nil {
		return nil, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("its value cannot be read: %w", err)
	}
	var out []model.FolderSet
	if err := json.Unmarshal(data, &out, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("its value is no list of sets: %w", err)
	}
	if slices.ContainsFunc(out, func(s model.FolderSet) bool { return s.Rule != "" }) {
		return nil, errors.New("a set of its binding names a rule")
	}
	return out, nil
}

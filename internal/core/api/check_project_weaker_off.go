package coreapi

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
)

// offAsRecorded says whether the entry of rule is off, and off is what lines,
// all values of a config that is code, record of it. A finding carries no value, so this holds only of a rule bound
// to one key, which a weaker line need not name, with every placed file of the
// tool as built.
func (c *placedCheck) offAsRecorded(rule builtEntry, lines []project.WeakerLine) bool {
	keys := slices.Compact(slices.Sorted(slices.Values(c.boundKeys[rule])))
	placed := c.built[rule.tool]
	if len(keys) != 1 || len(lines) == 0 || len(placed) == 0 {
		return false
	}
	for _, b := range placed {
		if !c.asBuilt[path.Join(c.l.Folder, b.Path())] {
			return false
		}
	}
	// a line with a number is held by its text, not by the folders it holds in
	if slices.ContainsFunc(lines, func(l project.WeakerLine) bool { return l.Text != "" || !saysOff(l.Theirs) }) {
		return false
	}
	found := false
	for _, j := range c.judgedEntries {
		if j.Tool != rule.tool || j.Rule != rule.rule || j.Key != keys[0] || j.Why == "" {
			continue
		}
		if j.Why != whyOff {
			return false
		}
		found = true
	}
	return found
}

// saysOff says whether text, the canonical form of a value, turns a rule off
// altogether: the word itself, or a setting whose severity it is and that holds
// nothing but a severity, a value and options. Any other member may limit it.
func saysOff(text string) bool {
	v, err := canon.Decode([]byte(text))
	if err != nil {
		return false
	}
	if o, ok := v.(canon.Object); ok {
		for k := range o {
			if k != "severity" && k != "value" && k != "options" {
				return false
			}
		}
		v = o["severity"]
	}
	return v == canon.String("off")
}

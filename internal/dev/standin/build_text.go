package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// builtText is the config of p: the line of each entry in by key, then
// beside. A stricter line of beside takes its entry's place, since a config
// holds a key once. A value or options of an entry are named as not done.
func builtText(in *plugin.BuildRequest, p plugin.BuildPackage, beside string, notDone func(rule, what string, folders []string)) string {
	entries := slices.Clone(p.Entries)
	slices.SortStableFunc(entries, func(x, y plugin.BuildEntry) int { return strings.Compare(x.Key, y.Key) })
	var sb strings.Builder
	if in.Mark != nil {
		sb.WriteString("# " + *in.Mark + "\n")
	}
	for _, e := range entries {
		if leftOut(e, p.Folder, in.LeftOut) {
			continue
		}
		if e.Value != nil {
			for _, rule := range e.Rules {
				notDone(rule, "value", []string{p.Folder})
			}
		}
		if e.Options != nil {
			for _, rule := range e.Rules {
				notDone(rule, "options", []string{p.Folder})
			}
		}
		if state := stateOf(e.Off, e.Severity); !stricterIn(beside, e.Key, state) {
			sb.WriteString(lineOf(e.Key, state) + "\n")
		}
	}
	sb.WriteString(beside)
	return sb.String()
}

// stricterIn is whether a line of beside gives key a stronger state than state.
func stricterIn(beside, key, state string) bool {
	return slices.ContainsFunc(strings.Split(beside, "\n"), func(l string) bool {
		e, refused := entryOf(strings.TrimSpace(l), "")
		off := !e.On
		return refused == nil && e.Key == key && strength(stateOf(&off, e.Severity)) > strength(state)
	})
}

// valuesNotDone names each level, changed and shown value of in as not done.
func valuesNotDone(in *plugin.BuildRequest, notDone func(rule, what string, folders []string)) {
	for _, l := range in.Level {
		notDone(l.Rule, "level", l.Folders)
	}
	for _, c := range in.Changed {
		notDone(c.Rule, "changed", c.Folders)
	}
	for _, c := range in.Shown {
		notDone(c.Rule, "shown", c.Folders)
	}
}

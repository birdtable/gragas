package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// builtText is the config of p: the line of each entry in by key, then
// beside. A value or options of an entry are named as not done.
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
		sb.WriteString(lineOf(e.Key, stateOf(e.Off, e.Severity)) + "\n")
	}
	sb.WriteString(beside)
	return sb.String()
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

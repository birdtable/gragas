package project

// The consumer actions of an upgrade's plan (spec 15.3, S11, S75): what the
// changelog of the release moved to says a project does about each change since
// the release its lock holds.

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// actions are the lines of the plan's consumer actions: ActionLines, or the one
// that says none is known when the release moved to ships no changelog.
func (in UpgradeInput) actions() []string {
	if in.Changelog == nil {
		return []string{"none is known: release " + in.To + " ships no changelog.json"}
	}
	return ActionLines(in.From, in.To, *in.Changelog)
}

// ActionLines are the entries of c, the changelog of the release to an upgrade
// moves to, for each release after from, the one the lock holds: a line for each
// in the changelog's order. Where the two cannot be placed among its releases
// for certain (unplaced) every entry is a line, after one that says why, so a
// plan never shows fewer than the move owes without a word.
func ActionLines(from, to string, c model.Changelog) []string {
	var out []string
	why := unplaced(from, to, c)
	if why != "" {
		out = append(out, "every entry of the changelog is shown: "+why)
	}
	for _, r := range c.Releases {
		if why == "" && model.CompareVersions(r.Version, from) <= 0 {
			continue
		}
		for _, e := range r.Entries {
			out = append(out, actionLine(r.Version, e))
		}
	}
	return out
}

// unplaced is why the releases of c after from, up to to, are not known, "" when
// they are: one of c has no version that can be ordered, two have the same,
// none is from, or to, or one is after to, which the changelog of to cannot name.
func unplaced(from, to string, c model.Changelog) string {
	seen := map[string]bool{}
	for _, r := range c.Releases {
		switch {
		case !model.VersionWhole(r.Version):
			return "it names a release " + plugin.Shown(r.Version) + ", which is no version"
		case seen[r.Version]:
			return "it names release " + r.Version + " twice"
		}
		seen[r.Version] = true
	}
	switch {
	case !seen[from]:
		return "it names no release " + plugin.Shown(from) + ", the one the lock holds"
	case !seen[to]:
		return "it names no release " + plugin.Shown(to) + ", the one the upgrade moves to"
	}
	for _, r := range c.Releases {
		if model.CompareVersions(r.Version, to) > 0 {
			return "it names release " + r.Version + ", after " + to + ", the one the upgrade moves to"
		}
	}
	return ""
}

// actionLine is e, an entry of release version, as the plan says it: what
// changed and how, the plain sentence, what a project does about it, and the
// remedy and the diff's link where it has them. Every word is the release's own,
// so it is escaped, and nothing is decided on one.
func actionLine(version string, e model.ChangelogEntry) string {
	return plugin.Shown(e.Entity) + ": " + plugin.Shown(string(e.Change)) + " in " + plugin.Shown(version) +
		labelled("; ", e.Sentence) + labelled("; to do: ", e.ConsumerAction) + labelled("; remedy: ", e.Remedy) + labelled("; diff: ", e.Diff)
}

// labelled is text after its label, "" for none.
func labelled(label, text string) string {
	if text == "" {
		return ""
	}
	return label + plugin.Shown(text)
}

package project

// The consumer actions of an upgrade's plan (spec 15.3, S11, S75): what the
// changelog of the release moved to says a project does about each change since
// the release its lock holds.

import (
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// actions are the lines of the plan's consumer actions: ActionLines, or the one
// that says none is known when the release moved to ships no changelog. left are
// the ids of the rules the plan counts and does not list.
func (in UpgradeInput) actions(left unlistedRules, say func(string) string) []string {
	if in.Changelog == nil {
		return []string{"none is known: release " + say(in.To) + " ships no changelog.json"}
	}
	return ActionLines(in.From, in.To, *in.Changelog, left, say)
}

// ActionLines are the entries of c, the changelog of the release to an upgrade
// moves to, for each release after from, the one the lock holds: a line for each
// in the changelog's order. Where the two cannot be placed among its releases
// for certain (unplaced) every entry is a line, after one that says why, so a
// plan never shows fewer than the move owes without a word. Where they can, an
// entry whose entity is one of left, whole and as the changelog has it, is
// counted in one line, the last, that names the file with all of them; a
// binding, a preset entry and checker code are no rule's id, and are shown. Each
// word is as say has it, and then escaped: a name behind an escape is not found
// any more.
func ActionLines(from, to string, c model.Changelog, left map[model.RuleID]bool, say func(string) string) []string {
	shown := func(text string) string { return plugin.Shown(say(text)) }
	var out []string
	counted := 0
	why := unplaced(from, to, c, shown)
	if why != "" {
		left = nil
		out = append(out, "every entry of the changelog is shown: "+why)
	}
	for _, r := range c.Releases {
		if why == "" && model.CompareVersions(r.Version, from) <= 0 {
			continue
		}
		for _, e := range r.Entries {
			if left[model.RuleID(e.Entity)] {
				counted++
				continue
			}
			out = append(out, actionLine(r.Version, e, say))
		}
	}
	if counted > 0 {
		out = append(out, countedLine(counted, shown(to)))
	}
	return out
}

// countedLine is the plan's line on the n actions that are for rules the plan
// does not list, with the file of release to that has all of them.
func countedLine(n int, to string) string {
	where := "; changelog.json of release " + to + " has them all"
	if n == 1 {
		return "1 action is for a rule that does not apply in this project, and is not listed" + where
	}
	return strconv.Itoa(n) + " actions are for rules that do not apply in this project, and are not listed" + where
}

// unplaced is why the releases of c after from, up to to, are not known, "" when
// they are: one of c has no version that can be ordered, two have the same,
// none is from, or to, or one is after to, which the changelog of to cannot name.
func unplaced(from, to string, c model.Changelog, shown func(string) string) string {
	seen := map[string]bool{}
	for _, r := range c.Releases {
		switch {
		case !model.VersionWhole(r.Version):
			return "it names a release " + shown(r.Version) + ", which is no version"
		case seen[r.Version]:
			return "it names release " + shown(r.Version) + " twice"
		}
		seen[r.Version] = true
	}
	switch {
	case !seen[from]:
		return "it names no release " + shown(from) + ", the one the lock holds"
	case !seen[to]:
		return "it names no release " + shown(to) + ", the one the upgrade moves to"
	}
	for _, r := range c.Releases {
		if model.CompareVersions(r.Version, to) > 0 {
			return "it names release " + shown(r.Version) + ", after " + shown(to) + ", the one the upgrade moves to"
		}
	}
	return ""
}

// actionLine is e, an entry of release version, as the plan says it: what
// changed and how, the plain sentence, what a project does about it, and the
// remedy and the diff's link where it has them. Every word is the release's own,
// so it is as say has it and then escaped, and no line's words depend on another.
func actionLine(version string, e model.ChangelogEntry, say func(string) string) string {
	shown := func(text string) string { return plugin.Shown(say(text)) }
	return plugin.Shown(SaidBy(":", e.Entity, say)) + ": " + shown(string(e.Change)) + " in " + shown(version) +
		labelled("; ", e.Sentence, shown) + labelled("; to do: ", e.ConsumerAction, shown) + labelled("; remedy: ", e.Remedy, shown) + labelled("; diff: ", e.Diff, shown)
}

// labelled is text after its label, "" for none.
func labelled(label, text string, shown func(string) string) string {
	if text == "" {
		return ""
	}
	return label + shown(text)
}

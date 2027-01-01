package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// heldFindings is what check says of one tool's config at one target: a
// finding for each rule whose entry the project switched off, loosened,
// changed or took away, and for each rule bound off that it has on. unchecked
// is what could not be judged, with why, and is never held: a side that was
// not read says nothing of any entry, and where neither was, both are said.
// bound are the entries of that tool and target (boundIn), judged the word of each of them, want what the release's own preset reads back as, got the
// project's config, file the config the findings name.
func heldFindings(tool, file string, bound []boundEntry, want, got toolConfig, exempt func(string, string) (string, bool)) (findings []audit.Finding, unchecked []string, judged []audit.Judged) {
	for _, side := range []toolConfig{want, got} {
		if side.Uncompared != "" {
			unchecked = append(unchecked, side.Uncompared)
		}
	}
	if len(unchecked) > 0 {
		for _, b := range bound {
			judged = append(judged, judgedOf(tool, b.Key, b.Rules, whyUncompared)...)
		}
		return nil, slices.Compact(unchecked), judged
	}
	bound, unbuilt, notBuilt := builtOf(tool, bound, want.Unbuilt)
	wanted, runs := slices.Clone(want.Entries), slices.Clone(got.Entries)
	entries, unchecked, judged := unwaived(tool, bound, wanted, runs, exempt)
	unchecked, judged = append(unbuilt, unchecked...), append(notBuilt, judged...)
	for _, h := range link.HeldAgainst(entries, wanted, runs) {
		if len(h.Rules) == 0 {
			continue
		}
		on := bound[slices.IndexFunc(bound, func(b boundEntry) bool { return b.Key == h.Key })].On
		missing, why := heldSaid(h, on, got)
		rules := make([]string, len(h.Rules))
		for i, r := range h.Rules {
			rules[i] = string(r)
		}
		if why != "" {
			unchecked = append(unchecked, strings.Join(rules, ", ")+": "+h.Key+": "+why)
		}
		judged = append(judged, judgedOf(tool, h.Key, h.Rules, heldWhy(h.Word, missing, why))...)
		if missing == "" {
			continue
		}
		at := file
		if own := got.FileOf[h.Key]; own != "" {
			at = own
		}
		for _, r := range rules {
			findings = append(findings, audit.Finding{Rule: r, Tool: tool, Key: h.Key, File: at, Missing: missing})
		}
	}
	return findings, unchecked, judged
}

// builtOf is bound without the keys of unbuilt, each of those said unchecked
// for its rules and judged so.
func builtOf(tool string, bound []boundEntry, unbuilt map[string]string) (built []boundEntry, unchecked []string, judged []audit.Judged) {
	for _, b := range bound {
		why, not := unbuilt[b.Key]
		if !not {
			built = append(built, b)
			continue
		}
		rules := make([]string, len(b.Rules))
		for i, r := range b.Rules {
			rules[i] = string(r)
		}
		unchecked = append(unchecked, strings.Join(rules, ", ")+": "+why)
		judged = append(judged, judgedOf(tool, b.Key, b.Rules, whyUncompared)...)
	}
	return built, unchecked, judged
}

// unwaived are the entries of bound to hold the project to, with the options
// only waived rules bring taken from wanted and runs; an entry whose options do
// not join is said unchecked and judged so.
func unwaived(tool string, bound []boundEntry, wanted, runs []plugin.Entry, exempt func(string, string) (string, bool)) (entries []link.HeldEntry, unchecked []string, judged []audit.Judged) {
	for _, b := range bound {
		drop, clash := waivedOnly(b, exempt)
		if clash != "" {
			why := "the options of the rules not waived do not join: " + clash
			unchecked = append(unchecked, b.Key+": "+why)
			judged = append(judged, judgedOf(tool, b.Key, b.Rules, whyUncompared)...)
			continue
		}
		entries = append(entries, b.HeldEntry)
		dropOptions(wanted, b.Key, drop)
		dropOptions(runs, b.Key, drop)
	}
	return entries, unchecked, judged
}

// The reasons check keeps of a binding that does not hold: gragas's own
// sentences, since what they are kept in quotes nothing of the project.
const (
	whyUncompared = "it could not be compared"
	whyNotJudged  = "a setting of it was not judged"
	whyWaived     = "waived until "
	whyOff        = "its tool entry is off"
	whyWeaker     = "its tool entry is weaker than the rulebook's rule"
	whyDiffers    = "its tool entry differs from the rulebook's rule"
	whyAbsent     = "its tool entry is not set"
	whyOn         = "its tool entry is on and the rulebook binds it off"
)

// heldWhy is the kept reason of an entry's word, from what is missing of it
// and why it was not judged; "" for an entry that is held.
func heldWhy(word link.HeldWord, missing, unjudged string) string {
	switch {
	case missing == "" && unjudged == "":
		return ""
	case missing == "":
		return whyUncompared
	}
	switch word {
	case link.HeldOff:
		return whyOff
	case link.HeldWeaker:
		return whyWeaker
	case link.HeldDiffers:
		return whyDiffers
	case link.HeldAbsent:
		return whyAbsent
	case link.HeldAsSet, link.HeldTighter:
		return whyOn
	case link.HeldNotJudged, link.HeldUnmapped:
	}
	return whyUncompared
}

// entryFiles are the files that hold the entry key: each of its rule files, for
// a tool that keeps them, else the config's file.
func entryFiles(got toolConfig, file, key string) []string {
	if in := got.FilesOf[key]; len(in) > 0 {
		return in
	}
	return []string{file}
}

// waivedIn is the live row that clears rule in every one of files, which are
// one or more: the one that expires first.
func waivedIn(exempt func(string, string) (string, bool), rule string, files []string) (until string, ok bool) {
	for _, file := range files {
		u, live := exempt(rule, file)
		if !live {
			return "", false
		}
		if until == "" || u < until {
			until = u
		}
	}
	return until, until != ""
}

// underWaiver is judged with the reason of each entry that does not hold, of a
// rule under a live waiver of every file that holds it, said as the waiver.
func underWaiver(judged []audit.Judged, got toolConfig, file string, exempt func(string, string) (string, bool)) []audit.Judged {
	for i, j := range judged {
		if until, ok := waivedIn(exempt, j.Rule, entryFiles(got, file, j.Key)); ok && j.Why != "" {
			judged[i].Why = whyWaived + until
		}
	}
	return judged
}

// judgedOf is why, as found of the entry key for each of rules.
func judgedOf(tool, key string, rules []model.RuleID, why string) []audit.Judged {
	out := make([]audit.Judged, len(rules))
	for i, r := range rules {
		out[i] = audit.Judged{Rule: string(r), Tool: tool, Key: key, Why: why}
	}
	return out
}

// heldSaid is what is missing of an entry's word, or why it was not judged;
// both "" for an entry that is held.
func heldSaid(h link.Held, on bool, got toolConfig) (missing, why string) {
	switch h.Word {
	case link.HeldOff:
		return h.Key + " is off", ""
	case link.HeldWeaker:
		return h.Key + " is weaker than the rulebook's rule", ""
	case link.HeldDiffers:
		// of an entry in two rule files the finding stands at one, so both are
		// named
		if in := got.FilesOf[h.Key]; len(in) > 1 {
			return h.Key + " differs from the rulebook's rule: " + h.Reason + ": it is in " + strings.Join(in, " and "), ""
		}
		return h.Key + " differs from the rulebook's rule: " + h.Reason, ""
	case link.HeldAbsent:
		// A file nobody read may be the one that holds it.
		if len(got.Unread) > 0 {
			return "", "it is in no file that was read, and " + strings.Join(got.Unread, "; ")
		}
		if got.Missing != "" {
			return got.Missing + ", so " + h.Key + " is not set", ""
		}
		return h.Key + " is not set", ""
	case link.HeldNotJudged:
		return "", h.Reason
	case link.HeldAsSet, link.HeldTighter:
		if !on && h.Word == link.HeldTighter {
			return h.Key + " is on, and the rulebook binds it off", ""
		}
		if got.Unsure != "" || got.Utils == "" {
			return "", got.Unsure
		}
		// the project can empty a utility the entry refers to
		for _, e := range got.Entries {
			if names := refers(e); e.Key == h.Key && len(names) > 0 {
				return "", h.Key + " refers to " + strings.Join(names, ", ") + ", which " + got.Files[0] + " may define in " + got.Utils
			}
		}
		return "", ""
	case link.HeldUnmapped:
	}
	return "", ""
}

// waivedOnly is the options of b's entry that only rules under a live waiver
// bring, which check does not ask: a tree of keys, nil at each one to drop.
// clash is the key the rules not waived do not join on.
func waivedOnly(b boundEntry, exempt func(string, string) (string, bool)) (drop map[string]any, clash string) {
	var all, rest []map[string]any
	for _, o := range b.options {
		all = append(all, o.options)
		if _, waived := exempt(string(o.rule), ""); !waived {
			rest = append(rest, o.options)
		}
	}
	if len(rest) == len(all) || len(rest) == 0 {
		return nil, ""
	}
	left, clash := link.JoinOptions(b.membersAdd, rest...)
	if clash != "" {
		return nil, clash
	}
	whole, clash := link.JoinOptions(b.membersAdd, all...)
	if clash != "" {
		return nil, ""
	}
	return notIn(whole, left), ""
}

// notIn is the keys of whole that left does not have, through its maps.
func notIn(whole, left map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range whole {
		l, there := left[k]
		if !there {
			out[k] = nil
			continue
		}
		w, isMap := v.(map[string]any)
		if m, both := l.(map[string]any); isMap && both {
			if under := notIn(w, m); len(under) > 0 {
				out[k] = under
			}
		}
	}
	return out
}

// dropOptions takes the keys of drop from the options of the entries of key.
func dropOptions(entries []plugin.Entry, key string, drop map[string]any) {
	if len(drop) == 0 {
		return
	}
	for i, e := range entries {
		if o, ok := e.Options.(canon.Object); ok && e.Key == key {
			entries[i].Options = pruned(o, drop)
		}
	}
}

// pruned is a copy of o without the keys of drop, nil when none is left.
func pruned(o canon.Object, drop map[string]any) canon.Value {
	out := canon.Object{}
	for k, v := range o {
		d, named := drop[k]
		if !named {
			out[k] = v
			continue
		}
		under, deeper := d.(map[string]any)
		if inner, ok := v.(canon.Object); ok && deeper {
			if left := pruned(inner, under); left != nil {
				out[k] = left
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

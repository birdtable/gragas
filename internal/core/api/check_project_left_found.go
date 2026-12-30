package coreapi

// What the rules that files are left out of come to: the findings and rows.

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// leftRules are the rules that configs excuse from some files, in the order of
// the configs.
func (p pluginTools) leftRules(tool string, configs []saidConfig, bindings []audit.Binding, tracked audit.TrackedFiles) []*leftRule {
	var out []*leftRule
	at := map[ruleKey]*leftRule{}
	of := func(k ruleKey) *leftRule {
		if l, ok := at[k]; ok {
			return l
		}
		soft := slices.ContainsFunc(bindings, func(b audit.Binding) bool { return b.Rule == k.rule && b.Key == k.key && b.Soft })
		at[k] = &leftRule{rule: k.rule, key: k.key, soft: soft}
		out = append(out, at[k])
		return at[k]
	}
	p.eachSaid(p.asked(tool, configs, tracked), func(k ruleKey, file string, said leftSaid) {
		of(k).add(file, said)
	})
	for _, l := range out {
		l.files, l.maybe = sortedOnce(l.files), sortedOnce(l.maybe)
	}
	return out
}

func sortedOnce(list []string) []string {
	slices.Sort(list)
	return slices.Compact(list)
}

// leftSaid is what an exception of one config says of one rule.
type leftSaid struct {
	files, maybe, others []string
	at, why              string
}

func (s leftSaid) some() bool { return len(s.files)+len(s.maybe) > 0 || s.at != "" || s.why != "" }

// add joins to l what the config file says of it.
func (l *leftRule) add(file string, said leftSaid) {
	if said.at != "" {
		l.unread, l.partly = appendNew(l.unread, said.at), appendNew(l.partly, file)
	}
	if said.why != "" {
		l.unknown, l.unknownFor = appendNew(l.unknown, said.why), appendNew(l.unknownFor, file)
	}
	if len(said.files) > 0 {
		l.files, l.leftBy = append(l.files, said.files...), appendNew(l.leftBy, file)
	}
	if len(said.maybe) > 0 {
		l.maybe, l.maybeFor = append(l.maybe, said.maybe...), appendNew(l.maybeFor, file)
		l.others = appendNew(l.others, said.others...)
	}
}

// leftOut is what the exception n of the config i leaves out of k's rule: the
// files no other config of the same target takes in, those one may take in,
// where its setting was not read whole, or why the files are not known.
func (p pluginTools) leftOut(configs []askedConfig, i, n int, k ruleKey) leftSaid {
	c := configs[i]
	if x := c.away[n].except; partly(x) {
		at := "a place it does not name"
		if x.At != nil {
			at = p.show(*x.At)
		}
		return leftSaid{at: "in " + p.show(c.file) + " at " + at}
	}
	r := c.reaches[n]
	out := leftSaid{why: r.why}
	for _, f := range r.files {
		best, may := takenNot, []string(nil)
		for _, other := range configs {
			if other.target != c.target || other.file == c.file {
				continue
			}
			t := other.takes(k, f)
			best = max(best, t)
			if t == takenMaybe {
				may = append(may, other.file)
			}
		}
		switch best {
		case takenNot:
			out.files = append(out.files, f)
		case takenMaybe:
			out.maybe, out.others = append(out.maybe, f), appendNew(out.others, may...)
		case takenOn:
		}
	}
	return out
}

// judgeLeft is what is said of the files the configs of tool leave out: one
// finding for those no config takes in; rows that fail no run for the settings
// that were not read whole and for the files another config may take in; and
// one finding of what is not known. judged of each such rule says so too.
func (p pluginTools) judgeLeft(tool string, configs []saidConfig, bindings []audit.Binding, tracked audit.TrackedFiles, got []audit.Result) {
	if len(got) == 0 {
		return
	}
	res := &got[0]
	sorted := p.sortLeft(tool, p.leftRules(tool, configs, bindings, tracked), got)
	left, unread, maybe, unknown := sorted.left, sorted.unread, sorted.maybe, sorted.unknown
	if len(left) > 0 {
		res.Findings = append(res.Findings, p.leftFinding(tool, left))
	}
	if len(unread) > 0 {
		res.NotChecked = append(res.NotChecked, audit.NotChecked{Tool: tool, Partial: true, Why: fmt.Sprintf(
			"a setting was not read whole, %s, so what it leaves out is not judged for %s",
			firstFew(ofRules(unread, func(l *leftRule) []string { return l.unread })), strings.Join(rulesLeft(unread), ", "))})
	}
	if len(maybe) > 0 {
		files := ofRules(maybe, func(l *leftRule) []string { return l.maybe })
		res.NotChecked = append(res.NotChecked, audit.NotChecked{Tool: tool, Partial: true, Why: fmt.Sprintf(
			"it is not known whether %s takes in %s, so those files are not judged for %s",
			strings.Join(p.shown(ofRules(maybe, func(l *leftRule) []string { return l.others })), ", "), firstFew(p.shown(files)), strings.Join(rulesLeft(maybe), ", "))})
	}
	if len(unknown) > 0 {
		rules := rulesLeft(unknown)
		res.Unjudged = append(res.Unjudged, oneRow(tool, unknown[0].unknownFor[0], unknown, fmt.Sprintf("%s not judged, since %s: %s",
			are(len(rules)), strings.Join(ofRules(unknown, func(l *leftRule) []string { return l.unknown }), "; "), strings.Join(rules, ", "))))
	}
}

// sortedLeft are the rules to be said, by what is said of them.
type sortedLeft struct{ left, unread, maybe, unknown []*leftRule }

// sortLeft is the rules of all that no waiver lets go, with judged saying why
// each does not hold, and res's exempt holding those a waiver does.
func (p pluginTools) sortLeft(tool string, all []*leftRule, got []audit.Result) sortedLeft {
	var out sortedLeft
	res := &got[0]
	for _, l := range all {
		// kept is whether no waiver lets go what the configs of files say
		kept := func(files []string, why string) bool {
			if len(files) == 0 {
				return false
			}
			until, waived := waivedIn(p.exempt, l.rule, files)
			if waived {
				why = whyWaived + until
			}
			sayWhy(got, tool, l, why)
			return !waived
		}
		if len(l.files) > 0 {
			p.excuse(res, tool, l, l.leftBy, "is off for "+firstFew(p.shown(l.files)))
		}
		if len(l.unknown) > 0 {
			p.excuse(res, tool, l, l.unknownFor, "is not judged: "+strings.Join(l.unknown, "; "))
		}
		if kept(l.leftBy, whyWeaker) {
			out.left = append(out.left, l)
		}
		if kept(l.unknownFor, whyNotJudged) {
			out.unknown = append(out.unknown, l)
		}
		if kept(l.partly, whyNotJudged) {
			out.unread = append(out.unread, l)
		}
		if kept(l.maybeFor, whyNotJudged) {
			out.maybe = append(out.maybe, l)
		}
	}
	return out
}

// leftFinding is the one finding of the files no config takes in with the
// rules of left on. It says that the config does not name them: a file another
// one imports may be checked all the same.
func (p pluginTools) leftFinding(tool string, left []*leftRule) audit.Finding {
	files := ofRules(left, func(l *leftRule) []string { return l.files })
	rules, file := rulesLeft(left), left[0].leftBy[0]
	on := "them"
	if len(rules) == 1 {
		on = "it"
	}
	f := oneRow(tool, file, left, fmt.Sprintf("%s off for %s, %s%s with %s on names: %s",
		are(len(rules)), firstFew(p.shown(files)), noConfigNames, path.Base(file), on, strings.Join(rules, ", ")))
	if len(rules) > 1 {
		f.Key = ""
	}
	return f
}

// noConfigNames is what the finding of left files says before the config's
// name.
const noConfigNames = "which no "

// leftFiles is whether f is that finding.
func leftFiles(f audit.Finding) bool {
	return strings.Contains(f.Missing, " off for ") && strings.Contains(f.Missing, ", "+noConfigNames)
}

// shown is each of files as it is shown.
func (p pluginTools) shown(files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = p.show(f)
	}
	return out
}

// ofRules is what of says of the rules of left, sorted, once each.
func ofRules(left []*leftRule, of func(*leftRule) []string) []string {
	var out []string
	for _, l := range left {
		out = append(out, of(l)...)
	}
	return sortedOnce(out)
}

// excuse adds l to res's exempt where its rule is waived in each of the configs
// that say it.
func (p pluginTools) excuse(res *audit.Result, tool string, l *leftRule, files []string, missing string) {
	if until, ok := waivedIn(p.exempt, l.rule, files); ok {
		f := audit.Finding{Rule: l.rule, Tool: tool, Key: l.key, File: files[0], Missing: l.key + " " + missing}
		res.Exempt = append(res.Exempt, audit.Exempt{Finding: f, Until: until})
	}
}

// sayWhy says in each config's judged why l's rule does not hold, where nothing
// said so yet.
func sayWhy(got []audit.Result, tool string, l *leftRule, why string) {
	for _, res := range got {
		for i, j := range res.Judged {
			if j.Rule == l.rule && j.Tool == tool && j.Key == l.key && j.Why == "" {
				res.Judged[i].Why = why
			}
		}
	}
}

// oneRow is one finding for the rules of left: it names a rule that fails the
// run where one of them does.
func oneRow(tool, file string, left []*leftRule, missing string) audit.Finding {
	rep := left[0]
	if i := slices.IndexFunc(left, func(l *leftRule) bool { return !l.soft }); i >= 0 {
		rep = left[i]
	}
	return audit.Finding{Rule: rep.rule, Tool: tool, Key: rep.key, File: file, Missing: missing}
}

func rulesLeft(left []*leftRule) []string {
	var out []string
	for _, l := range left {
		out = appendNew(out, l.rule)
	}
	return out
}

func are(rules int) string {
	if rules == 1 {
		return "1 rule is"
	}
	return fmt.Sprintf("%d rules are", rules)
}

// firstFew is the first few of files, and how many more there are.
func firstFew(files []string) string {
	const few = 3
	if len(files) <= few {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(files[:few], ", "), len(files)-few)
}

// appendNew is list with those of more it does not hold, in their order.
func appendNew(list []string, more ...string) []string {
	for _, m := range more {
		if !slices.Contains(list, m) {
			list = append(list, m)
		}
	}
	return list
}

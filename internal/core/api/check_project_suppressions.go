package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// suppressions is what an ignore comment is judged against.
type suppressions struct {
	rows   []Reader
	rules  []model.Rule
	bound  []audit.Binding
	skips  []model.Skip
	folder string
	today  string
	say    func(string) string
	// unitOf is what the book makes of a rule in the unit of a file, a path
	// from the repository's root; nil judges every rule everywhere.
	unitOf func(rule, file string) audit.Unit
}

// silenced is a rule an ignore comment silences, by the entry it names or with
// every other, and why no skip leaves it out.
type silenced struct {
	rule    model.Rule
	tool    string
	entry   string
	why     string
	cleared bool
	// at is the folder the skip is to take in, where it is not the line's own.
	at string
	// mend is what is done where no skip clears it.
	mend string
}

// book is the rules by id and alias.
func (s suppressions) book() map[string]model.Rule {
	out := map[string]model.Rule{}
	for _, r := range s.rules {
		out[string(r.ID)] = r
		for _, a := range r.Aliases {
			out[string(a)] = r
		}
	}
	return out
}

// isMust says whether r is a must rule in force.
func isMust(r model.Rule) bool {
	return r.Strength != model.Should && r.Strength != model.May && r.Status != model.Trial
}

// judge is what c silences. A comment that names entries silences the rule of
// each, and wants a skip for each. One that names none silences all its tool
// holds, and wants one skip of a must rule among them: it gives that one
// rule, a must rule where the tool holds one.
func (s suppressions) judge(c audit.Counted) []silenced {
	f, ok := ignoreForms(s.rows)[c.Kind]
	if !ok {
		return nil
	}
	book := s.book()
	if f.file {
		return s.judgeFileLine(c, f)
	}
	// a comment cites the rule of its skip, which is no entry of the tool's; a
	// name a binding answers to stays a name, or it would hide its rule
	ids := map[string]bool{}
	for id := range book {
		if !slices.ContainsFunc(s.bound, func(b audit.Binding) bool { return !b.Off && b.Tool == f.tool && answersTo(b.Key, id) }) {
			ids[id] = true
		}
	}
	names, all := f.named(c.Text, ids)
	var out []silenced
	seen := map[string]bool{}
	for _, b := range s.bound {
		held := all || slices.ContainsFunc(names, func(n string) bool { return answersTo(b.Key, n) })
		if b.Tool != f.tool || b.Off || !held || seen[b.Rule] {
			continue
		}
		seen[b.Rule] = true
		in := c
		in.File = s.within(c.File)
		why, cleared := skippedFor(s.skips, in.File, b.Rule, s.today)
		out = append(out, silenced{rule: book[b.Rule], tool: b.Tool, entry: b.Key, why: why, cleared: cleared})
	}
	if !all || len(out) == 0 {
		return out
	}
	musts := slices.DeleteFunc(slices.Clone(out), func(x silenced) bool { return !isMust(x.rule) })
	if len(musts) == 0 {
		musts = out
	}
	// held to the must rules judged where the file is, where there is one
	if here := slices.DeleteFunc(slices.Clone(musts), func(x silenced) bool { return !s.judged(x.rule, c.File) }); len(here) > 0 {
		musts = here
	}
	one := musts[0]
	if i := slices.IndexFunc(musts, func(x silenced) bool { return x.cleared }); i >= 0 {
		one = musts[i]
	}
	one.entry = "every entry"
	return []silenced{one}
}

// answersTo says whether the entry bound as key is one that name silences:
// itself, or a group it is in.
func answersTo(key, name string) bool {
	key, name = strings.ToLower(key), strings.ToLower(name)
	return key == name || strings.HasPrefix(key, name+"/")
}

// judged says whether r is judged in the unit that holds file, a path from
// the repository's root.
func (s suppressions) judged(r model.Rule, file string) bool {
	return s.unitOf == nil || s.unitOf(string(r.ID), file) == audit.UnitJudged
}

// clears says whether c silences a rule and a skip stands for each it does.
func (s suppressions) clears(c audit.Counted) bool {
	got := s.judge(c)
	return len(got) > 0 && !slices.ContainsFunc(got, func(x silenced) bool { return !x.cleared })
}

// suppressionChecks holds each tool's ignore comment to the pin's skips: one
// that is new since the merge base and silences a rule wants a skip that
// leaves that rule out in that file (project.SkipMisses). For a must rule in
// force and judged in the file's unit the comment ends the check; for any
// other it is listed. A comment
// that was there before is listed by name and is no finding.
func suppressionChecks(s suppressions, lines *ignoreLines, out model.ProjectCheck) model.ProjectCheck {
	forms := ignoreForms(s.rows)
	for _, c := range lines.newLines() {
		said := forms[c.Kind].speaks()
		for _, x := range s.judge(c) {
			if x.cleared {
				continue
			}
			file, id := s.say(c.File), string(x.rule.ID)
			// a line of an ignore file is no comment, and stays a count
			kind := model.GateCounts
			must := isMust(x.rule) && s.judged(x.rule, c.File)
			if must && !forms[c.Kind].file {
				kind = model.GateWaiverSuppression
			}
			g := ruleFinding(id, gateFinding(kind, fmt.Sprintf("%s:%d", file, c.Line), file, c.Line,
				id+" ("+x.tool+" "+s.say(x.entry)+"): a new "+said.thing+" "+x.why,
				s.way(c, x, said.drop, said.then)))
			g.Advisory = !must
			out.Findings = append(out.Findings, g)
		}
	}
	out = flagChecks(s, lines, out)
	out = patternChecks(s, lines, out)
	// lines is nil where no rule binds a tool that a line silences, and there
	// is then nothing to count
	if lines == nil || lines.whole {
		out.Suppressed = suppressedRules(s, lines)
	}
	out.Exempt = append(out.Exempt, anyCommit(lines.oldLines(), forms)...)
	for _, c := range lines.oldLines() {
		for _, x := range s.judge(c) {
			if !x.cleared {
				out.Exempt = append(out.Exempt, fmt.Sprintf("%s (%s %s) at %s:%d: %s from before the merge base, with no skip",
					x.rule.ID, x.tool, s.say(x.entry), s.say(c.File), c.Line, forms[c.Kind].speaks().old))
			}
		}
	}
	return out
}

// way is what the finding of x, silenced by c, says to do: drop it or record
// a waiver, or what mends it where no waiver does.
func (s suppressions) way(c audit.Counted, x silenced, drop, then string) string {
	if x.mend != "" {
		return x.mend
	}
	return drop + ", or record why it stays with " + s.record(string(x.rule.ID), s.over(c, x)) + then
}

// record is the command that records a waiver of the rule id over a path.
func (s suppressions) record(id, over string) string {
	// a name the mask changes cannot be typed as printed
	if s.say(over) != over {
		return "gragas waive " + id + ", --path naming that file,"
	}
	return "gragas waive " + id + " --path " + shellWord(over)
}

// over is the path a waiver of x, silenced by c, is recorded with: a file
// outside the project's folder takes only the whole project's yes.
func (s suppressions) over(c audit.Counted, x silenced) string {
	if x.at != "" {
		return x.at
	}
	if in := s.within(c.File); in != "" {
		return in
	}
	return "."
}

// within is file, a path from the repository's root, as a waiver of the
// project writes it: from the project's folder. A file outside that folder
// is "", which only a waiver of the whole project clears.
func (s suppressions) within(file string) string {
	if s.folder == "" {
		return file
	}
	rest, ok := strings.CutPrefix(file, s.folder+"/")
	if !ok {
		return ""
	}
	return rest
}

// skippedFor says whether a skip of the pin leaves rule out in file, and where
// none does, why.
func skippedFor(skips []model.Skip, file, rule, today string) (why string, cleared bool) {
	why = "has no skip of its rule for this file"
	for _, s := range skips {
		switch project.SkipMisses(s, model.RuleID(rule), file, today) {
		case "":
			return "", true
		case project.SkipEnded:
			// only a skip that would cover this line with no until ended for it
			open := s
			open.Until = ""
			if project.SkipMisses(open, model.RuleID(rule), file, today) == "" {
				why = "has a skip of its rule that ended on " + s.Until
			}
		case project.SkipNoDay, project.SkipOtherRule, project.SkipOtherPath:
		}
	}
	return why, false
}

// shellWord is p as one word of a command line to type.
func shellWord(p string) string {
	if p != "" && !strings.ContainsFunc(p, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("._/-", r)
	}) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// judges says whether a bound entry is of a tool that an ignore comment, an
// ignore file or a flag can silence: where none is, no file is read for them.
func (s suppressions) judges() bool {
	tools := map[string]bool{}
	for _, f := range ignoreForms(s.rows) {
		tools[f.tool] = true
	}
	for _, r := range s.rows {
		if len(r.IgnoreFlags) > 0 || r.Patterns.named() {
			tools[r.Tool] = true
		}
	}
	return slices.ContainsFunc(s.bound, func(b audit.Binding) bool { return !b.Off && tools[b.Tool] })
}

// binds says whether a rule of the project binds tool.
func (s suppressions) binds(tool string) bool {
	return slices.ContainsFunc(s.bound, func(b audit.Binding) bool { return !b.Off && b.Tool == tool })
}

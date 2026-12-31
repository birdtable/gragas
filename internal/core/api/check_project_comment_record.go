package coreapi

// The comments that switch a rule off against the record of them
// (.gragas/baseline.jsonl). The record can add a finding and can excuse a new
// comment only in the change that writes it, so it turns nothing green later.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// commentRecord is what the record holds of comments. The zero value marks no
// tool, and comments are judged by the merge base alone.
type commentRecord struct {
	// marked are the tools whose comments were written, and fresh those the
	// record at the merge base does not mark yet
	marked, fresh map[string]bool
	lines         []project.WeakerLine
}

// commentRecordOf reads the project's record and the one at the merge base. A
// record that does not read marks no tool: the check of weaker lines says why.
// Where the merge base's can't be told, no tool is fresh.
func commentRecordOf(ctx context.Context, tree port.Tree, l project.Loaded, ask ProjectAsk, current func(string) string) commentRecord {
	var out commentRecord
	file := path.Join(l.Folder, weakerRecordPath)
	data, there, why, err := readPlaced(tree, l.Root, file)
	if err != nil || why != "" || !there {
		return out
	}
	now, err := project.ParseWeakerRecord(file, data)
	now = now.Renamed(current)
	if err != nil || len(now.CommentTools) == 0 {
		return out
	}
	out = commentRecord{marked: map[string]bool{}, fresh: map[string]bool{}, lines: now.Comments}
	for _, tool := range now.CommentTools {
		out.marked[tool] = true
	}
	was, why, based, linked := fileAtBase(ctx, l, file, ask)
	if why != "" || linked != "" {
		return out
	}
	var base project.WeakerRecord
	if based {
		if base, err = project.ParseWeakerRecord(file+" at the merge base", was); err != nil {
			return out
		}
	}
	for _, tool := range now.CommentTools {
		out.fresh[tool] = true
	}
	for _, tool := range base.CommentTools {
		out.fresh[tool] = false
	}
	return out
}

// counts is how many comments of each rule, file and text the record holds.
func (r commentRecord) counts() map[project.WeakerLine]int {
	out := map[project.WeakerLine]int{}
	for _, l := range r.lines {
		out[l]++
	}
	return out
}

// taken says, by tool and rule, how many comments the record holds of the tools
// this change writes: the one change where a comment can go in unseen.
func (r commentRecord) taken() []string {
	counts := map[[2]string]int{}
	for _, l := range r.lines {
		if r.fresh[l.Tool] {
			counts[[2]string{l.Rule, l.Tool}]++
		}
	}
	var out []string
	for _, k := range slices.SortedFunc(maps.Keys(counts), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) }) {
		out = append(out, fmt.Sprintf("%s (%s): this change writes %d comment(s) that switch it off into the record", k[0], k[1], counts[k]))
	}
	return out
}

// recordedComment is what the record would hold of c, silencing x.
func (s suppressions) recordedComment(c audit.Counted, x silenced) project.WeakerLine {
	return project.WeakerLine{Tool: x.tool, Rule: string(x.rule.ID), File: s.within(c.File), Text: c.Text}
}

// takeHeld says whether held still has the line k, and uses it up. The rule
// picked for a comment that names no entry moves with a release, so any line of
// its tool, file and text stands for it, the lowest rule id first.
func takeHeld(held map[project.WeakerLine]int, k project.WeakerLine, unnamed bool) bool {
	if unnamed && held[k] <= 0 {
		for _, other := range slices.SortedFunc(maps.Keys(held), func(a, b project.WeakerLine) int { return strings.Compare(a.Rule, b.Rule) }) {
			if held[other] > 0 && other.Tool == k.Tool && other.File == k.File && other.Text == k.Text {
				k = other
				break
			}
		}
	}
	held[k]--
	return held[k] >= 0
}

// answers says whether the record answers for x on c: no line of an ignore
// file is a comment, and a file it cannot name is judged by the merge base.
func (s suppressions) answers(forms map[string]ignoreForm, c audit.Counted, x silenced) bool {
	return s.comments.marked[x.tool] && !forms[c.Kind].file && project.Nameable(s.within(c.File))
}

// commentChecks adds a finding for each comment that wants a skip it has not
// got, and lists those that were there before, which exempt returns.
func (s suppressions) commentChecks(forms map[string]ignoreForm, lines *ignoreLines, out model.ProjectCheck) (model.ProjectCheck, []string) {
	held := s.comments.counts()
	// take says whether the record still holds c, and uses that line up
	take := func(c audit.Counted, x silenced) bool {
		return takeHeld(held, s.recordedComment(c, x), x.unnamed)
	}
	finding := func(c audit.Counted, x silenced, past string, recordOwed bool) {
		out.Findings = append(out.Findings, s.commentFinding(forms, c, x, past, recordOwed))
	}
	// those at the merge base first: they are what the record was written for
	var exempt []string
	for _, c := range lines.oldLines() {
		said := forms[c.Kind].speaks()
		for _, x := range s.judge(c) {
			switch {
			case x.cleared:
			case s.answers(forms, c, x) && !take(c, x):
				finding(c, x, said.old+" the record does not hold, which", true)
			default:
				exempt = append(exempt, fmt.Sprintf("%s (%s %s) at %s:%d: %s from before the merge base, with no skip",
					x.rule.ID, x.tool, s.say(x.entry), s.say(c.File), c.Line, said.old))
			}
		}
	}
	for _, c := range lines.newLines() {
		for _, x := range s.judge(c) {
			if x.cleared {
				continue
			}
			held := s.answers(forms, c, x)
			// only the change that writes the record is excused by it
			if held && take(c, x) && s.comments.fresh[x.tool] {
				exempt = append(exempt, fmt.Sprintf("%s (%s %s) at %s:%d: new since the merge base, and excused by the record this change writes",
					x.rule.ID, x.tool, s.say(x.entry), s.say(c.File), c.Line))
				continue
			}
			finding(c, x, "a new "+forms[c.Kind].speaks().thing, held)
		}
	}
	return out, exempt
}

// commentFinding is that of c, which silences x, where past is what is wrong
// with it; recordOwed says the record does not excuse it, and then it fails
// for every rule that is judged and not on trial.
func (s suppressions) commentFinding(forms map[string]ignoreForm, c audit.Counted, x silenced, past string, recordOwed bool) model.GateFinding {
	said := forms[c.Kind].speaks()
	file, id := s.say(c.File), string(x.rule.ID)
	// a line of an ignore file is no comment, and stays a count
	kind := model.GateCounts
	must := isMust(x.rule) && s.judged(x.rule, c.File)
	if must && !forms[c.Kind].file {
		kind = model.GateWaiverSuppression
	}
	g := ruleFinding(id, gateFinding(kind, fmt.Sprintf("%s:%d", file, c.Line), file, c.Line,
		id+" ("+x.tool+" "+s.say(x.entry)+"): "+past+" "+x.why,
		s.way(c, x, said.drop, said.then)))
	g.Advisory = !must
	if recordOwed {
		g.Advisory = x.rule.Status == model.Trial || !s.judged(x.rule, c.File)
	}
	return g
}

package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// patternChecks makes each of those a finding of each rule the tool's ignore
// file silences.
func patternChecks(s suppressions, lines *ignoreLines, out model.ProjectCheck) model.ProjectCheck {
	if lines == nil {
		return out
	}
	book := s.book()
	for _, h := range lines.leftOut {
		for _, x := range s.leftOut(h.tool, "", false, book) {
			id := string(x.rule.ID)
			if s.waivedLeftOut(h, id) {
				continue
			}
			file := s.say(h.file)
			said, way := s.patternSaid(h, id, s.within(h.path))
			g := ruleFinding(id, gateFinding(model.GateCounts, fmt.Sprintf("%s:%d", file, h.line), file, h.line,
				id+" ("+h.tool+"): "+said, way))
			g.Advisory = !isMust(x.rule)
			out.Findings = append(out.Findings, g)
			if h.unread != "" && isMust(x.rule) {
				// a must rule under a file whose lines are not known is not judged
				out.NotChecked = append(out.NotChecked, model.NotChecked{Tool: h.tool, Bindings: 1, Cause: model.CauseFile,
					Msg: fmt.Sprintf("%s was not judged: %s:%d: %s; %s", id, file, h.line, said, way)})
			}
		}
	}
	return out
}

// waivedLeftOut says whether a skip of the rule id clears h: one at the
// folder wholly left out, or one at each file.
func (s suppressions) waivedLeftOut(h leftOutHit, id string) bool {
	open := func(at string) bool { return project.SkippedAt(s.skips, model.RuleID(id), s.within(at), s.today) }
	switch {
	case h.unread != "":
		return false
	case h.under != "" && open(h.under):
		return true
	}
	return len(h.files) > 0 && !slices.ContainsFunc(h.files, func(f string) bool { return !open(f) })
}

// pathNotTaken is an excluder's error for a tracked file whose path git did
// not take, so that no pattern was matched against it.
type pathNotTaken interface {
	error
	PathNotTaken() string
}

// notTakenWhy begins what a hit holds as unread for a pathNotTaken.
const notTakenWhy = "git on this system takes no such file name"

// patternSaid is what the finding of h for the rule id says, and what is
// done; over is h's path from the project's folder.
func (s suppressions) patternSaid(h leftOutHit, id, over string) (said, way string) {
	if h.unread != "" {
		way = "put a plain file that can be read in its place"
		if strings.HasPrefix(h.unread, "git could not say") {
			way = "write a range or a class of the ignore file apart, as [A-Za-z] for [A-z] or for [[:alpha:]]; " +
				"where a file and a folder differ by case alone, rename one"
		}
		if strings.HasPrefix(h.unread, notTakenWhy) {
			way = "rename that file; the ignore file is not at fault"
		}
		why := h.unread
		if h.way != "" {
			why, way = s.say(h.unread), s.say(h.way)
		}
		return "what the ignore file leaves out is not known: " + why + ", which no waiver clears", way
	}
	what, later := s.say(h.path), ""
	if h.folder {
		what, later = "the folder "+what+", every file of it,", " (a waiver of a folder also covers the files added there later)"
	}
	said = what + " is now left out, with no open waiver at exactly that path"
	if h.unsought {
		said += "; its line was not looked for, past the bound of lines asked one by one"
	}
	if h.unasked {
		said += "; its line is not known, as the ask about the file's lines failed"
	}
	return said, "take the line out, or record why it stays with " + s.record(id, over) + later
}

// cannot notes why of file, whose way out core says.
func (p *patternRead) cannot(file, why string) {
	p.note(leftOutHit{file: file, unread: why})
}

// note adds h, of an ignore file nothing is known of, once: the asks of one
// file, at the head and at the merge base, may each meet the same.
func (p *patternRead) note(h leftOutHit) {
	if slices.ContainsFunc(p.trouble, func(x leftOutHit) bool { return x.file == h.file && x.unread == h.unread }) {
		return
	}
	h.tool, h.path = p.tool, h.file
	p.trouble = append(p.trouble, h)
}

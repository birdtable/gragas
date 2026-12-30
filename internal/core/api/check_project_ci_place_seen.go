package coreapi

import (
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// seePlaces reads every CI file places name for line: a safe place in one hides
// no unsafe place in another.
func seePlaces(in wiredProject, places []string, line project.CILine) tabledSeen {
	files, unlisted := wiredFiles(in.repo, in.l.Folder, places)
	out := tabledSeen{unread: unlisted}
	read := unlinked(in.repo)
	for _, file := range files {
		data, err := read(file)
		if errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(in.repo, file) {
			continue
		}
		out.read = append(out.read, file)
		switch {
		case err != nil:
			out.unread = append(out.unread, file+": "+err.Error())
		case !isWorkflow(file):
			const other = "is no GitHub workflow, the one kind of CI file gragas reads for the line"
			out.near, out.blind = append(out.near, file+" "+other), append(out.blind, file+" "+other)
			if strings.Contains(string(data), line.Start) {
				out.open = append(out.open, file+" names the file it starts, and "+other)
			}
		default:
			out.judge(in.ask.Readers.Words.read, file, data, line)
			if what := project.CICallsUnread(data); what != "" {
				out.blind = append(out.blind, file+" runs "+what)
			}
		}
	}
	flows := slices.DeleteFunc(slices.Clone(out.read), func(file string) bool { return !isWorkflow(file) })
	for _, s := range in.ask.Readers.Words.read.ReadCIStarts(out.noting(in.repo, read), line.Folder, flows, line.Start) {
		out.behind(s)
	}
	return out
}

// behind adds a file that a step calls and that names the line's file: an
// unsafe place where the call is sure to start it, and else one not judged.
func (s *tabledSeen) behind(c project.CIStart) {
	from := c.Workflow + ":" + strconv.Itoa(c.Line)
	switch {
	case c.Unsure == "":
		s.starts = true
		s.unsafe = append(s.unsafe, unsafePlace{file: c.File, line: c.FileLine,
			why: "a script starts it, called at " + from + ", and gragas cannot hold what runs before and after it there"})
	case c.File == "":
		s.open = append(s.open, from+": "+c.Unsure)
	default:
		at := c.File
		if c.FileLine > 0 {
			at += ":" + strconv.Itoa(c.FileLine) + " names the file it starts"
		}
		s.open = append(s.open, from+" calls or names "+at+": "+c.Unsure)
	}
}

// judge adds the places of line in the workflow data of file.
func (s *tabledSeen) judge(words project.Words, file string, data []byte, line project.CILine) {
	found, unread := words.ReadCIPlaces(data, line)
	switch {
	case unread != "" && strings.Contains(string(data), line.Start):
		s.unsafe = append(s.unsafe, unsafePlace{file: file, why: "the workflow names the file, and its steps were not judged: " + unread})
	case unread != "":
		s.unread = append(s.unread, file+": "+unread)
	}
	for _, p := range found {
		s.starts = true
		at := file + ":" + strconv.Itoa(p.Line)
		switch {
		case p.Unsafe != "":
			s.unsafe = append(s.unsafe, unsafePlace{file: file, job: p.Job, why: p.Unsafe, line: p.Line})
		case p.Held():
			s.held = firstSaid(s.held, file)
		case p.Old != "":
			s.near = append(s.near, at+" holds the digest "+p.Old+", which is not that of the release's table")
		default:
			s.near = append(s.near, at+": "+p.Loose)
		}
	}
}

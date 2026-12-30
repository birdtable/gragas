package coreapi

// The record of weaker lines (.gragas/baseline.jsonl) as init and upgrade
// write it: whole where the project has none, and after that only shorter.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// weakerSeen is what a plan's comparisons saw of the project's weaker lines.
type weakerSeen struct {
	// there is every weaker line, and open those of them that no skip covers
	there, open []project.WeakerLine
	// whole are the files a comparison read and saw whole
	whole map[string]bool
	// failed says a comparison that should have run did not, so what there
	// holds may not be all
	failed bool
	// named are the lines taken already: one line of a file is one record,
	// however often it was named
	named map[seenLine]bool
}

type seenLine struct {
	line project.WeakerLine
	at   int
}

// read notes the files of req that got read and saw whole.
func (s *weakerSeen) read(req plugin.CompareRequest, got plugin.CompareResponse) {
	if len(got.Unread) > 0 {
		s.failed = true
	}
	if s.whole == nil {
		s.whole = map[string]bool{}
	}
	for _, f := range req.Own {
		s.whole[f.Path] = len(got.Unread) == 0 && len(got.Unseen) == 0
	}
}

// take notes lines, what the record would hold of the line at, and whether no
// skip covers it.
func (s *weakerSeen) take(lines []project.WeakerLine, at int, open bool) {
	if s.named == nil {
		s.named = map[seenLine]bool{}
	}
	for _, l := range lines {
		if s.named[seenLine{l, at}] {
			continue
		}
		s.named[seenLine{l, at}] = true
		s.there = append(s.there, l)
		if open {
			s.open = append(s.open, l)
		}
	}
}

// weakerRecordWrite is the write of the record below folder, the plan's line for
// it and what it read, and whether there is one to make. Where there is no
// record it holds each weaker line no skip covers, none among them, once every
// comparison ran. A record that is there only loses the lines that are gone:
// from a file that was seen whole, or with their file. One that does not read
// is left, and check says why.
func (s *weakerSeen) weakerRecordWrite(tree port.Tree, root model.Root, folder string) (model.Target, model.Change, model.Input, bool) {
	var (
		t    model.Target
		c    model.Change
		in   model.Input
		none = func() (model.Target, model.Change, model.Input, bool) { return t, c, in, false }
	)
	file := path.Join(folder, weakerRecordPath)
	data, there, why, err := readPlaced(tree, root, file)
	if err != nil || why != "" {
		return none()
	}
	var keep []project.WeakerLine
	said := ""
	if !there {
		if s.failed {
			return none()
		}
		keep = s.open
		said = "records none of your lines: a line weaker than a rule fails from now on"
		if len(keep) > 0 {
			said = fmt.Sprintf("records your lines that are weaker than a rule (%d): each fails nothing until it changes", len(keep))
		}
	} else {
		record, err := project.ParseWeakerRecord(file, data)
		if err != nil {
			return none()
		}
		keep = s.stillThere(tree, root, record)
		if len(keep) == len(record) {
			return none()
		}
		said = fmt.Sprintf("drops recorded lines that are gone from your files (%d)", len(record)-len(keep))
		t.Before, in.Digest = apply.DigestBytes(data), apply.DigestBytes(data)
	}
	next, err := project.RenderWeakerRecord(keep)
	if err != nil {
		return none()
	}
	if next == nil {
		next = []byte{}
	}
	t.Path, t.Data, in.Path = file, next, file
	c = model.Change{Entity: "file:" + file, Field: "content", After: said}
	return t, c, in, true
}

// stillThere is record less each line that is gone.
func (s *weakerSeen) stillThere(tree port.Tree, root model.Root, record []project.WeakerLine) []project.WeakerLine {
	_, gone := project.MatchWeaker(record, s.there)
	gone = slices.DeleteFunc(gone, func(l project.WeakerLine) bool {
		if s.whole[l.File] {
			return false
		}
		_, err := tree.Stat(root, l.File)
		return !errors.Is(err, fs.ErrNotExist)
	})
	stay, _ := project.MatchWeaker(gone, record)
	keep := make([]project.WeakerLine, len(stay))
	for i, at := range stay {
		keep[i] = record[at]
	}
	return keep
}

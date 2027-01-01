package coreapi

// The record of weaker lines (.gragas/baseline.jsonl) as init and upgrade
// write it: a tool it does not name is written once, whole, and after that the
// tool's lines only shrink, and each that goes is kept as gone.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// unmadeTitle heads the tools the record does not name, each with its reason.
const unmadeTitle = "Tools left out of the record of your weaker lines"

// unwrittenTitle heads why the record is not written at all.
const unwrittenTitle = "The record of your weaker lines is not written"

// weakerSeen is what a plan's comparisons saw of the project's weaker lines.
type weakerSeen struct {
	// there is every weaker line, and open those of them that no skip covers
	there, open []project.WeakerLine
	// whole are the files a tool's comparison read and saw whole
	whole map[toolFile]bool
	// done are the tools whose comparison ran whole, or that had no file of the
	// project's to compare, and failed says of a tool why its comparison, which
	// should have run, did not
	done   map[string]bool
	failed map[string]string
	// later are the tools with a file of the project's that only an upgrade at
	// the release held, which runs them, can compare
	later []string
	// standing are the tools that take lines of the project's own and whose own
	// config still stands, and weak those a comparison named a weaker line of
	standing, weak map[string]bool
	// named are the lines of files taken already: one line of a file is one
	// record, however often it was named
	named map[seenLine]bool
	// current is project.CurrentIDs of the release the lines were seen in, nil
	// where no line was
	current func(string) string
	// comments are what the plan read of the comments that switch a rule off
	comments commentSeen
	// top is the repository's root and below the project's folder in it, for
	// init, whose comparisons name files from that folder; both are "" where
	// they name them from the root already
	top   model.Root
	below string
}

// fromTop is lines, as a comparison named them, with each file named from the
// repository's root, as check and upgrade name it, and each folder too where
// the comparison named folders.
func (s *weakerSeen) fromTop(lines []project.WeakerLine, folders bool) []project.WeakerLine {
	for i := range lines {
		lines[i].File = path.Join(s.below, lines[i].File)
		if folders {
			lines[i].Folder = path.Join(s.below, lines[i].Folder)
		}
	}
	return lines
}

// linesAt is the root the recorded files are read from, root where they are
// named from it.
func (s *weakerSeen) linesAt(root model.Root) model.Root {
	if s.below == "" {
		return root
	}
	return s.top
}

type seenLine struct {
	line project.WeakerLine
	at   int
}

type toolFile struct{ tool, file string }

// read notes the files of req that the comparison of tool read and saw whole.
func (s *weakerSeen) read(tool string, req plugin.CompareRequest, got plugin.CompareResponse) {
	for _, u := range got.Unread {
		s.fail(tool, u.File+" was not read by its plugin")
	}
	if s.whole == nil {
		s.whole = map[toolFile]bool{}
	}
	for _, f := range req.Own {
		s.whole[toolFile{tool, path.Join(s.below, f.Path)}] = len(got.Unread) == 0 && len(got.Unseen) == 0
	}
	s.ran(tool)
}

// ran notes that tool has nothing left to compare.
func (s *weakerSeen) ran(tool string) {
	if s.done == nil {
		s.done = map[string]bool{}
	}
	s.done[tool] = true
}

// fail notes why a comparison of tool did not run, the first reason of one.
func (s *weakerSeen) fail(tool, why string) {
	if s.failed == nil {
		s.failed = map[string]string{}
	}
	if _, said := s.failed[tool]; !said {
		s.failed[tool] = why
	}
}

// waits says whether the name of tool waits for its own config to be moved: the
// file that stands may hold the lines nobody compared.
func (s *weakerSeen) waits(tool string) bool { return s.standing[tool] && !s.weak[tool] }

// stands notes that a config of tool's own still stands.
func (s *weakerSeen) stands(tool string) {
	if s.standing == nil {
		s.standing = map[string]bool{}
	}
	s.standing[tool] = true
}

// weaker notes that a comparison named a weaker line of tool.
func (s *weakerSeen) weaker(tool string) {
	if s == nil {
		return
	}
	if s.weak == nil {
		s.weak = map[string]bool{}
	}
	s.weak[tool] = true
}

// unwritten are the tools that record does not name, that ran whole and whose
// name does not wait.
func (s *weakerSeen) unwritten(record project.WeakerRecord) []string {
	var out []string
	for tool := range s.done {
		if _, failed := s.failed[tool]; !failed && !slices.Contains(record.Tools, tool) && !s.waits(tool) {
			out = append(out, tool)
		}
	}
	slices.Sort(out)
	return out
}

// take notes lines, what the record would hold of the line at, and whether no
// skip covers it.
func (s *weakerSeen) take(lines []project.WeakerLine, at int, open bool) {
	if s.named == nil {
		s.named = map[seenLine]bool{}
	}
	for _, l := range lines {
		// a value with no line is one each: two settings of a rule may say the
		// same
		if at > 0 && s.named[seenLine{l, at}] {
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
// it and what it read, and whether there is one to make. A tool the record does
// not name is written with each of its weaker lines no skip covers, none among
// them. The lines of a tool it names only go, where they are gone: from a file
// that was seen whole, or with their file. A record that does not read is left,
// and check says why. What would not read back is not written, and unmade says
// why.
func (s *weakerSeen) weakerRecordWrite(tree port.Tree, root model.Root, folder string, say func(string) string) (t model.Target, c model.Change, in model.Input, ok bool, unmade []model.Section) {
	none := func() (model.Target, model.Change, model.Input, bool, []model.Section) {
		return model.Target{}, model.Change{}, model.Input{}, false, nil
	}
	file := path.Join(folder, weakerRecordPath)
	data, there, why, err := readPlaced(tree, root, file)
	if err != nil || why != "" {
		return none()
	}
	var record project.WeakerRecord
	if there {
		if record, err = project.ParseWeakerRecord(file, data); err != nil {
			return none()
		}
		t.Before, in.Digest = apply.DigestBytes(data), apply.DigestBytes(data)
	}
	if s.current != nil {
		record = record.Renamed(s.current)
	}
	added := s.unwritten(record)
	// the old findings stay as they are: gragas baseline alone counts them
	at := s.linesAt(root)
	next := project.WeakerRecord{Tools: slices.Concat(record.Tools, added), Lines: s.stillThere(tree, at, record.Lines),
		FindingTools: record.FindingTools, Findings: record.Findings, Exits: record.Exits, Stages: record.Stages}
	gone := len(record.Lines) - len(next.Lines)
	next.Gone = s.goneLines(tree, at, record, next.Lines)
	back, _ := project.MatchWeaker(next.Gone, record.Gone)
	comments := s.comments.write(record, &next)
	if len(added) == 0 && gone == 0 && len(back) == 0 && len(comments) == 0 {
		return none()
	}
	news := 0
	for _, l := range s.open {
		if slices.Contains(added, l.Tool) {
			next.Lines, news = append(next.Lines, l), news+1
		}
	}
	bytes, err := recordBytes(file, next)
	if err != nil {
		return model.Target{}, model.Change{}, model.Input{}, false, []model.Section{{Title: unwrittenTitle, Lines: []string{say(err.Error())}}}
	}
	t.Path, t.Data, in.Path = file, bytes, file
	c = model.Change{Entity: "file:" + file, Field: "content", After: recordSaid(there, added, news, gone, len(back), comments)}
	return t, c, in, true, nil
}

// recordBytes is the bytes of record, held to what reads them: the reader of the
// file at file, and the bound of a file check opens.
func recordBytes(file string, record project.WeakerRecord) ([]byte, error) {
	bytes, err := project.RenderWeakerRecord(record)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be written: %w", file, err)
	}
	if len(bytes) > release.MaxFile {
		return nil, fmt.Errorf("%s would be larger than %d bytes, which check does not read", file, release.MaxFile)
	}
	if _, err := project.ParseWeakerRecord(file, bytes); err != nil {
		return nil, fmt.Errorf("the record would not read back: %w", err)
	}
	return bytes, nil
}

// recordSaid is the plan's line for a write of the record: there says one was
// there, added the tools it names from now on, news their weaker lines, gone
// the recorded lines that go and back the gone ones that are there again.
func recordSaid(there bool, added []string, news, gone, back int, comments []string) string {
	var said []string
	switch {
	case len(added) == 0:
	case news > 0:
		said = append(said, fmt.Sprintf("records your lines that are weaker than a rule (%d) for %s: each fails nothing until it changes", news, strings.Join(added, ", ")))
	default:
		said = append(said, "records none of your lines for "+strings.Join(added, ", ")+": a line weaker than a rule fails from now on")
	}
	if there && gone > 0 {
		said = append(said, fmt.Sprintf("drops recorded lines that are gone from your files (%d)", gone))
	}
	if back > 0 {
		said = append(said, fmt.Sprintf("forgets lines it kept as gone that are back (%d)", back))
	}
	said = append(said, comments...)
	return strings.Join(said, "; ")
}

// stillThere is record less each line that is gone.
func (s *weakerSeen) stillThere(tree port.Tree, root model.Root, record []project.WeakerLine) []project.WeakerLine {
	_, gone := project.MatchWeaker(record, s.there)
	gone = slices.DeleteFunc(gone, func(l project.WeakerLine) bool {
		if s.whole[toolFile{l.Tool, l.File}] {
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

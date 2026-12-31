package coreapi

// The comments that switch a rule off, as init and upgrade write them into the
// record (.gragas/baseline.jsonl): once for a tool, by rule, file and text.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// commentSeen is what a plan read of the tracked files' comments.
type commentSeen struct {
	// tools are the bound tools that a comment silences
	tools []string
	// why they could not be counted, "" where every file was read
	why string
	// unheld is why a line cannot go into the record, which stops a tool from
	// being marked and nothing else; marked are the tools the record marks
	unheld string
	marked []string
	// there is each comment in the work tree, once for each rule it silences,
	// with no rule where it names no entry, and open those no skip covers
	there, open []project.WeakerLine
	// found is each comment of the project's that was read
	found []audit.Counted
}

// commentsRead is what commentsSeen reads the comments with.
type commentsRead struct {
	tree   port.Tree
	root   model.Root
	folder string
	open   func() (port.History, error)
	rows   []Reader
	book   model.Book
	units  []unit
	pin    model.Pin
	day    string
	say    func(string) string
}

// commentsSeen reads the comments of the tracked files that switch a rule of
// the project off, as check reads them. A file that is there and was not read
// leaves them uncounted: none of them is then "none there".
func commentsSeen(ctx context.Context, in commentsRead) commentSeen {
	var out commentSeen
	skips := project.LineSkips(project.TakeOf(in.pin, in.book.Rules), in.pin.Skips, in.book.Rules)
	s := suppressions{rows: in.rows, rules: in.book.Rules, bound: scopeBook(in.book, in.units).all, skips: skips, folder: in.folder, today: in.day, say: in.say, unitOf: unitVerdicts(in.book, in.units)}
	forms := ignoreForms(in.rows)
	for _, f := range forms {
		if !f.file && s.binds(f.tool) && !slices.Contains(out.tools, f.tool) {
			out.tools = append(out.tools, f.tool)
		}
	}
	if len(out.tools) == 0 {
		return out
	}
	slices.Sort(out.tools)
	tracked, src, why := commentFiles(ctx, in)
	if why != "" {
		out.why = why
		return out
	}
	takes, _, _, _, lost := RepoAudit{Src: src, Counting: Countings(in.rows)}.readTracked(tracked)
	if len(lost) > 0 {
		first := slices.Sorted(maps.Keys(lost))[0]
		out.why = first + " " + lost[first]
		return out
	}
	out.take(s, forms, takes, path.Join(in.folder, ".gragas")+"/", string(in.root))
	out.marked = commentTools(in)
	return out
}

// commentTools are the tools the project's record marks, none where it does
// not read.
func commentTools(in commentsRead) []string {
	file := path.Join(in.folder, weakerRecordPath)
	data, there, why, err := readPlaced(in.tree, in.root, file)
	if err != nil || why != "" || !there {
		return nil
	}
	record, err := project.ParseWeakerRecord(file, data)
	if err != nil {
		return nil
	}
	return record.CommentTools
}

// maxCommentLine is the longest line the record takes.
const maxCommentLine = 4 << 10

// unholdable is why the record cannot take line, at the project's place root,
// "" where it can.
func unholdable(line, root string) string {
	switch {
	case !utf8.ValidString(line):
		return "a line that is not UTF-8 text"
	case len(line) > maxCommentLine:
		return fmt.Sprintf("a line of more than %d bytes", maxCommentLine)
	case textLogin(line) || namesPlace(canon.String(line), root):
		return "a line that holds a login or this machine's folder"
	}
	return ""
}

// take puts in the comments of takes, as s judges them. gragas's own copies,
// below own, hold no comment of the project's, and a file the record cannot
// name is left to the merge base. A comment is kept as its whole line and the
// record is committed, so a line it cannot take, or a login or the project's
// place on this machine, at root, leaves no tool newly marked.
func (c *commentSeen) take(s suppressions, forms map[string]ignoreForm, takes []take, own, root string) {
	for _, t := range takes {
		for _, found := range t.Counted {
			if !isIgnore(found) || forms[found.Kind].file || strings.HasPrefix(found.File, own) {
				continue
			}
			c.found = append(c.found, found)
			if project.Nameable(s.within(found.File)) {
				c.add(s, found, root)
			}
		}
	}
}

// add puts in found, once for each rule it silences.
func (c *commentSeen) add(s suppressions, found audit.Counted, root string) {
	for _, x := range s.judge(found) {
		line := s.recordedComment(found, x)
		there := line
		if x.unnamed {
			there.Rule = ""
		}
		c.there = append(c.there, there)
		if !x.cleared {
			if why := unholdable(line.Text, root); why != "" {
				c.unheld = found.File + " has a comment on " + why + ", which the record cannot hold"
			}
			c.open = append(c.open, line)
		}
	}
}

// commentsFor is what o's plan reads of the comments, nothing where it writes
// none.
func (o ownSettings) commentsFor(ctx context.Context, book model.Book, units []unit, pin model.Pin) commentSeen {
	if o.comments == nil {
		return commentSeen{}
	}
	return o.comments(ctx, book, units, pin)
}

// commentsOf reads the comments of the project at root, which has its pin at
// its own root.
func (f ProjectInit) commentsOf(p port.Ports, root model.Root, say func(string) string) func(context.Context, model.Book, []unit, model.Pin) commentSeen {
	day := p.Clock.Now().UTC().Format(time.DateOnly)
	return func(ctx context.Context, book model.Book, units []unit, pin model.Pin) commentSeen {
		return commentsSeen(ctx, commentsRead{tree: p.Tree, root: root, open: f.OpenHistory, rows: LoadReaders(p.Assets).Rows, book: book, units: units, pin: pin, day: day, say: say})
	}
}

// commented says whether a comment in the code silences tool.
func commented(rows []Reader, tool string) bool {
	for _, f := range ignoreForms(rows) {
		if !f.file && f.tool == tool {
			return true
		}
	}
	return false
}

// noneTracked is why nothing was read where git never tracked a file: no merge
// base then holds a comment, where any other reason leaves that open.
const noneTracked = "no file is tracked by git yet"

// commentFiles are the project's tracked files that are no links, and the work
// tree to read them through, or why they cannot be listed.
func commentFiles(ctx context.Context, in commentsRead) ([]audit.Tracked, readFS, string) {
	none := func(why string) ([]audit.Tracked, readFS, string) { return nil, readFS{}, why }
	if in.open == nil {
		return none("git is not set up here")
	}
	history, err := in.open()
	if err != nil {
		return none("git could not be read")
	}
	listed, err := history.Files(ctx, in.root, "")
	if err != nil {
		return none("the tracked files could not be read")
	}
	var out []audit.Tracked
	for _, f := range listed {
		if !f.Dir && !f.Submodule && !f.Link {
			out = append(out, audit.Tracked{Path: f.Path})
		}
	}
	if len(out) == 0 {
		return none(noFileWhy(ctx, history, in.root, len(listed)))
	}
	src, err := in.tree.FS(in.root)
	if err != nil {
		return none("the project could not be read")
	}
	return out, readFS{src}, ""
}

// noFileWhy is why no comment was read where the index, of entries entries,
// lists no file: noneTracked only where it lists nothing at all and no commit
// holds a file.
func noFileWhy(ctx context.Context, history port.History, root model.Root, entries int) string {
	if entries > 0 {
		return "git tracks links or submodules here and no file"
	}
	committed, err := history.Files(ctx, root, "HEAD")
	switch {
	case errors.Is(err, port.ErrNoRev):
		return noneTracked
	case err != nil:
		return "the files of the last commit could not be read"
	case len(committed) > 0:
		return "git tracks none of the last commit's files until git add lists them"
	}
	return noneTracked
}

// added are the tools whose comments this plan writes: those counted that
// record does not mark.
func (s commentSeen) added(record project.WeakerRecord) []string {
	if s.why != "" || s.unheld != "" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.tools), func(tool string) bool { return slices.Contains(record.CommentTools, tool) })
}

// kept are the recorded comments that stay: a counted tool's goes with its
// comment, and none comes in.
func (s commentSeen) kept(recorded []project.WeakerLine) []project.WeakerLine {
	left := map[project.WeakerLine]int{}
	for _, l := range s.there {
		left[l]++
	}
	var out []project.WeakerLine
	for _, l := range recorded {
		if s.why == "" && slices.Contains(s.tools, l.Tool) {
			at := l
			if left[at] == 0 {
				at.Rule = ""
			}
			if left[at] == 0 {
				continue
			}
			left[at]--
		}
		out = append(out, l)
	}
	return out
}

// write puts into next the comments of record that stay and those of the tools
// written now, and answers the plan's words for what changes.
func (s commentSeen) write(record project.WeakerRecord, next *project.WeakerRecord) []string {
	added := s.added(record)
	next.CommentTools = slices.Concat(record.CommentTools, added)
	next.Comments = s.kept(record.Comments)
	gone := len(record.Comments) - len(next.Comments)
	news := 0
	for _, l := range s.open {
		if slices.Contains(added, l.Tool) {
			next.Comments, news = append(next.Comments, l), news+1
		}
	}
	var said []string
	switch {
	case len(added) == 0:
	case news > 0:
		said = append(said, fmt.Sprintf("records your comments that switch a rule off (%d) for %s: each fails nothing until it changes", news, strings.Join(added, ", ")))
	default:
		said = append(said, "records no comment that switches a rule off for "+strings.Join(added, ", ")+": one fails from now on")
	}
	if gone > 0 {
		said = append(said, fmt.Sprintf("drops recorded comments that are gone from your files (%d)", gone))
	}
	return said
}

const commentsUncounted = "Your comments that switch a rule off, not recorded"

// unrecorded says why a tool gets no mark, nothing where the comments were
// counted.
func (w weakerLines) unrecorded() []model.Section {
	if w.seen == nil {
		return nil
	}
	c := w.seen.comments
	why := c.why
	if why == "" {
		why = c.unheld
	}
	tools := slices.DeleteFunc(slices.Clone(c.tools), func(tool string) bool { return slices.Contains(c.marked, tool) })
	if why == "" || len(tools) == 0 {
		return nil
	}
	return w.saidSection(commentsUncounted, []project.Said{func(say func(string) string) string {
		return strings.Join(tools, ", ") + ": " + say(why) + ", so they are judged by the merge base alone"
	}})
}

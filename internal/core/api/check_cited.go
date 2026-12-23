package coreapi

// check lists each rule id a Markdown file cites that no rule has: an inline
// code span that is exactly <part>.<concern>.<n>, of a concern the book has.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// mostParents bounds the chain of parents whose ids are read.
const mostParents = 8

// citedAsk is one run's look at the Markdown files below folder of root.
type citedAsk struct {
	root   model.Root
	folder string
	open   func() (port.History, error)
	names  *format.Names
	// nested are the projects below folder, whose files their own check reads.
	nested   project.Nested
	book     model.Book
	releases Releases
}

// issuedIDs are the ids a citation may name, and the "part.concern." starts
// that make a code span a citation.
type issuedIDs struct {
	ids      map[model.RuleID]bool
	concerns map[string]bool
}

func (s issuedIDs) add(b model.Book) {
	for _, layer := range b.Structure.Layers {
		for _, part := range layer.Parts {
			for _, c := range part.Concerns {
				s.concerns[part.Slug+"."+c.Slug+"."] = true
			}
		}
	}
	for _, r := range b.Rules {
		s.issue(r.ID)
		for _, a := range r.Aliases {
			s.issue(a)
		}
	}
}

// issue records id, and its concern as one the book has: a structure need not
// list the concerns its rules use.
func (s issuedIDs) issue(id model.RuleID) {
	s.ids[id] = true
	if dot := strings.LastIndexByte(string(id), '.'); dot >= 0 {
		s.concerns[string(id[:dot+1])] = true
	}
}

// missing is whether span is a citation of an id that was never issued.
func (s issuedIDs) missing(span string) bool {
	dot := strings.LastIndexByte(span, '.')
	if dot < 0 || !s.concerns[span[:dot+1]] || s.ids[model.RuleID(span)] {
		return false
	}
	n := span[dot+1:]
	return n != "" && strings.Trim(n, "0123456789") == ""
}

// addCitations adds to out what the project's Markdown files cite that the
// pinned book never issued, and a row for each thing that was not read.
func addCitations(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, rep BookReport, out *model.ProjectCheck) error {
	found, unread, err := citedRules(ctx, p, citedAsk{root: l.Root, folder: l.Folder, open: ask.OpenHistory, names: rep.names,
		nested: project.Nested{Projects: out.Nested}, book: rep.Book, releases: ask.Releases}, nil)
	out.Findings = append(out.Findings, found...)
	for _, u := range unread {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: u.Msg})
	}
	return err
}

// parents adds the ids of each parent and import of b.
func (s issuedIDs) parents(ctx context.Context, p port.Ports, rs Releases, b model.Book) error {
	rs.Fetch = false
	for _, pin := range importPins(b) {
		r, err := readPinned(ctx, p, rs, pin)
		if err != nil {
			return err
		}
		s.add(r.book)
	}
	for range mostParents + 1 { // the last pass sees that no further parent is there
		r, err := parentBundle(ctx, p, rs, b)
		if err != nil || r == nil {
			return err
		}
		s.add(r.book)
		b = r.book
	}
	return errors.New("the chain of parents is too long to follow")
}

// citedRules are the findings of the citations below a.folder, and a notice
// for each thing that was not read. A list of ids that could not be read whole
// lists no finding: it never says of every id that it is missing.
func citedRules(ctx context.Context, p port.Ports, a citedAsk, issued []model.RuleID) ([]model.GateFinding, []model.Notice, error) {
	repo, err := p.Tree.FS(a.root)
	if err != nil {
		return nil, nil, fmt.Errorf("open the folder to read: %w", err)
	}
	tracked, ok := trackedPaths(ctx, a.root, a.open)
	if !ok {
		return nil, []model.Notice{{Msg: "cited rule ids were not checked: git's index could not be listed"}}, ctx.Err()
	}
	files := a.markdown(p, repo, tracked)
	if len(files) == 0 {
		return nil, nil, ctx.Err()
	}
	known := issuedIDs{ids: map[model.RuleID]bool{}, concerns: map[string]bool{}}
	known.add(a.book)
	for _, id := range issued {
		known.issue(id)
	}
	if err := known.parents(ctx, p, a.releases, a.book); err != nil {
		return nil, []model.Notice{a.notice("cited rule ids were not checked: " + err.Error())}, ctx.Err()
	}
	if len(known.ids) == 0 || len(known.concerns) == 0 {
		return nil, []model.Notice{{Msg: "cited rule ids were not checked: the book's rules could not be read"}}, ctx.Err()
	}
	var found []model.GateFinding
	var unread []model.Notice
	for _, file := range files {
		data, err := p.Tree.ReadWithin(a.root, file, project.MaxToolFile, port.AnyName)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			unread = append(unread, a.notice(file+" was not read for cited rule ids: "+err.Error()))
			continue
		}
		found = append(found, a.citations(known, file, string(data))...)
	}
	return found, unread, ctx.Err()
}

func (a citedAsk) shown(text string) string { return model.Shown(textSaid(a.names, text)) }

func (a citedAsk) notice(msg string) model.Notice { return model.Notice{Msg: a.shown(msg)} }

// markdown are the Markdown files of tracked that are read: below the folder,
// in no project of its own, no example of a pair or a test, and no file an
// export wrote.
func (a citedAsk) markdown(p port.Ports, repo fs.FS, tracked []string) []string {
	exported := map[string]bool{}
	for _, file := range tracked {
		if path.Base(file) == RenderingManifestFile {
			a.exported(p, path.Dir(file), exported)
		}
	}
	var out []string
	for _, file := range tracked {
		parts := strings.Split(file, "/")
		switch {
		case !strings.EqualFold(path.Ext(file), ".md"),
			a.folder != "" && !strings.HasPrefix(file, a.folder+"/"),
			a.nested.Holds(file),
			exported[file],
			slices.Contains(parts, "testdata"), slices.Contains(parts, "pairs"):
			continue
		}
		// a link is not followed, whatever it leads to
		if info, err := fs.Lstat(repo, file); err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, file)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// exported adds the files the manifest of dir lists. One that cannot be read
// lists none, and the check of the exports says why.
func (a citedAsk) exported(p port.Ports, dir string, into map[string]bool) {
	root := a.root
	if dir != "." {
		var err error
		if root, err = p.Tree.OpenIn(a.root, dir); err != nil {
			return
		}
	}
	m, err := ReadRenderingManifest(p, root)
	if err != nil || m == nil {
		return
	}
	for _, r := range m.Renderings {
		into[path.Join(dir, r.Path)] = true
	}
}

func (a citedAsk) citations(known issuedIDs, file, text string) []model.GateFinding {
	var out []model.GateFinding
	fence := ""
	line := 0
	for l := range strings.SplitSeq(text, "\n") {
		line++
		if mark := fenceMark(l); fence != "" {
			if strings.HasPrefix(mark, fence) && strings.TrimSpace(strings.TrimLeft(l, " \t>")) == mark {
				fence = ""
			}
			continue
		} else if mark != "" {
			fence = mark
			continue
		}
		for _, span := range codeSpans(l) {
			if !known.missing(span) {
				continue
			}
			at := a.shown(file)
			f := gateFinding(model.GateCitedRuleMissing, fmt.Sprintf("%s:%d", at, line), at, line,
				a.shown(span+" is cited and no rule has that id"), "cite an id the rulebook has issued, or take the citation out")
			f.Rule = model.RuleID(span)
			out = append(out, f)
		}
	}
	return out
}

// fenceMark is the run of three or more backticks or tildes that l starts
// with, past its indent and quote marks, and "" for a line that starts none.
func fenceMark(l string) string {
	l = strings.TrimLeft(l, " \t>")
	if l == "" || l[0] != '`' && l[0] != '~' {
		return ""
	}
	rest := strings.TrimLeft(l, l[:1])
	mark := l[:len(l)-len(rest)]
	// a backtick later in the line makes it a code span, not a fence
	if len(mark) < 3 || l[0] == '`' && strings.Contains(rest, "`") {
		return ""
	}
	return mark
}

// codeSpans are the texts of the inline code spans of one line: what stands
// between a run of backticks and the next run of the same length.
func codeSpans(l string) []string {
	var out []string
	for {
		open := strings.IndexByte(l, '`')
		if open < 0 {
			return out
		}
		l = l[open:]
		n := len(l) - len(strings.TrimLeft(l, "`"))
		l = l[n:]
		end := tickRun(l, n)
		if end < 0 {
			continue
		}
		out = append(out, strings.TrimSpace(l[:end]))
		l = l[end+n:]
	}
}

// tickRun is where the first run of exactly n backticks starts in l, or -1.
func tickRun(l string, n int) int {
	for at := 0; at < len(l); {
		i := strings.IndexByte(l[at:], '`')
		if i < 0 {
			return -1
		}
		start := at + i
		length := len(l[start:]) - len(strings.TrimLeft(l[start:], "`"))
		if length == n {
			return start
		}
		at = start + length
	}
	return -1
}

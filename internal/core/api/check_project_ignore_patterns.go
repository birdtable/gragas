package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// excluder is History's capability Excluded, which a caller tests for by
// type assertion (port.History).
type excluder interface {
	Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error)
}

// leftOutHit is what an ignore file of patterns leaves out that it did not at
// the merge base: path, one file or a folder with more than one of them, and
// the file and line that do it. With unread it says why nothing is known of
// the ignore file, which no waiver clears.
type leftOutHit struct {
	tool, path string
	folder     bool
	file       string
	line       int
	// unsought says a bound of the asks by line kept the line from being
	// looked for.
	unsought bool
	unread   string
	// under is the folder of which every tracked file is left out, "" for
	// none; files are the newly left out that path stands for.
	under string
	files []string
}

// patternRead reads one row's ignore files at the head and the merge base.
type patternRead struct {
	a     RepoAudit
	git   excluder
	base  string
	head  map[string]model.Entry
	was   map[string]model.Entry
	tool  string
	named patternFiles
	// now and then are what the patterns leave out at the head and the merge
	// base; still and back what a "!" line of a nested file takes back there,
	// still only where the head's last word does.
	now, then, still, back map[string]bool
	at                     []*patternFile
	trouble                []leftOutHit
	// asks counts the asks by line of the whole run.
	asks *int
}

// patterned notes the tracked files of the project that an ignore file of
// patterns leaves out now and did not at base, whose files are was. The
// matching is git's: "then" is the base's patterns over today's files, held
// to the files the base has, so a new file under an old pattern is noted. A
// row of a tool no rule binds is not read.
func (l *ignoreLines) patterned(ctx context.Context, a RepoAudit, base string, was []model.Entry) {
	if l == nil {
		return
	}
	rows := slices.DeleteFunc(slices.Clone(a.Counting), func(c Counting) bool {
		return !c.Patterns.named() || l.binds != nil && !l.binds(c.Tool)
	})
	if len(rows) == 0 {
		return
	}
	listed, err := a.History.Files(ctx, a.Root, "")
	var git excluder // none where the History has none, which atHead says
	if h, ok := a.History.(excluder); ok {
		git = h
	}
	for _, c := range rows {
		p := &patternRead{a: a, git: git, base: base, tool: c.Tool, named: c.Patterns, head: entriesByPath(listed), was: entriesByPath(was),
			now: map[string]bool{}, then: map[string]bool{}, still: map[string]bool{}, back: map[string]bool{}, asks: &l.asks}
		if err != nil {
			p.cannot(slices.Concat(c.Patterns.Files, c.Patterns.Nested)[0], "the tracked files could not be listed")
		} else {
			p.read(ctx)
		}
		l.leftOut = append(l.leftOut, p.hits(ctx)...)
	}
}

func entriesByPath(files []model.Entry) map[string]model.Entry {
	out := make(map[string]model.Entry, len(files))
	for _, f := range files {
		if !f.Dir && !f.Submodule {
			out[f.Path] = f
		}
	}
	return out
}

// read asks git what each of the row's ignore files leaves out. Where they are
// unchanged, only a file the merge base lacks can be newly left out.
func (p *patternRead) read(ctx context.Context) {
	same := p.unchanged(ctx)
	for _, file := range slices.Sorted(maps.Keys(p.head)) {
		if folder, ok := readsAt(p.named, p.a.Folder, file); ok {
			p.atHead(ctx, folder, file, !same)
		}
	}
	p.settle()
	if same {
		for x := range p.now {
			if _, had := p.was[x]; had {
				p.then[x] = true
			}
		}
		return
	}
	for _, file := range slices.Sorted(maps.Keys(p.was)) {
		if folder, ok := readsAt(p.named, p.a.Folder, file); ok {
			p.atBase(ctx, folder, file)
		}
	}
}

// unchanged says whether the row's ignore files are the same at the head and
// the merge base: the same paths, none a link, each of the same text, a CR
// before a line's end aside.
func (p *patternRead) unchanged(ctx context.Context) bool {
	read := func(files map[string]model.Entry) []string {
		return slices.DeleteFunc(slices.Sorted(maps.Keys(files)), func(file string) bool {
			_, ok := readsAt(p.named, p.a.Folder, file)
			return !ok
		})
	}
	now := read(p.head)
	return slices.Equal(now, read(p.was)) && !slices.ContainsFunc(now, func(file string) bool {
		return !p.sameText(ctx, file)
	})
}

func (p *patternRead) sameText(ctx context.Context, file string) bool {
	if p.head[file].Link || p.was[file].Link {
		return false
	}
	head, headErr := readCapped(p.a.Src, file)
	base, baseErr := p.a.History.Blob(ctx, p.a.Root, p.base, file)
	unix := func(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }
	return headErr == nil && baseErr == nil && len(base) <= maxRead && unix(head) == unix(string(base))
}

// readsAt says whether the tool reads file as an ignore file for the project
// in own, and answers the folder its patterns count from, "" for the root. A
// nested file is read in own, above it and below it: one beside it is another
// project's.
func readsAt(named patternFiles, own, file string) (folder string, ok bool) {
	folder, name := path.Split(file)
	folder = strings.TrimSuffix(folder, "/")
	is := func(n string) bool { return strings.EqualFold(n, name) }
	related := within(own, folder) || within(folder, own)
	return folder, related && slices.ContainsFunc(named.Nested, is) || folder == own && slices.ContainsFunc(named.Files, is)
}

// within says whether folder is top or below it, "" being the root.
func within(top, folder string) bool {
	return top == "" || folder == top || strings.HasPrefix(folder, top+"/")
}

// atHead adds what a head file leaves out, letters of either case alike, so
// that a file is rather asked for once too often. With back, what its "!" lines
// take back is asked too.
func (p *patternRead) atHead(ctx context.Context, folder, file string, back bool) {
	text, err := "", errors.New("it is a link")
	if !p.head[file].Link {
		text, err = readCapped(p.a.Src, file)
	}
	switch {
	case err != nil:
		p.cannot(file, "it is a link or cannot be read")
		return
	case p.git == nil:
		p.cannot(file, "this run cannot match files against it")
		return
	}
	out, ok := p.ask(ctx, folder, file, text, true)
	if !ok {
		return
	}
	maps.Copy(p.now, out)
	at := &patternFile{path: file, folder: folder, text: text, out: out}
	if back {
		if lines := p.takenBack(file, text); lines != "" {
			at.taken, _ = p.ask(ctx, folder, file, lines, false)
		}
	}
	p.at = append(p.at, at)
}

// settle keeps in still what the head's "!" lines take back for good. The last
// word wins, as in git: the files are gone through by depth, the root first,
// and of two in one folder the one that leaves a file out wins.
func (p *patternRead) settle() {
	files := slices.Clone(p.at)
	slices.SortStableFunc(files, func(a, b *patternFile) int { return a.depth() - b.depth() })
	for from := 0; from < len(files); {
		to := from
		for ; to < len(files) && files[to].depth() == files[from].depth(); to++ {
			maps.Copy(p.still, files[to].taken)
		}
		for ; from < to; from++ {
			for name := range files[from].out {
				delete(p.still, name)
			}
		}
	}
}

// atBase adds what the merge base's patterns leave out, by exact case, so that
// a pattern whose case changed is new. A file of them that is a link or cannot
// be read there is taken for no patterns, so that what the head's leave out
// counts as new.
func (p *patternRead) atBase(ctx context.Context, folder, file string) {
	if p.git == nil || p.was[file].Link {
		return
	}
	text, err := p.a.History.Blob(ctx, p.a.Root, p.base, file)
	if err != nil || len(text) > maxRead {
		return
	}
	out, _ := p.ask(ctx, folder, file, string(text), false)
	for x := range out {
		if _, had := p.was[x]; had {
			p.then[x] = true
		}
	}
	if back := p.takenBack(file, string(text)); back != "" {
		taken, _ := p.ask(ctx, folder, file, back, true)
		maps.Copy(p.back, taken)
	}
}

// takenBack is the patterns of text's "!" lines, without the "!", for a file
// that may take back what another one leaves out; "" otherwise.
func (p *patternRead) takenBack(file, text string) string {
	if !slices.ContainsFunc(p.named.Nested, func(n string) bool { return strings.EqualFold(n, path.Base(file)) }) {
		return ""
	}
	var out strings.Builder
	for line := range strings.Lines(text) {
		if rest, ok := strings.CutPrefix(line, "!"); ok {
			out.WriteString(strings.TrimRight(rest, "\r\n") + "\n")
		}
	}
	return out.String()
}

// ask is the files patterns leave out from folder; where git does not say, it
// notes that of file and answers none.
func (p *patternRead) ask(ctx context.Context, folder, file, patterns string, fold bool) (map[string]bool, bool) {
	out, err := p.git.Excluded(ctx, p.a.Root, folder, []byte(patterns), fold)
	if err != nil {
		why := "git could not say what it leaves out"
		if !fold {
			why += " by exact case"
		}
		p.cannot(file, why)
		return nil, false
	}
	set := make(map[string]bool, len(out))
	for _, x := range out {
		set[x] = true
	}
	return set, true
}

func (p *patternRead) cannot(file, why string) {
	p.trouble = append(p.trouble, leftOutHit{tool: p.tool, path: file, file: file, unread: why})
}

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
		}
	}
	return out
}

// waivedLeftOut says whether a waiver of the rule id clears h: one at the
// folder wholly left out, or one at each file.
func (s suppressions) waivedLeftOut(h leftOutHit, id string) bool {
	open := func(at string) bool { return project.WaivedAt(s.waivers, model.RuleID(id), s.within(at), s.today) }
	switch {
	case h.unread != "":
		return false
	case h.under != "" && open(h.under):
		return true
	}
	return len(h.files) > 0 && !slices.ContainsFunc(h.files, func(f string) bool { return !open(f) })
}

// patternSaid is what the finding of h for the rule id says, and what is
// done; over is h's path from the project's folder.
func (s suppressions) patternSaid(h leftOutHit, id, over string) (said, way string) {
	if h.unread != "" {
		way = "put a plain file that can be read in its place"
		if strings.HasPrefix(h.unread, "git could not say") {
			way = "write a range or a class of the ignore file apart, as [A-Za-z] for [A-z] or for [[:alpha:]]; " +
				"where a file and a folder differ by case alone, rename one"
		}
		return "what the ignore file leaves out is not known: " + h.unread + ", which no waiver clears", way
	}
	what, later := s.say(h.path), ""
	if h.folder {
		what, later = "the folder "+what+", every file of it,", " (a waiver of a folder also covers the files added there later)"
	}
	said = what + " is now left out, with no open waiver at exactly that path"
	if h.unsought {
		said += "; its line was not looked for, past the bound of lines asked one by one"
	}
	return said, "take the line out, or record why it stays with " + s.record(id, over) + later
}

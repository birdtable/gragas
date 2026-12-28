package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// excluder is History's capability Excluded, which a caller tests for by
// type assertion (port.History).
type excluder interface {
	Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error)
	// ExcludedEach is Excluded for several texts at once, the files listed
	// once. An error is for every text.
	ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) ([]model.Match, error)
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
	// unasked says the ask for the lines failed.
	unasked bool
	unread  string
	// way is what mends unread in an adapter's own words, "" where core says
	// it.
	way string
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
// notes that of file and answers none. An error that is not ready is no fault
// of the ignore file, so its own words and way out are noted.
func (p *patternRead) ask(ctx context.Context, folder, file, patterns string, fold bool) (map[string]bool, bool) {
	out, err := p.git.Excluded(ctx, p.a.Root, folder, []byte(patterns), fold)
	if r, ok := AsRefusal(err); ok && r.Word() == model.NotReady {
		p.note(leftOutHit{file: file, unread: r.Observed(), way: strings.Join(r.Steps(), "; then ")})
		return nil, false
	}
	if err != nil {
		why := "git could not say what it leaves out"
		if !fold {
			why += " by exact case"
		}
		if e, ok := errors.AsType[pathNotTaken](err); ok {
			why = fmt.Sprintf("%s as %q", notTakenWhy, e.PathNotTaken())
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

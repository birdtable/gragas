package coreapi

import (
	"context"
	"maps"
	"slices"
	"strings"
)

const (
	// maxAsked is the most lines an ignore file may have for them to be
	// asked one by one for the line that leaves a file out.
	maxAsked = 200
	// maxAskedAll is the most such asks of a whole run. Past either bound a
	// finding names the file without its line, and says so.
	maxAskedAll = 1000
)

// patternFile is an ignore file of patterns at the head, with what its own
// patterns leave out, and what each line does alone once it was asked.
type patternFile struct {
	path, folder, text string
	out, taken         map[string]bool
	lines              []map[string]bool
	asked, unsought    bool
	// unasked says the ask for the lines failed, so that none was looked for.
	unasked bool
}

// depth is how far below the root f's folder is.
func (f *patternFile) depth() int {
	if f.folder == "" {
		return 0
	}
	return strings.Count(f.folder, "/") + 1
}

// hits is the row's findings: the files newly left out, those of a folder of
// which every tracked file is left out standing together.
func (p *patternRead) hits(ctx context.Context) []leftOutHit {
	part := p.partly()
	together := map[string][]string{}
	for _, file := range slices.Sorted(maps.Keys(p.now)) {
		if p.newly(file) {
			under := p.wholly(file, part)
			together[under] = append(together[under], file)
		}
	}
	out := p.trouble
	for _, under := range slices.Sorted(maps.Keys(together)) {
		files := together[under]
		if under != "" && len(files) > 1 {
			out = append(out, p.hit(ctx, leftOutHit{path: under, folder: true, under: under, files: files}))
			continue
		}
		for _, file := range files {
			out = append(out, p.hit(ctx, leftOutHit{path: file, under: under, files: []string{file}}))
		}
	}
	return out
}

// newly says whether file, of the project's folder, is left out now and was
// not at the merge base: by no pattern, or by one that a "!" line took back.
func (p *patternRead) newly(file string) bool {
	if p.a.Folder != "" && !strings.HasPrefix(file, p.a.Folder+"/") {
		return false
	}
	return !p.then[file] || p.back[file] && !p.still[file]
}

func (p *patternRead) hit(ctx context.Context, h leftOutHit) leftOutHit {
	h.tool = p.tool
	h.file, h.line, h.unsought, h.unasked = p.by(ctx, h.files[0])
	return h
}

// partly is each folder that holds a tracked file that is not left out.
func (p *patternRead) partly() map[string]bool {
	out := map[string]bool{}
	for file := range p.head {
		if p.now[file] {
			continue
		}
		for i := strings.LastIndexByte(file, '/'); i > 0 && !out[file[:i]]; i = strings.LastIndexByte(file[:i], '/') {
			out[file[:i]] = true
		}
	}
	return out
}

// wholly is the topmost folder above file, below the project's folder, of
// which every tracked file is left out, "" for none.
func (p *patternRead) wholly(file string, part map[string]bool) string {
	parts := strings.Split(file, "/")
	from := 0
	if p.a.Folder != "" {
		from = strings.Count(p.a.Folder, "/") + 1
	}
	for i := from + 1; i < len(parts); i++ {
		if folder := strings.Join(parts[:i], "/"); !part[folder] {
			return folder
		}
	}
	return ""
}

// by is the deepest ignore file that leaves file out, whose word git takes,
// and the last of its lines that does so alone, 0 where no one line does or, with unsought, a bound kept
// them from being asked, with unasked, their ask failed.
func (p *patternRead) by(ctx context.Context, file string) (at string, line int, unsought, unasked bool) {
	deepest := slices.Clone(p.at)
	slices.SortStableFunc(deepest, func(a, b *patternFile) int { return b.depth() - a.depth() })
	for _, f := range deepest {
		if !f.out[file] {
			continue
		}
		p.askLines(ctx, f)
		for i, out := range slices.Backward(f.lines) {
			if out[file] {
				return f.path, i + 1, false, false
			}
		}
		return f.path, 0, f.unsought, f.unasked
	}
	return "", 0, false, false
}

// askLines asks each line of f once what it leaves out alone, the last first,
// which is the one that counts.
func (p *patternRead) askLines(ctx context.Context, f *patternFile) {
	if f.asked {
		return
	}
	f.asked = true
	lines := strings.Split(f.text, "\n")
	if f.unsought = len(lines) > maxAsked; f.unsought {
		return
	}
	f.lines = make([]map[string]bool, len(lines))
	var at []int
	var texts [][]byte
	for i, line := range slices.Backward(lines) {
		if t := strings.TrimSpace(line); t == "" || t[0] == '#' || t[0] == '!' {
			continue
		}
		if *p.asks >= maxAskedAll {
			f.unsought = true
			break
		}
		*p.asks++
		at, texts = append(at, i), append(texts, []byte(line+"\n"))
	}
	if len(texts) == 0 {
		return
	}
	each, err := p.git.ExcludedEach(ctx, p.a.Root, f.folder, texts, true)
	if f.unasked = err != nil; f.unasked {
		return
	}
	for i, m := range each {
		if m.Unwritable {
			continue
		}
		f.lines[at[i]] = map[string]bool{}
		for _, x := range m.Files {
			f.lines[at[i]][x] = true
		}
	}
}

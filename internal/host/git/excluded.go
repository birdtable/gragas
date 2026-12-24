package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// patternsFile is the file of a work folder that holds the patterns Excluded
// matches by.
const patternsFile = "patterns"

// verbListExcluded lists the files of the run's own index that the patterns
// of the file match.
func verbListExcluded() verb {
	return verb{v: gitrun.Verb{Name: "excluded", Args: append(words("ls-files", "-z", "--cached", "--ignored"),
		gitrun.Joined("--exclude-from=", gitrun.Path())),
		Max: maxListing, Objects: true, Index: true}, kinds: []gitrun.Kind{gitrun.Path()}}
}

// verbIgnoreCase is core.ignorecase as git reads it in a run. git config
// takes its action anywhere among its arguments, so gitrun runs it only as a
// write.
func verbIgnoreCase() verb {
	return verb{v: gitrun.Verb{Name: "config-ignorecase", Args: words("config", "--type=bool", "--get", "core.ignorecase"),
		Max: maxStdout, Writes: true}}
}

// Excluded answers the files of the index below folder ("" for the whole of
// root) that git takes patterns, the text of an ignore file of folder, to
// leave out, each by its path from root. Git anchors a pattern at the top of
// an index, so the files are set into an index of the run's own by their
// paths from folder: the repository's index is not written, and no object is.
//
// With fold, ASCII letters of either case are alike: they are made small in
// the patterns and in the index's paths. Without fold the case is exact,
// also where git reads core.ignorecase as true (spell). Every file behind a
// matched path is answered.
func (g *Git) Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) (_ []string, err error) {
	dir, err := dirOf(root)
	if err != nil {
		return nil, err
	}
	prefix := ""
	if folder != "" {
		if err := checkPath(g.cfg.Say, folder); err != nil {
			return nil, err
		}
		prefix = folder + "/"
	}
	files, err := g.Files(ctx, root, "")
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(files, func(f model.Entry) bool { return below(f, prefix) }) {
		return []string{}, nil
	}
	w, err := newWork(g.cfg.Mounts, "", dir)
	if err != nil {
		return nil, g.failed("the patterns' folder could not be made", err)
	}
	defer g.done(w, &err)
	set, noCase, patterns, err := g.spell(ctx, dir, w, patterns, fold)
	if err != nil {
		return nil, err
	}
	info, err := g.indexInfo(files, prefix, set, noCase)
	if err != nil {
		return nil, err
	}
	from, err := writePatterns(g.cfg.Say, w, patterns)
	if err != nil {
		return nil, g.failed("the patterns could not be written", err)
	}
	if _, err := g.run(ctx, dir, verbIndexInfo(), input{index: w.index, hooks: w.hooks, stdin: info}); err != nil {
		return nil, g.answer("git update-index failed", err)
	}
	listed, err := g.run(ctx, dir, verbListExcluded(), input{index: w.index}, from)
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	matched := map[string]bool{}
	for p := range strings.SplitSeq(string(listed), "\x00") {
		matched[p] = p != ""
	}
	out := []string{}
	for _, f := range files {
		if below(f, prefix) && matched[set(f.Path[len(prefix):])] {
			out = append(out, f.Path)
		}
	}
	return slices.Compact(out), nil
}

// below says whether f is a file, no submodule, under prefix.
func below(f model.Entry, prefix string) bool {
	return !f.Submodule && strings.HasPrefix(f.Path, prefix)
}

// speller writes a path as the run's own index holds it.
type speller func(string) string

// spell is how paths and patterns are written for git to match them: as they
// are, by exact case; made small with fold; and without capitals (noCase) by
// exact case where git reads core.ignorecase as true, each capital a byte
// that has no case, so that no two letters are alike whatever the setting
// says. gitrun sets LC_ALL=C for every run, so git folds no other letter.
func (g *Git) spell(ctx context.Context, dir string, w work, patterns []byte, fold bool) (set speller, noCase bool, _ []byte, _ error) {
	var ok bool
	if fold {
		set = lowerASCII
		patterns, ok = foldPatterns(patterns)
	} else {
		alike, err := g.caseAlike(ctx, dir, w)
		if err != nil || !alike {
			return func(s string) string { return s }, false, patterns, err
		}
		set, noCase = caseless, true
		patterns, ok = caselessPatterns(patterns)
	}
	if !ok {
		return nil, false, nil, g.failed("the patterns cannot be matched as asked",
			errors.New("a class, a range or a control byte that cannot be written another way"))
	}
	return set, noCase, patterns, nil
}

// indexInfo is what sets the files below prefix in an index of their own, by
// their paths from it, each written by set. With noCase no path holds a
// control byte: a range of capitals written without case would take it in.
func (g *Git) indexInfo(files []model.Entry, prefix string, set speller, noCase bool) ([]byte, error) {
	var info bytes.Buffer
	in := map[string]bool{}
	for _, f := range files {
		if !below(f, prefix) {
			continue
		}
		rel := f.Path[len(prefix):]
		if noCase && strings.ContainsFunc(rel, func(r rune) bool { return r < 0x20 }) {
			return nil, g.failed("files could not be matched by exact case", fmt.Errorf("%q holds a control byte", clip(g.cfg.Say, []byte(rel))))
		}
		in[set(rel)] = true
		info.WriteString("100644 " + f.Object + "\t" + set(rel) + "\x00")
	}
	// An index holds no path both as a file and as a folder: git would drop
	// one, and it would go unanswered.
	for rel := range in {
		for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
			if in[dir] {
				return nil, g.failed("the patterns cannot be matched with letters of either case alike",
					fmt.Errorf("%q is a file and a folder", clip(g.cfg.Say, []byte(dir))))
			}
		}
	}
	return info.Bytes(), nil
}

// caseAlike says whether git reads core.ignorecase as true in a run in dir.
// Not set, git config exits 1 and prints nothing.
func (g *Git) caseAlike(ctx context.Context, dir string, w work) (bool, error) {
	out, err := g.run(ctx, dir, verbIgnoreCase(), input{hooks: w.hooks})
	if ex, ok := errors.AsType[*gitrun.Exited](err); ok && ex.Code == 1 && len(ex.Stderr) == 0 {
		return false, nil
	}
	if err != nil {
		return false, g.answer("git config could not be read", err)
	}
	return string(out) != "false\n", nil
}

// isStandIn says whether r is one of the bytes that stand for a capital: the
// control bytes but for tab, line feed and carriage return among them.
func isStandIn(r rune) bool { return r >= 0x01 && r <= 0x08 || r >= 0x0e && r <= 0x1f }

// caseless is s with each ASCII capital as its stand-in: A to H as 0x01 to
// 0x08, I to Z as 0x0e to 0x1f, so their order holds and a range stays one.
func caseless(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'A' && c <= 'H':
			b[i] = c - 'A' + 0x01
		case isCapital(c):
			b[i] = c - 'I' + 0x0e
		}
	}
	return string(b)
}

// caselessPatterns is patterns for paths written by caseless. It is false
// where they hold a stand-in already, a named class, a range that holds
// capitals and other bytes, or a tab, a vertical tab, a form feed or a
// carriage return in brackets: a range from one would take the stand-ins in.
func caselessPatterns(patterns []byte) ([]byte, bool) {
	p := string(patterns)
	if strings.ContainsFunc(p, isStandIn) || strings.Contains(p, "[:") || !rangesKeep(p) {
		return nil, false
	}
	for line := range strings.SplitSeq(p, "\n") {
		if sets, _ := brackets(line); slices.ContainsFunc(sets, func(set string) bool { return strings.ContainsAny(set, "\t\v\f\r") }) {
			return nil, false
		}
	}
	return []byte(caseless(p)), true
}

// lowerASCII is s with its ASCII capitals made small, the letters git folds.
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if isCapital(c) {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func isCapital(c byte) bool { return c >= 'A' && c <= 'Z' }

// foldPatterns is patterns for paths whose capitals were made small: the same,
// made small, with the class of capitals as the class of small letters. It is
// false where rangesKeep is.
func foldPatterns(patterns []byte) ([]byte, bool) {
	if !rangesKeep(string(patterns)) {
		return nil, false
	}
	return []byte(strings.ReplaceAll(lowerASCII(string(patterns)), "[:upper:]", "[:lower:]")), true
}

// rangesKeep says whether each range in the brackets of patterns' lines is of
// capitals alone or holds none. It is false too where a "[" finds no end and
// a "]" stands later in its line: git may read a range there that brackets
// does not see.
func rangesKeep(patterns string) bool {
	for line := range strings.SplitSeq(patterns, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		sets, unended := brackets(line)
		if unended {
			return false
		}
		for _, set := range sets {
			if !setKeeps(set) {
				return false
			}
		}
	}
	return true
}

// brackets is what stands between each "[" and its "]" in line, without the
// "!" or "^" that negates it. A "]" first of all is a byte of the set.
// unended says a "[" found no end and a "]" stands later in line.
func brackets(line string) (out []string, unended bool) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '[':
			from := i + 1
			if from < len(line) && (line[from] == '!' || line[from] == '^') {
				from++
			}
			if end := closing(line, from); end > 0 {
				out, i = append(out, line[from:end]), end
			} else {
				unended = unended || strings.Contains(line[i+1:], "]")
			}
		}
	}
	return out, unended
}

// closing is where the set that begins at from in line ends, or 0.
func closing(line string, from int) int {
	for i := from; i < len(line); i++ {
		switch {
		case line[i] == '\\':
			i++
		case strings.HasPrefix(line[i:], "[:"):
			if end := strings.Index(line[i:], ":]"); end > 0 {
				i += end + 1
			}
		case line[i] == ']' && i > from:
			return i
		}
	}
	return 0
}

// setKeeps says whether each range of a set is of capitals alone or holds
// none.
func setKeeps(set string) bool {
	for i := 1; i+1 < len(set); i++ {
		if set[i] != '-' {
			continue
		}
		lo, hi := set[i-1], set[i+1]
		if hi == '\\' && i+2 < len(set) {
			hi = set[i+2]
		}
		if (!isCapital(lo) || !isCapital(hi)) && lo <= 'Z' && hi >= 'A' {
			return false
		}
	}
	return true
}

// writePatterns writes patterns into w and answers the file's path.
func writePatterns(say func(string) string, w work, patterns []byte) (value, error) {
	top, err := os.OpenRoot(w.dir)
	if err != nil {
		return value{}, fmt.Errorf("open the patterns' folder: %w", err)
	}
	err = top.WriteFile(patternsFile, patterns, 0o600)
	if err = errors.Join(err, top.Close()); err != nil {
		return value{}, fmt.Errorf("write the patterns: %w", err)
	}
	return parsePath(say, filepath.Join(w.dir, patternsFile))
}

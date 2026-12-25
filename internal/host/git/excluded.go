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

// matchFolder is the folder of a work folder that holds the repository the
// patterns are matched in, and matchConfig its whole config, by its object
// format. It reads git's case exactly and leaves every protection at git's
// default.
const (
	matchFolder       = "match"
	matchConfig       = "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tignorecase = false\n"
	matchConfigSHA256 = "[core]\n\trepositoryformatversion = 1\n\tbare = false\n\tignorecase = false\n" +
		"[extensions]\n\tobjectformat = sha256\n"
)

// verbMatchIndex sets the files to match in the run's own index.
func verbMatchIndex() verb {
	return verb{v: gitrun.Verb{Name: "match-index", Args: words("update-index", "-z", "--index-info"),
		Max: maxStdout, Objects: true, Stdin: true, Index: true, Writes: true, NoAccount: true}}
}

// verbListTaken lists every path of the run's own index. It has the bound of
// the listing Files starts from, which prints these paths or more, and each
// with its mode and object name, so Files meets the bound first.
func verbListTaken() verb {
	return verb{v: gitrun.Verb{Name: "taken", Args: words("ls-files", "-z", "--cached"),
		Max: maxListing, Objects: true, Index: true, NoAccount: true}}
}

// verbListExcluded lists the files of the run's own index that the patterns
// of the file match.
func verbListExcluded() verb {
	return verb{v: gitrun.Verb{Name: "excluded", Args: append(words("ls-files", "-z", "--cached", "--ignored"),
		gitrun.Joined("--exclude-from=", gitrun.Path())),
		Max: maxListing, Objects: true, Index: true, NoAccount: true}, kinds: []gitrun.Kind{gitrun.Path()}}
}

// Excluded answers the files of the index below folder ("" for the whole of
// root) that git takes patterns, the text of an ignore file of folder, to
// leave out, each by its path from root. Git anchors a pattern at the top of
// an index, so the files are set, by their paths from folder, into the index
// of a repository of the run's own: the project's repository is not
// written, and its config has no say in the match.
//
// With fold, ASCII letters of either case are alike: they are made small in
// the patterns and in the index's paths. Without fold the case is exact.
// gitrun sets LC_ALL=C for every run, so git folds no other letter. Every
// file behind a matched path is answered.
func (g *Git) Excluded(ctx context.Context, root model.Root, folder string, patterns []byte, fold bool) ([]string, error) {
	out, err := g.ExcludedEach(ctx, root, folder, [][]byte{patterns}, fold)
	if err != nil {
		return nil, err
	}
	if out[0].Unwritable {
		return nil, g.failed("the patterns cannot be matched as asked",
			errors.New("a range that cannot be written without case"))
	}
	return out[0].Files, nil
}

// ExcludedEach is Excluded for each of texts, the files listed and set into
// one index once, and nothing carried from a text to the next. A text that
// cannot be written without case is answered Unwritable. An error is for
// every text.
func (g *Git) ExcludedEach(ctx context.Context, root model.Root, folder string, texts [][]byte, fold bool) (_ []model.Match, err error) {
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
	out := make([]model.Match, len(texts))
	if !slices.ContainsFunc(files, func(f model.Entry) bool { return below(f, prefix) }) {
		for i := range out {
			out[i].Files = []string{}
		}
		return out, nil
	}
	set, spelled, written := spell(texts, fold)
	for i := range out {
		out[i].Unwritable = !written[i]
	}
	if !slices.Contains(written, true) {
		return out, nil
	}
	w, err := newWork(g.cfg.Mounts, "", dir)
	if err != nil {
		return nil, g.failed("the patterns' folder could not be made", err)
	}
	defer g.done(w, &err)
	info, err := g.indexInfo(files, prefix, set)
	if err != nil {
		return nil, err
	}
	repo, err := g.matchRepo(ctx, w, files)
	if err != nil {
		return nil, err
	}
	if _, err := g.run(ctx, repo, verbMatchIndex(), input{index: w.index, hooks: w.hooks, stdin: info}); err != nil {
		return nil, g.answer("git update-index failed", err)
	}
	m := matching{repo: repo, w: w, files: files, prefix: prefix, set: set}
	if err := g.allTaken(ctx, m); err != nil {
		return nil, err
	}
	for i, patterns := range spelled {
		if !written[i] {
			continue
		}
		if out[i].Files, err = g.matched(ctx, m, patterns); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// matching is the run's own index, and the files that were handed to it.
type matching struct {
	repo   string
	w      work
	files  []model.Entry
	prefix string
	set    speller
}

// matched is the files below prefix that patterns match in the index.
func (g *Git) matched(ctx context.Context, m matching, patterns []byte) ([]string, error) {
	from, err := writePatterns(g.cfg.Say, m.w, patterns)
	if err != nil {
		return nil, g.failed("the patterns could not be written", err)
	}
	listed, err := g.run(ctx, m.repo, verbListExcluded(), input{index: m.w.index}, from)
	if err != nil {
		return nil, g.answer("git ls-files failed", err)
	}
	matched := map[string]bool{}
	for p := range strings.SplitSeq(string(listed), "\x00") {
		matched[p] = p != ""
	}
	out := []string{}
	for _, f := range m.files {
		if below(f, m.prefix) && matched[m.set(f.Path[len(m.prefix):])] {
			out = append(out, f.Path)
		}
	}
	return slices.Compact(out), nil
}

// allTaken is an error unless the run's own index holds every file below
// prefix that was handed to it. git update-index --index-info skips a path it
// does not take, as git does git~1 under core.protectNTFS, and still
// exits 0: the file would be matched by no pattern, and left out of the
// answer without a word.
func (g *Git) allTaken(ctx context.Context, m matching) error {
	out, err := g.run(ctx, m.repo, verbListTaken(), input{index: m.w.index})
	if err != nil {
		return g.answer("git ls-files failed", err)
	}
	taken := map[string]bool{}
	for p := range strings.SplitSeq(string(out), "\x00") {
		taken[p] = true
	}
	var missing []string
	for _, f := range m.files {
		if below(f, m.prefix) && !taken[m.set(f.Path[len(m.prefix):])] {
			missing = append(missing, f.Path)
		}
	}
	if len(missing) > 0 {
		return g.failed("files could not be matched against the patterns",
			&notTaken{count: len(missing), first: clip(g.cfg.Say, []byte(missing[0]))})
	}
	return nil
}

// notTaken is the cause of a question left unanswered because git did not take
// the paths of count files; first is the first of them, masked and cut.
type notTaken struct {
	count int
	first string
}

func (e *notTaken) Error() string {
	return fmt.Sprintf("git did not take %d of them, the first %q", e.count, e.first)
}

// PathNotTaken is the first path, for a caller that says its own way out.
func (e *notTaken) PathNotTaken() string { return e.first }

// below says whether f is a file, no submodule, under prefix.
func below(f model.Entry, prefix string) bool {
	return !f.Submodule && strings.HasPrefix(f.Path, prefix)
}

// speller writes a path as the run's own index holds it.
type speller func(string) string

// spell is how paths and patterns are written for git to match them: as they
// are, by exact case; made small with fold. written says of each of texts
// whether it could be.
func spell(texts [][]byte, fold bool) (set speller, out [][]byte, written []bool) {
	out, written = slices.Clone(texts), make([]bool, len(texts))
	if !fold {
		for i := range written {
			written[i] = true
		}
		return func(s string) string { return s }, out, written
	}
	for i, patterns := range texts {
		out[i], written[i] = foldPatterns(patterns)
	}
	return lowerASCII, out, written
}

// matchRepo makes the repository of the run's own in w, of the object
// format of files, and answers its folder. It is not bare: git lists what
// patterns match in a work tree alone, and this one stays empty.
func (g *Git) matchRepo(ctx context.Context, w work, files []model.Entry) (string, error) {
	repo := filepath.Join(w.dir, matchFolder)
	in, err := os.OpenRoot(w.dir)
	if err == nil {
		err = errors.Join(private(in, matchFolder), in.Close())
	}
	if err != nil {
		return "", g.failed("the patterns' repository could not be made", err)
	}
	if _, err := g.run(ctx, repo, verbInitPlace(), input{hooks: w.hooks}); err != nil {
		return "", g.answer("git init of the patterns' repository failed", err)
	}
	config := matchConfig
	if len(files[0].Object) == 64 {
		config = matchConfigSHA256
	}
	top, err := os.OpenRoot(filepath.Join(repo, ".git"))
	if err != nil {
		return "", g.failed("the patterns' repository could not be opened", err)
	}
	err = top.WriteFile("config", []byte(config), 0o600)
	if err = errors.Join(err, top.Close()); err != nil {
		return "", g.failed("the patterns' repository could not be set up", err)
	}
	return repo, nil
}

// indexInfo is what sets the files below prefix in an index of their own, by
// their paths from it, each written by set.
func (g *Git) indexInfo(files []model.Entry, prefix string, set speller) ([]byte, error) {
	var info bytes.Buffer
	in := map[string]bool{}
	for _, f := range files {
		if !below(f, prefix) {
			continue
		}
		rel := f.Path[len(prefix):]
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

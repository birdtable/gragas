package coreapi

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// judgeFileLine is what a line of an ignore file leaves out. A fingerprint
// names a file and a rule of the tool: it wants a waiver, at exactly that file, of
// each rule whose binding names that rule of the tool and of each must rule
// that holds the tool's whole set, or, where neither is, of each must rule
// the tool holds. A line that is not read so, and an ignore file that is a
// link or cannot be read, is cleared by no waiver: it would be a yes to words
// nobody has seen. The line has no place to cite a waiver, and a waiver over
// the ignore file clears nothing.
func (s suppressions) judgeFileLine(c audit.Counted, f ignoreForm) []silenced {
	var file, rule string
	read := false
	if f.list == listFingerprint {
		file, rule, _, read = fingerprint(c.Text)
	}
	book := s.book()
	var out []silenced
	for _, x := range s.leftOut(f.tool, rule, read, book) {
		over := s.within(file)
		x.entry, x.at = rule, over
		switch {
		case c.Line == 0:
			x.entry, x.why = "the file", "is a link or cannot be read, which no skip clears"
			x.mend = "put a plain file that can be read in its place, or the folder itself where a folder above it is a link"
		case !read:
			x.entry, x.why = "a line that is no fingerprint", "cannot be read, which no skip clears"
			x.mend = "mend the line or take it out"
		case over == "":
			// no path of the project names a file outside its folder
			x.at = "."
			x.why = "names a file outside the project's folder, which only a skip of the whole project clears"
			x.cleared = slices.ContainsFunc(s.skips, func(k model.Skip) bool {
				return project.SkipMisses(k, x.rule.ID, "", s.today) == ""
			})
		default:
			x.why = "has no skip at exactly " + s.say(file)
			x.cleared = project.SkippedAt(s.skips, x.rule.ID, over, s.today)
		}
		out = append(out, x)
	}
	return out
}

// fingerprinted is each rule and path, from the project's folder, that a
// fingerprint line of an ignore file that was read leaves out, a new line or
// one from before the merge base.
func (s suppressions) fingerprinted(lines *ignoreLines) map[[2]string]bool {
	out := map[[2]string]bool{}
	forms := ignoreForms(s.rows)
	for _, c := range slices.Concat(lines.newLines(), lines.oldLines()) {
		f := forms[c.Kind]
		if f.list != listFingerprint || c.Line == 0 {
			continue
		}
		file, rule, _, read := fingerprint(c.Text)
		if !read {
			continue
		}
		for _, x := range s.leftOut(f.tool, rule, read, s.book()) {
			out[[2]string{string(x.rule.ID), s.within(file)}] = true
		}
	}
	return out
}

// leftOut is the rules a line of tool's ignore file silences. A binding's key
// with a "." is a key of the tool's config, which holds its whole set: no
// rule of a tool is written so.
func (s suppressions) leftOut(tool, rule string, read bool, book map[string]model.Rule) []silenced {
	var held, named []silenced
	seen := map[string]bool{}
	for _, b := range s.bound {
		if b.Tool != tool || b.Off || seen[b.Rule] {
			continue
		}
		seen[b.Rule] = true
		x := silenced{rule: book[b.Rule], tool: tool}
		names, whole := false, false
		for _, o := range s.bound {
			if o.Tool == tool && !o.Off && o.Rule == b.Rule {
				names = names || o.Key == rule
				whole = whole || strings.Contains(o.Key, ".")
			}
		}
		held = append(held, x)
		if read && (names || whole && isMust(x.rule)) {
			named = append(named, x)
		}
	}
	if len(named) > 0 {
		return named
	}
	if must := slices.DeleteFunc(slices.Clone(held), func(x silenced) bool { return !isMust(x.rule) }); len(must) > 0 {
		return must
	}
	return held
}

// fingerprint is the file and the rule a fingerprint names, written
// [<commit>:]<file>:<rule>:<line> and read from the right, since a file's
// name may hold ":". The file is a clean path inside the repository, as
// written: the tool may read another spelling as another file.
func fingerprint(line string) (file, rule string, commit, ok bool) {
	head, number, ok := strings.CutLast(line, ":")
	if !ok || number == "" || strings.Trim(number, "0123456789") != "" {
		return "", "", false, false
	}
	file, rule, ok = strings.CutLast(head, ":")
	if !ok || rule == "" {
		return "", "", false, false
	}
	if first, rest, found := strings.Cut(file, ":"); found && len(first) == 40 && strings.Trim(first, "0123456789abcdef") == "" {
		file, commit = rest, true
	}
	if file == "." || !fs.ValidPath(file) || strings.Contains(file, `\`) || strings.ContainsFunc(line, func(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }) {
		return "", "", false, false
	}
	return file, rule, commit, true
}

// linked notes the ignore files that are links, which are not read, and those
// a tool would read at the project's folder where that folder, or one above
// it, is a link.
func (l *ignoreLines) linked(a RepoAudit, tracked []audit.Tracked) {
	if l == nil {
		return
	}
	for _, t := range tracked {
		switch {
		case !t.Link:
		case a.ignoreFile(t.Path):
			l.links = append(l.links, t.Path)
		case a.Folder == t.Path || strings.HasPrefix(a.Folder, t.Path+"/"):
			for _, c := range a.Counting {
				for _, name := range c.Ignores {
					l.links = append(l.links, path.Join(a.Folder, name))
				}
			}
		}
	}
}

// unread makes each ignore file that is a link, or that was not read (lost),
// a new line that cannot be read, so it is never taken for no lines.
func (l *ignoreLines) unread(a RepoAudit, lost map[string]string) {
	if l == nil {
		return
	}
	for _, p := range slices.Concat(l.links, slices.Sorted(maps.Keys(lost))) {
		for _, c := range a.Counting {
			for _, name := range c.Ignores {
				if strings.EqualFold(path.Base(p), name) {
					l.New = append(l.New, audit.Counted{Kind: audit.DirectiveKind(name), File: p})
				}
			}
		}
	}
}

// anyCommit is the row that counts the old fingerprints that name no commit:
// each leaves out whatever its rule finds at its line from now on.
func anyCommit(old []audit.Counted, forms map[string]ignoreForm) []string {
	n := 0
	for _, c := range old {
		if forms[c.Kind].list != listFingerprint {
			continue
		}
		if _, _, commit, ok := fingerprint(c.Text); ok && !commit {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return []string{fmt.Sprintf("lines of an ignore file from before the merge base that name no commit: %d (each also leaves out a new finding of its rule at its line)", n)}
}

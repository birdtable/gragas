package audit

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
)

// offRow is a finding of an exception that turns its binding off for the paths
// where names. soft says its rule fails no run.
type offRow struct {
	finding Finding
	where   string
	soft    bool
}

// saysLeftOut adds row, of an exception x that turns b off for its paths, to
// res: as waived where every folder x names has a row of the rule, and else
// among the findings foldOff may make one. Where a path of x names no folder,
// the config's name has to have a row too, as for any setting.
func saysLeftOut(in Input, c config, b Binding, x plugin.Except, row offRow, res *Result) {
	folders, unnamed := leftOut(in.Tracked, path.Join(in.Dir, path.Dir(c.File)), x)
	until, waived := foldersExempt(in, b.Rule, path.Dir(c.File), folders)
	if waived && (unnamed || len(folders) == 0) {
		to, cleared := lookup(in, b.Rule, c.File)
		until, waived = sooner(until, to), cleared
	}
	if waived {
		res.Exempt = append(res.Exempt, Exempt{row.finding, until})
		return
	}
	res.Findings = append(res.Findings, row.finding)
	// The finding of a skipped rule is left out later, and would take with it
	// the others it stood for.
	if in.Skipped == nil || !in.Skipped(b.Rule) {
		*in.off = append(*in.off, row)
	}
}

// leftOut are the folders the paths of x name, from the config's folder, and
// whether one of them names none; base is the config's folder among the
// tracked files. A glob names the plain names it has before a pattern. One
// that begins with ** and then has such names means a folder of those names at
// any depth: each that holds a tracked file it matches. A file's own name is
// no folder, another glob that begins with a pattern names none, and neither
// does an outside list.
func leftOut(t TrackedFiles, base string, x plugin.Except) (folders []string, unnamed bool) {
	add := func(folder string) {
		if !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	for _, g := range x.Files {
		parts := strings.Split(g, "/")
		lead := 0
		for lead < len(parts) && parts[lead] == "**" {
			lead++
		}
		n := slices.IndexFunc(parts[lead:], isPattern)
		switch {
		case n < 1:
			unnamed = true
		case lead == 0:
			add(path.Join(parts[:n]...))
		default:
			for _, folder := range reachedFolders(t, base, g, parts[lead:lead+n]) {
				add(folder)
			}
		}
	}
	return folders, unnamed || len(x.Files) == 0
}

func isPattern(part string) bool { return strings.ContainsAny(part, `*?[{(!\\`) }

// reachedFolders are the folders below base that end in names and hold a
// tracked file glob matches, each from base.
func reachedFolders(t TrackedFiles, base, glob string, names []string) []string {
	g, err := pathglob.Parse(glob)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range t.Paths {
		rel, ok := p, true
		if base != "." {
			rel, ok = strings.CutPrefix(p, base+"/")
		}
		if !ok || !g.Match(rel) {
			continue
		}
		parts := strings.Split(rel, "/")
		for end := len(names); end < len(parts); end++ {
			if slices.Equal(parts[end-len(names):end], names) {
				out = append(out, path.Join(parts[:end]...))
			}
		}
	}
	return out
}

// foldersExempt says whether a row of rule clears each of folders below dir,
// and until when the first of those rows runs out.
func foldersExempt(in Input, rule, dir string, folders []string) (until string, ok bool) {
	for _, folder := range folders {
		if in.ExemptFolder == nil {
			return "", false
		}
		to, cleared := in.ExemptFolder(rule, path.Join(dir, folder))
		if !cleared {
			return "", false
		}
		until = sooner(until, to)
	}
	return until, true
}

// sooner is the earlier of two days, one of which may be none.
func sooner(a, b string) string {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

// foldOff makes one finding of the rules that exceptions turn off for the same
// paths: a folder a tool is told to ignore is one thing to put right. It names
// a rule that fails the run where one of them does, so the one finding fails
// as they did, and it names no key, which marks it as several. A waived rule
// has its own row and is none of them.
func (res *Result) foldOff(rows []offRow) {
	for len(rows) > 0 {
		var same []offRow
		same, rows = splitAlike(rows)
		res.fold(same)
	}
}

// splitAlike are the rows of the first one's tool, file and paths, and the rest.
func splitAlike(rows []offRow) (same, rest []offRow) {
	first := rows[0]
	for _, r := range rows {
		if r.where == first.where && r.finding.Tool == first.finding.Tool && r.finding.File == first.finding.File {
			same = append(same, r)
		} else {
			rest = append(rest, r)
		}
	}
	return same, rest
}

// fold puts one finding in the place of those of same, where they are of more
// than one rule.
func (res *Result) fold(same []offRow) {
	var rules []string
	rep := same[0]
	for _, r := range same {
		if !slices.Contains(rules, r.finding.Rule) {
			rules = append(rules, r.finding.Rule)
		}
		if rep.soft && !r.soft {
			rep = r
		}
	}
	if len(rules) < 2 {
		return
	}
	one := rep.finding
	one.Key = ""
	one.Missing = fmt.Sprintf("%d rules are off %s: %s", len(rules), same[0].where, strings.Join(rules, ", "))
	at := slices.Index(res.Findings, same[0].finding)
	for _, r := range same {
		if j := slices.Index(res.Findings, r.finding); j >= 0 {
			res.Findings = slices.Delete(res.Findings, j, j+1)
		}
	}
	res.Findings = slices.Insert(res.Findings, at, one)
}

package coreapi

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
)

// bareBuild is the text of one built file as the build writes it with nothing
// the project's own file says.
type bareBuild func(context.Context) (string, error)

// keepBare keeps, for each file of files the build of tool answered, the way
// to build it again with nothing the project's own file says.
func (c *placedCheck) keepBare(tool string, own ownSettings, one toPlace, files []project.PlaceFile) {
	if !slices.Contains(one.builds, tool) {
		return
	}
	own.bare = true
	in := c.in
	for _, f := range files {
		if f.Tool != tool {
			continue
		}
		name := f.Name
		c.bare[path.Join(c.l.Folder, f.Path())] = func(ctx context.Context) (string, error) {
			got, err := own.built(ctx, one, in)
			if err != nil {
				return "", err
			}
			at := slices.IndexFunc(got.files, func(g project.PlaceFile) bool { return g.Tool == tool && g.Name == name })
			if at < 0 {
				return "", errors.New("the build wrote no " + name)
			}
			return string(got.files[at].Data), nil
		}
	}
}

// lessRows takes each row of taken out of the rows of each file of rows once,
// by kind and text, so no file uses up another's.
func lessRows(rows, taken []audit.Counted) []audit.Counted {
	byFile := map[string]map[[2]string]int{}
	var out []audit.Counted
	for _, c := range rows {
		left, seen := byFile[c.File]
		if !seen {
			left = map[[2]string]int{}
			for _, t := range taken {
				left[[2]string{t.Kind, t.Text}]++
			}
			byFile[c.File] = left
		}
		if k := [2]string{c.Kind, c.Text}; left[k] > 0 {
			left[k]--
			continue
		}
		out = append(out, c)
	}
	return out
}

// onlyLeft is the merge base's rows of the built file at, less those that no
// row of the head's of the same kind and text is left for, one for one. So a
// row an older build wrote makes up for no new one, and someone who swaps one
// exclusion for another in the project's own file is told of the new one.
func onlyLeft(was, head []audit.Counted, at string) []audit.Counted {
	left := map[[2]string]int{}
	for _, c := range head {
		if c.File == at {
			left[[2]string{c.Kind, c.Text}]++
		}
	}
	var out []audit.Counted
	for _, c := range was {
		if c.File == at {
			k := [2]string{c.Kind, c.Text}
			if left[k] == 0 {
				continue
			}
			left[k]--
		}
		out = append(out, c)
	}
	return out
}

// movedRows reads the merge base's rows of a built file that the head holds no row
// of as rows of the built file of the same name that the head has and the base
// lacks, of this project or of another, so a folder that moved keeps its rows.
// Where more than one such file could be it, none is taken and the rows are left
// out. With none, they are read as the rows of one of at of that name, or left
// out. others are the files not of at that rows were moved to.
func movedRows(was, head []audit.Counted, at []string) (_ []audit.Counted, others []string) {
	had, held := map[string]bool{}, map[string]bool{}
	for _, c := range was {
		had[c.File] = true
	}
	for _, c := range head {
		held[c.File] = true
	}
	var out []audit.Counted
	for _, c := range was {
		_, name, built := strings.Cut(c.File, presetsAt)
		if !built || held[c.File] || slices.Contains(at, c.File) {
			out = append(out, c)
			continue
		}
		named := func(p string) bool { return strings.HasSuffix(p, presetsAt+name) }
		var moved []string
		for p := range held {
			if named(p) && !had[p] {
				moved = append(moved, p)
			}
		}
		if i := slices.IndexFunc(at, named); len(moved) == 0 && i >= 0 {
			moved = []string{at[i]}
		}
		if len(moved) != 1 {
			continue
		}
		c.File = moved[0]
		out = append(out, c)
		if !slices.Contains(at, c.File) && !slices.Contains(others, c.File) {
			others = append(others, c.File)
		}
	}
	return out, others
}

// lessBuilt takes out of each built file the rows its plugin writes there
// without the project's own words: the build is asked only where rows of the
// file are left. A build that fails is said in unsaid, and every row the head's
// file holds is counted.
func (a RepoAudit) lessBuilt(ctx context.Context, count func(audit.Doc) []audit.Counted, was, head []audit.Counted) (_, _ []audit.Counted, unsaid []string) {
	at := make([]string, 0, len(a.Bare))
	for p := range a.Bare {
		at = append(at, p)
	}
	slices.Sort(at)
	was, others := movedRows(was, head, at)
	for _, p := range others {
		was = onlyLeft(was, head, p)
	}
	for _, p := range at {
		here := func(c audit.Counted) bool { return c.File == p }
		if slices.ContainsFunc(head, here) {
			text, err := a.Bare[p](ctx)
			if err != nil {
				unsaid = append(unsaid, "the rows gragas writes into "+p+" were not told from the project's own, so all of them are counted: "+err.Error())
			} else {
				own := slices.DeleteFunc(slices.Clone(head), func(c audit.Counted) bool { return !here(c) })
				rest := lessRows(own, count(audit.Doc{Path: p, Text: text}))
				head = append(slices.DeleteFunc(slices.Clone(head), here), rest...)
			}
		}
		was = onlyLeft(was, head, p)
	}
	return was, head, unsaid
}

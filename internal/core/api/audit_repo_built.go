package coreapi

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// bareBuild is the text of one built file as the build writes it with nothing
// the project's own file says.
type bareBuild func(context.Context) (string, error)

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
// of as rows of the head's built file of the same name, one of at, so a folder
// that moved keeps its rows and nothing more: with no such file they are left
// out, and make up for no new row anywhere else.
func movedRows(was, head []audit.Counted, at []string) []audit.Counted {
	held := map[string]bool{}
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
		if i := slices.IndexFunc(at, func(p string) bool { return strings.HasSuffix(p, presetsAt+name) }); i >= 0 {
			c.File = at[i]
			out = append(out, c)
		}
	}
	return out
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
	was = movedRows(was, head, at)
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

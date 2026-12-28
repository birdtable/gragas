package coreapi

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
)

// ignoreLines are the tools' ignore comments of the work tree: New, those the
// merge base does not have, and Old, those it has. The counting pass gives
// them; with no merge base it gives none.
type ignoreLines struct {
	ends     []string
	New, Old []audit.Counted
	// flags is the hook and CI lines that pass a tool an ignore list
	// (flagged), each of its flag's kind.
	flags []flagged
	// leftOut is what ignore files of patterns newly leave out (patterned).
	leftOut []leftOutHit
	// binds says whether a rule of the project binds the tool, nil for all.
	binds func(tool string) bool
	// asks counts the run's asks by line of the ignore files of patterns.
	asks int
	// here is the files the head holds, by path.
	here map[string]bool
	// links is the ignore files that are links (linked).
	links []string
	// clears says a waiver stands for a new one, which the counts then leave
	// out too: one yes, in one place.
	clears func(audit.Counted) bool
	// whole says New and Old hold every ignore comment and ignore file line:
	// the merge base was compared, and no file was left unread.
	whole bool
}

// compared notes what the counts read, once they held head to the merge base:
// lost are the files of head that gave no text, and left those too large or
// unreadable at the base, whose lines were taken out of head. unsaid is what
// the counts could not tell: the release's own lines are then still among them.
func (l *ignoreLines) compared(a RepoAudit, lost map[string]string, left map[string]bool, unsaid []string) {
	if l == nil {
		return
	}
	l.whole = len(unsaid) == 0 && len(left) == 0 && len(l.links) == 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(lost)), a.counted)
}

// isIgnore says whether a counted line is a tool's ignore comment.
func isIgnore(c audit.Counted) bool { return strings.HasSuffix(c.Kind, audit.DirectiveKind("")) }

// holds notes the files the head holds, which take pairs by.
func (l *ignoreLines) holds(takes []take) {
	if l == nil {
		return
	}
	l.here = map[string]bool{}
	for _, t := range takes {
		l.here[t.Path] = true
	}
}

// take splits head's ignore comments by whether was holds them, by what they
// say and not where they stand, so a moved line is not a new one. A line of
// was pays for one in its own file, and for one elsewhere only where the
// head holds that file no more. It gives back head less the new ones a
// waiver clears.
func (l *ignoreLines) take(was, head []audit.Counted) []audit.Counted {
	if l == nil {
		return head
	}
	stayed, moved := map[[3]string]int{}, map[[3]string]int{}
	for _, c := range was {
		if l.here[c.File] {
			stayed[[3]string{c.Kind, c.Text, c.File}]++
		} else {
			moved[[3]string{c.Kind, c.Text}]++
		}
	}
	old := make([]bool, len(head))
	for i, c := range head {
		if k := [3]string{c.Kind, c.Text, c.File}; stayed[k] > 0 {
			stayed[k]--
			old[i] = true
		}
	}
	var kept []audit.Counted
	for i, c := range head {
		if k := [3]string{c.Kind, c.Text}; !old[i] && moved[k] > 0 {
			moved[k]--
			old[i] = true
		}
		switch {
		case !isIgnore(c):
		case old[i]:
			l.Old = append(l.Old, c)
		default:
			l.New = append(l.New, c)
			if l.clears != nil && l.clears(c) {
				continue
			}
		}
		kept = append(kept, c)
	}
	return kept
}

func (l *ignoreLines) newLines() []audit.Counted {
	if l == nil {
		return nil
	}
	return l.New
}

func (l *ignoreLines) oldLines() []audit.Counted {
	if l == nil {
		return nil
	}
	return l.Old
}

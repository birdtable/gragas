package coreapi

// The recorded lines of the project's own that are no longer in its files, which
// a person who leaves puts back by hand. gragas does not know why a line went.

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// leavePutBackTitle heads those lines.
const leavePutBackTitle = "recorded lines of yours that are no longer in your files, to put back by hand"

// putBackSaid are the recorded lines whose text is not in its file now, each
// with its file, and each value that was recorded as gone.
func (r *leaveRun) putBackSaid(say func(string) string) []string {
	top, below := r.repository()
	at := func(file string) string {
		if below != "" {
			file = strings.TrimPrefix(file, below+"/")
		}
		return shownParts("/", file, say)
	}
	kept, _ := textAndValues(r.record.Lines)
	texts, values := textAndValues(r.record.Gone)
	want := slices.Concat(kept, texts)
	missing, why := r.unheld(top, kept, texts)

	// one line of a file that was weaker than two rules is said once
	type row struct {
		file, text string
		everywhere bool
	}
	type of struct {
		row
		tool, rule, folder string
	}
	each, times := map[of]int{}, map[row]int{}
	var rows []row
	for _, i := range missing {
		l := want[i]
		k := row{l.File, l.Text, l.Everywhere}
		if times[k] == 0 {
			rows = append(rows, k)
		}
		each[of{k, l.Tool, l.Rule, l.Folder}]++
		times[k] = max(times[k], each[of{k, l.Tool, l.Rule, l.Folder}])
	}
	slices.SortStableFunc(rows, func(a, b row) int { return strings.Compare(a.file, b.file) })
	var out []string
	for _, k := range rows {
		said := at(k.file)
		if k.everywhere {
			said += ", everywhere"
		}
		if reason, unread := why[k.file]; unread && reason == "" {
			said += ", which is gone"
		} else if unread {
			said += ", which could not be read"
		}
		said += ": " + saidLine(k.text, say)
		for range times[k] {
			out = append(out, said)
		}
	}
	return valuesSaid(out, values, below, at, say)
}

// valuesSaid is out with each recorded value that is gone, said once.
func valuesSaid(out []string, values []project.WeakerLine, below string, at, say func(string) string) []string {
	for _, l := range values {
		where := at(l.File)
		if l.Everywhere {
			where += ", everywhere"
		} else if l.Folder != "" && l.Folder != below {
			where += ", in " + at(l.Folder)
		}
		said := where + ": the value " + saidLine(l.Theirs, say) + " was recorded and is gone, and gragas can't tell whether it is back"
		if !slices.Contains(out, said) {
			out = append(out, said)
		}
	}
	return out
}

// unheld answers the places, in kept followed by texts, of the lines their
// files don't hold, and why a file was not read. A line a recorded one has is
// not there for a gone one of another folder.
func (r *leaveRun) unheld(top model.Root, kept, texts []project.WeakerLine) ([]int, map[string]string) {
	missing, why := unheldWeaker(r.p.Tree, top, nil, kept)
	dropped, whyDropped := unheldWeaker(r.p.Tree, top, kept, texts)
	for _, i := range dropped {
		missing = append(missing, len(kept)+i)
	}
	maps.Copy(why, whyDropped)
	return missing, why
}

// repository is the root the record's paths are from, and where the project's
// folder lies below it: the project's own folder where there is no repository.
func (r *leaveRun) repository() (model.Root, string) {
	below, err := project.FolderBelow(r.p.Tree, string(r.root))
	if err != nil || below == "" {
		return r.root, ""
	}
	top, err := r.p.Tree.Locate(string(r.root), ".git")
	if err != nil {
		return r.root, ""
	}
	return top, below
}

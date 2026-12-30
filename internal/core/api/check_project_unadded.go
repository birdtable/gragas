package coreapi

// The placed files git does not track, which check holds only once it does.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const unaddedWhy = "its placed file is not tracked: add it to git, then check again"

// sayUnadded marks each row of a tool that was not judged, and that has a
// placed file of the lock standing outside what git tracks, with the folder of
// the placed files, for the line that adds it, and says why. A row of the
// placed cause is one of them: that cause comes before the tool's, so its line
// is the one the run ends on. A row held by another cause of its own, as a tool
// to install, is left to that cause, and one about another file git does not
// track keeps that file. Where history could not be read, nothing is said.
// Risk: a new project whose first check ends not ready with no way out.
func sayUnadded(tree port.Tree, l project.Loaded, start string, tracked audit.TrackedFiles, names *format.Names, rows []model.NotChecked) {
	if !tracked.Known || l.Records.Lock.ReleaseVersion() == "" {
		return
	}
	files, tools := unadded(tree, l, tracked)
	folders, hidden := addPlaced(l.Root, model.Root(start), files, func(s string) string { return textSaid(names, s) }, func(string) bool { return false })
	// every file is of the one project, so of its one folder
	folder := ""
	if !hidden && len(folders) == 1 {
		folder = shellWord(folders[0])
	}
	for i := range rows {
		row := &rows[i]
		if !tools[row.Tool] || row.Bindings == 0 {
			continue
		}
		_, placed := project.PlacedIn(strings.Trim(row.Untracked, "'"))
		ownCause := row.Cause != "" && row.Cause != model.CauseTool && row.Cause != model.CausePlaced
		if !placed && (row.Untracked != "" || ownCause) {
			continue
		}
		if !strings.Contains(row.Msg, "not tracked") {
			// a row ends on the rules it leaves unjudged
			said, _, _ := strings.Cut(row.Msg, "; not judged: ")
			row.Msg = said + "; " + unaddedWhy + strings.TrimPrefix(row.Msg, said)
		}
		if folder != "" {
			row.Untracked = folder
		}
	}
}

// unadded is the placed files of the lock that stand and git does not track,
// as paths of the root, and the tools they are of.
func unadded(tree port.Tree, l project.Loaded, tracked audit.TrackedFiles) (files []string, tools map[string]bool) {
	tools = map[string]bool{}
	for _, h := range l.Records.Lock.Tools {
		at := path.Join(l.Folder, h.Path)
		if !project.Placed(h.Path) || slices.Contains(tracked.Paths, at) {
			continue
		}
		if seen, err := tree.Stat(l.Root, at); err != nil || seen.Dir {
			continue
		}
		tools[project.PlacedTool(h.Path)] = true
		files = append(files, at)
	}
	return files, tools
}

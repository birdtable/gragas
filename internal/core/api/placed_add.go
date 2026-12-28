package coreapi

// The line that adds placed files to git, which a run that wrote one ends on.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// AddPlaced is the git command that adds the folders of the placed files among
// wrote, "" where none of them is a placed file.
func AddPlaced(wrote []string) string {
	var folders []string
	for _, at := range wrote {
		part, ok := project.PlacedIn(at)
		if !ok {
			continue
		}
		folder := path.Join(part, ".gragas/presets")
		if strings.Contains(folder, " ") {
			folder = "'" + folder + "'"
		}
		folders = append(folders, folder)
	}
	if len(folders) == 0 {
		return ""
	}
	slices.Sort(folders)
	return "git add " + strings.Join(slices.Compact(folders), " ")
}

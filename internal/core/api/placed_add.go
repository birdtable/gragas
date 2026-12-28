package coreapi

// The line that adds placed files to git, which a run that wrote one ends on.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// AddPlaced is the git command that adds the folders of the placed files among
// wrote, paths of the change's root, as typed in the folder here. It is "" where
// none of them is a placed file, and where mask hides a part of a folder's name:
// hidden says so, since no line can then carry the folder.
func (c *Change) AddPlaced(here model.Root, wrote []string, mask func(string) string) (command string, hidden bool) {
	return addPlaced(c.root, here, wrote, mask)
}

func addPlaced(root, here model.Root, wrote []string, mask func(string) string) (string, bool) {
	var folders []string
	for _, at := range wrote {
		part, ok := project.PlacedIn(at)
		if !ok {
			continue
		}
		folder := path.Join(part, ".gragas/presets")
		folder = relative(string(here), path.Join(string(root), folder))
		if mask != nil && slices.ContainsFunc(append(strings.Split(folder, "/"), folder), func(s string) bool { return mask(s) != s }) {
			return "", true
		}
		folders = append(folders, model.ShellWord(folder))
	}
	if len(folders) == 0 {
		return "", false
	}
	slices.Sort(folders)
	return "git add -- " + strings.Join(slices.Compact(folders), " "), false
}

// relative is the path of to from the folder from, both absolute and
// slash-separated.
func relative(from, to string) string {
	a, b := strings.Split(from, "/"), strings.Split(to, "/")
	same := 0
	for same < len(a) && same < len(b) && a[same] == b[same] {
		same++
	}
	up := slices.Repeat([]string{".."}, len(a)-same)
	return path.Join(append(up, b[same:]...)...)
}

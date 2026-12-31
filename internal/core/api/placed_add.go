package coreapi

// The line that adds placed files to git, which a run that wrote one ends on.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// AddPlaced is the folders of the placed files among wrote, paths of the
// change's root, and each file among them that a lock holds at its project's
// root, all named from the folder here. There is none where none of them is a
// placed file, and where mask hides a part of a name: hidden says so, since no
// line can then carry it.
func (c *Change) AddPlaced(here model.Root, wrote []string, mask func(string) string) (folders []string, hidden bool) {
	return addPlaced(c.root, here, wrote, mask, func(at string) bool {
		b, err := c.p.Tree.Read(c.root, path.Join(path.Dir(at), projectLockPath))
		if err != nil {
			return false
		}
		lock, err := project.ReadLockRecord(projectLockPath, b)
		if err != nil {
			return false
		}
		name := path.Base(at)
		return !project.Placed(name) && project.PlacedEntry(name) &&
			slices.ContainsFunc(lock.Tools, func(h model.LockFile) bool { return h.Path == name })
	})
}

func addPlaced(root, here model.Root, wrote []string, mask func(string) string, rooted func(at string) bool) ([]string, bool) {
	var folders []string
	for _, at := range wrote {
		part, ok := project.PlacedIn(at)
		folder := path.Join(part, ".gragas/presets")
		switch {
		case ok:
		case rooted(at):
			folder = at
		default:
			continue
		}
		folder = relative(string(here), path.Join(string(root), folder))
		if mask != nil && slices.ContainsFunc(append(strings.Split(folder, "/"), folder), func(s string) bool { return mask(s) != s }) {
			return nil, true
		}
		folders = append(folders, folder)
	}
	slices.Sort(folders)
	return slices.Compact(folders), false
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

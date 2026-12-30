package coreapi

// The audit's way through the links of a project's folders.

import (
	"errors"
	"path"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// followIn is the audit's Follow for the project at root: every link on the way to a folder is followed while it stays
// inside the root.
func followIn(tree port.Tree, root model.Root) func(string) (string, error) {
	return func(dir string) (string, error) {
		for range maxLinksFollowed {
			// the root itself is no link, and Within answers no name for it
			if path.Join(".", dir) == "." {
				return ".", nil
			}
			to, err := tree.Within(root, path.Join(string(root), dir))
			linked, ok := errors.AsType[*model.LinkedError](err)
			if !ok {
				return to, err
			}
			dir = linked.To
		}
		return "", errors.New("it is a link in a loop")
	}
}

// maxLinksFollowed bounds a chain of links.
const maxLinksFollowed = 40

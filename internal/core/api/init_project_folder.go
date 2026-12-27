package coreapi

// What init and the refusal of a line say of a project in a folder below its
// repository's root.

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// rootWay is how a project in a folder is set up at its repository's root,
// with the one limit of it that a run has shown.
const rootWay = "run gragas init at the repository's root and the install lines it prints there; check then reads the tools' " +
	"configs at the root, where a tsconfig.json in a folder that is no package's is not read"

// NoPartsInAFolder is what init says in place of asking for --parts, for a
// project in a folder below its repository's root: the tracked files are not
// listed there, so no part is proposed, and naming parts alone does not serve
// a tool that needs a line in its config. It answers false at the root, and
// where the repository around root cannot be looked for.
func NoPartsInAFolder(tree port.Tree, root model.Root) (what, next string, below bool) {
	if above, err := project.FolderBelow(tree, string(root)); err != nil || !belowRoot(above) {
		return "", "", false
	}
	return "a project in a folder of its repository, as this one is, is not served yet where a tool needs a line in its config, " +
		"so no part is proposed here", "gragas is set up at the repository's root: " + rootWay, true
}

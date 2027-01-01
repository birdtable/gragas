package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// What the refusal of a line says of a project in a folder below its
// repository's root.

// rootWay is how a project in a folder is set up at its repository's root,
// with the one limit of it that a run has shown.
const rootWay = "run gragas init at the repository's root and the install lines it prints there; check then reads the tools' " +
	"configs at the root, and may not read one in a folder that is no package's"

// initUnits reads the packages of the project at root, and the nested projects,
// held to no merge base, under the pin it is given, for f and the release's book.
func initUnits(ctx context.Context, p port.Ports, root model.Root, f ProjectInit, book model.Book) func(model.Pin) ([]unit, project.Nested, error) {
	return func(pin model.Pin) ([]unit, project.Nested, error) {
		at := project.Loaded{Root: root, Pin: pin, PinPath: projectPinPath}
		repo, err := p.Tree.FS(root)
		if err != nil {
			return nil, project.Nested{}, err
		}
		out, _, nested, err := projectUnits(ctx, p, repo, at, ProjectAsk{Files: f.Files, NamesFile: f.NamesFile, OpenHistory: f.OpenHistory}, project.ImplicationsOf(book.Vocabulary))
		return out, nested, err
	}
}

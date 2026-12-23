package coreapi

// The parts init proposes from the files a project's repository tracks and the
// dependencies their manifests name, by the signs of the release the form names.
// The manifests are read as text: nothing is started, and no lockfile is read.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SeeParts is what the files tracked at root show of c's parts: the picker's
// choices with each part seen ticked too, a line for each thing to say, and
// whether any part was seen. A path is shown as say lets it be said. A release
// with no sign says nothing, and lists no file.
func SeeParts(ctx context.Context, root model.Root, open func() (port.History, error), deps port.Dependencies,
	c ProjectChoices, say func(string) string) (choices []model.LayerChoice, lines []string, found bool) {
	if len(c.Book.Signs) == 0 {
		return c.Layers, nil, false
	}
	tracked := trackedFiles(ctx, root, open)
	if !tracked.Known {
		return c.Layers, []string{"the tracked files could not be listed, so no part is proposed from them"}, false
	}
	shown := func(text string) string { return saidBy("/", model.Shown(text), say) }
	var named []project.Dependency
	for _, p := range tracked.Paths {
		// one path a call, so a manifest that cannot be read costs its own only
		got, err := project.Gather(deps, root, []string{p}, nil)
		if err != nil {
			lines = append(lines, shown(err.Error())+"; no part is proposed from it")
			continue
		}
		named = append(named, got.Dependencies...)
	}
	seen := project.Seen(c.Book.Signs, tracked.Paths, named)
	for _, s := range seen {
		line := fmt.Sprintf("%s: seen in %s", s.Part, shown(s.File))
		if s.Dependency != "" {
			line += " (depends on " + shown(s.Dependency) + ")"
		}
		if s.More > 0 {
			line += fmt.Sprintf(" and %d more", s.More)
		}
		lines = append(lines, line)
	}
	return project.Tick(c.Layers, seen), lines, len(seen) > 0
}

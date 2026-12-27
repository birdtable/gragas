package coreapi

// The parts init proposes from the files a project's repository tracks and the
// dependencies their manifests name, by the signs of the release the form names.
// The manifests are read as text: nothing is started, and no lockfile is read.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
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
	seen, shown, unread := seenParts(root, deps, c.Book.Signs, tracked, say)
	for _, why := range unread {
		lines = append(lines, why+"; no part is proposed from it")
	}
	for i, s := range seen {
		line := fmt.Sprintf("%s: seen in %s", s.Part, shown[i])
		if s.More > 0 {
			line += fmt.Sprintf(" and %d more", s.More)
		}
		lines = append(lines, line)
	}
	return project.Tick(c.Layers, seen), lines, len(seen) > 0
}

// SeeKinds is a line for each kind of c that the files tracked at root show,
// by the same signs a part is seen by. It ticks nothing: the person decides.
func SeeKinds(ctx context.Context, root model.Root, open func() (port.History, error), deps port.Dependencies,
	c ProjectChoices, say func(string) string) (lines []string) {
	if len(c.Book.KindSigns) == 0 {
		return nil
	}
	tracked := trackedFiles(ctx, root, open)
	if !tracked.Known {
		return []string{"the tracked files could not be listed, so no kind is proposed from them"}
	}
	seen, shown, unread := seenParts(root, deps, c.Book.KindSigns, tracked, say)
	for _, why := range unread {
		lines = append(lines, why+"; no kind is proposed from it")
	}
	for i, s := range seen {
		line := fmt.Sprintf("proposed: %s, seen in %s", strings.TrimPrefix(s.Part, model.KindDimension+"."), shown[i])
		if s.More > 0 {
			line += fmt.Sprintf(" and %d more", s.More)
		}
		lines = append(lines, line)
	}
	return lines
}

// seenParts are the parts the tracked files show by signs, with where each is
// said to be seen, and why each manifest that was not read was not.
func seenParts(root model.Root, deps port.Dependencies, signs []model.Sign, tracked audit.TrackedFiles, say func(string) string) (seen []project.SeenPart, where, unread []string) {
	shown := func(text string) string { return saidBy("/", model.Shown(text), say) }
	var named []project.Dependency
	for _, p := range tracked.Paths {
		// one path a call, so a manifest that cannot be read costs its own only
		got, err := project.Gather(deps, root, []string{p}, nil)
		if err != nil {
			unread = append(unread, shown(err.Error()))
			continue
		}
		named = append(named, got.Dependencies...)
	}
	seen = project.Seen(signs, tracked.Paths, named)
	for _, s := range seen {
		at := shown(s.File)
		if s.Dependency != "" {
			at += " (depends on " + shown(s.Dependency) + ")"
		}
		where = append(where, at)
	}
	return seen, where, unread
}

// unfollowedParts is a row for each part the tracked files show that the pin
// does not hold: none of its rules applies to anybody.
func unfollowedParts(l project.Loaded, deps port.Dependencies, signs []model.Sign, tracked audit.TrackedFiles, say func(string) string) []model.NotChecked {
	if len(signs) == 0 || deps == nil || !tracked.Known {
		return nil
	}
	var out []model.NotChecked
	seen, where, unread := seenParts(l.Root, deps, signs, tracked, say)
	for _, why := range unread {
		out = append(out, model.NotChecked{Msg: why + "; no part was looked for in it"})
	}
	pinned := l.Pin.Parts()
	for i, s := range seen {
		if !slices.Contains(pinned, s.Part) {
			out = append(out, model.NotChecked{Msg: s.Part + ": seen in " + where[i] + "; the pin does not follow it, so none of its rules applies: add part:" + s.Part + " to tags in " + l.PinPath})
		}
	}
	return out
}

// baseLeftOut names the parts of the base layer that parts does not hold, "" where it holds them all. --parts is the
// whole list, so it is said, and nothing is refused over it.
func baseLeftOut(st model.Structure, parts []string) string {
	var left []string
	for _, layer := range st.Layers {
		if layer.Slug != project.BaseLayer {
			continue
		}
		for _, p := range layer.Parts {
			if !slices.Contains(parts, p.Slug) {
				left = append(left, p.Slug)
			}
		}
	}
	if len(left) == 0 {
		return ""
	}
	return "base parts the pin does not follow, so none of their rules applies: " + strings.Join(left, ", ")
}

// baseLeftOutRows is check's row of baseLeftOut, none where the pin follows every base part.
func baseLeftOutRows(st model.Structure, l project.Loaded) []model.NotChecked {
	left := baseLeftOut(st, l.Pin.Parts())
	if left == "" {
		return nil
	}
	return []model.NotChecked{{Msg: left + "; to follow one, add its tag, \"part:\" and the part's name, to tags in " + l.PinPath}}
}

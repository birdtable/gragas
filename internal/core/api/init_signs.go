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
	signs := project.SignsIn(c.Book.Signs, model.PartDimension)
	if len(signs) == 0 {
		return c.Layers, nil, false
	}
	tracked := trackedFiles(ctx, root, open)
	if !tracked.Known {
		return c.Layers, []string{"the tracked files could not be listed, so no part is proposed from them"}, false
	}
	seen, shown, unread := seenTags(root, "", deps, signs, tracked, say)
	for _, why := range unread {
		lines = append(lines, why.Why+"; no part is proposed from it")
	}
	for i, s := range seen {
		line := fmt.Sprintf("%s: seen in %s", s.Tag, shown[i])
		if s.More > 0 {
			line += fmt.Sprintf(" and %d more", s.More)
		}
		lines = append(lines, line)
	}
	return project.Tick(c.Layers, seen), lines, len(seen) > 0
}

// SeeOtherTags is each tag of c that is no part and that the files tracked at
// root show, as a pin writes it, with a line for each. It ticks nothing: the
// person decides.
func SeeOtherTags(ctx context.Context, root model.Root, open func() (port.History, error), deps port.Dependencies,
	c ProjectChoices, say func(string) string) (tags, lines []string) {
	signs := slices.DeleteFunc(slices.Clone(c.Book.Signs), func(s model.Sign) bool { return s.Dimension == model.PartDimension })
	if len(signs) == 0 {
		return nil, nil
	}
	tracked := trackedFiles(ctx, root, open)
	if !tracked.Known {
		return nil, []string{"the tracked files could not be listed, so no tag is proposed from them"}
	}
	seen, shown, unread := seenTags(root, "", deps, signs, tracked, say)
	for _, why := range unread {
		lines = append(lines, why.Why+"; no tag is proposed from it")
	}
	for i, s := range seen {
		name := model.TagName(s.Dimension, s.Tag)
		tags = append(tags, name)
		line := fmt.Sprintf("proposed: %s, seen in %s", name, shown[i])
		if s.More > 0 {
			line += fmt.Sprintf(" and %d more", s.More)
		}
		lines = append(lines, line)
	}
	return tags, lines
}

// seenTags are the tags the tracked files show by signs, with where each is
// said to be seen, and why each manifest that was not read was not. folder is
// the pin's below root.
func seenTags(root model.Root, folder string, deps port.Dependencies, signs []model.Sign, tracked audit.TrackedFiles, say func(string) string) (seen []project.SeenTag, where []string, unread []model.UnreadFile) {
	shown := func(text string) string { return saidBy("/", model.Shown(text), say) }
	var named []project.Dependency
	for _, p := range tracked.Paths {
		// one path a call, so a manifest that cannot be read costs its own only
		got, err := project.Gather(deps, root, folder, []string{p}, nil)
		if err != nil {
			unread = append(unread, model.UnreadFile{Path: shown(p), Why: shown(err.Error())})
			continue
		}
		named = append(named, got.Dependencies...)
	}
	seen = project.Seen(signs, folder, tracked.Paths, named)
	for _, s := range seen {
		at := shown(s.File)
		if s.Dependency != "" {
			at += " (depends on " + shown(s.Dependency) + ")"
		}
		where = append(where, at)
	}
	return seen, where, unread
}

// unfollowedTags is a row for each tag the tracked files show that the pin
// does not have, neither declared nor implied by one that is: none of its rules
// applies to anybody. A part is said by its name, another tag as dimension:name.
func unfollowedTags(l project.Loaded, book model.Book, deps port.Dependencies, tracked audit.TrackedFiles, say func(string) string, line LineMaker) []model.NotChecked {
	if len(book.Signs) == 0 || deps == nil || !tracked.Known {
		return nil
	}
	var out []model.NotChecked
	seen, where, unread := seenTags(l.Root, l.Folder, deps, book.Signs, tracked, say)
	for _, why := range unread {
		out = append(out, model.NotChecked{Msg: why.Why + "; no tag was looked for in it"})
	}
	scope := project.DeclaredScope(book, l.Pin.Tags)
	held := append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)
	for i, s := range seen {
		tag := s.Dimension + ":" + s.Tag
		if slices.Contains(held, tag) {
			continue
		}
		name := tag
		if s.Dimension == model.PartDimension {
			name = s.Tag
		}
		msg := say(name) + ": seen in " + where[i] + "; the pin does not follow it, so no rule that asks for it alone applies"
		if typed := tagsLine(line, say, "add", tag, "--apply"); typed != "" {
			msg += ": " + typed
		}
		out = append(out, model.NotChecked{Msg: msg})
	}
	return out
}

// baseLeftOut names the parts of the base layer that parts does not hold, "" where it holds them all. --tags is the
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

// baseLeftOut is what the plan says of the base parts that no tag of the pin
// to be written is or implies.
func (f ProjectInit) baseLeftOut(book model.Book) string {
	return baseLeftOut(book.Structure, project.DeclaredScope(book, f.tags()).Parts)
}

// baseLeftOutRows is check's row of baseLeftOut, none where the pin follows
// every base part, itself or by a tag that implies it.
func baseLeftOutRows(book model.Book, l project.Loaded) []model.NotChecked {
	left := baseLeftOut(book.Structure, project.DeclaredScope(book, l.Pin.Tags).Parts)
	if left == "" {
		return nil
	}
	return []model.NotChecked{{Msg: left + "; to follow one, add its tag, \"part:\" and the part's name, to tags in " + l.PinPath}}
}

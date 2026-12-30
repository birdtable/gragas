package coreapi

// What query says of a technology the asked files show and the pin does not
// hold: how many rules exist for it, so that the answer is not read as whole.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unchosen is what is asked about: the loaded project, the files asked of,
// from its folder, and the rulebook's tables.
type unchosen struct {
	l     project.Loaded
	ask   ProjectAsk
	rb    port.Rulebook
	files []string
	say   func(string) string
}

// unchosenNotes are a line for each tag that a name among the asked files, or
// the manifest of its package, shows and the pin does not hold, with the rules
// that would begin to apply. Nothing but the names and those manifests is read,
// and the rules are counted only once such a tag is found.
func unchosenNotes(ctx context.Context, p port.Ports, u unchosen) ([]string, error) {
	if len(u.files) == 0 {
		return nil, nil
	}
	signs, err := format.ReadSigns(ctx, u.rb)
	if err != nil {
		return nil, fmt.Errorf("read the signs of the tags: %w", err)
	}
	if len(signs) == 0 {
		return nil, nil
	}
	var paths []string
	for _, f := range u.files {
		paths = append(paths, path.Join(u.l.Folder, f))
	}
	manifests, err := ownManifests(p, u.l, paths)
	if err != nil {
		return nil, err
	}
	var notes []string
	var deps []project.Dependency
	for _, m := range manifests {
		got, err := project.Gather(p.Dependencies, u.l.Root, u.l.Folder, []string{m}, nil)
		if err != nil {
			notes = append(notes, saidBy("/", model.Shown(err.Error()), u.say)+"; no tag was looked for in it")
			continue
		}
		deps = append(deps, got.Dependencies...)
	}
	// a manifest that is there shows its tag as the files asked of do
	names := slices.Concat(paths, manifests)
	seen := project.Seen(signs, u.l.Folder, names, deps)
	held := project.ScopeFrom(u.l.Pin.Tags)
	direct := append(model.DeclaredTags(held.Parts, held.Kinds), held.Tags...)
	seen = slices.DeleteFunc(seen, func(t project.SeenTag) bool { return slices.Contains(direct, model.TagName(t.Dimension, t.Tag)) })
	if len(seen) == 0 {
		return notes, nil
	}
	said, err := unchosenRules(ctx, p, u, seen)
	return append(notes, said...), err
}

// unchosenRules counts, for each tag of seen that the pin does not imply, the
// rules that would begin to apply with it, as tags add counts them.
func unchosenRules(ctx context.Context, p port.Ports, u unchosen, seen []project.SeenTag) ([]string, error) {
	rep, _, err := projectBook(ctx, p, u.l, u.ask)
	if err != nil {
		return nil, err
	}
	s := &suggesting{p: p, l: u.l, ask: u.ask, book: rep.Book, say: u.say, begins: map[string]int{}}
	held := s.held(u.l.Pin.Tags)
	var out []string
	for _, t := range seen {
		tag := model.TagName(t.Dimension, t.Tag)
		if slices.Contains(held, tag) {
			continue
		}
		n, err := s.wouldBegin(ctx, tag)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue
		}
		name := u.say(tag)
		if t.Dimension == model.PartDimension {
			name = u.say(t.Tag)
		}
		rules := strconv.Itoa(n) + " rules for " + name + " exist"
		if n == 1 {
			rules = "1 rule for " + name + " exists"
		}
		out = append(out, rules+", "+name+" isn't chosen here")
	}
	return out, nil
}

// ownManifests are the manifests of the package of each path: those in the
// nearest folder at or above it that holds one, no higher than the pin's.
func ownManifests(p port.Ports, l project.Loaded, paths []string) ([]string, error) {
	// the manifests the readers of dependencies take
	names := []string{"package.json", "go.mod"}
	var out []string
	for _, f := range paths {
		for dir := path.Dir(f); ; dir = path.Dir(dir) {
			var here []string
			for _, name := range names {
				at := path.Join(dir, name)
				switch _, err := p.Tree.Stat(l.Root, at); {
				case err == nil:
					here = append(here, at)
				case !errors.Is(err, fs.ErrNotExist):
					return nil, fmt.Errorf("look for a manifest: %w", err)
				}
			}
			out = append(out, here...)
			if len(here) > 0 || dir == "." || dir == l.Folder {
				break
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

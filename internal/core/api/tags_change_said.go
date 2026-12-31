package coreapi

// What a change of the pin's tags says: the tags the rulebook declares, the
// refusal of one it does not, the rules in force and the plan's lines.

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// declaredTags are the tags book declares, each as a pin writes it, sorted.
func declaredTags(book model.Book) []string {
	var out []string
	for _, layer := range book.Structure.Layers {
		for _, part := range layer.Parts {
			out = append(out, model.TagName(model.PartDimension, part.Slug))
		}
	}
	for _, k := range book.Structure.Kinds {
		out = append(out, model.TagName(model.KindDimension, k.Slug))
	}
	for _, t := range book.Vocabulary.Tags {
		out = append(out, model.TagName(t.Dimension, t.ID))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// unknownTag refuses a tag that is not declared, with the declared ones that
// come nearest: those of the same name, else the one a slip away.
func unknownTag(declared []string, at PlacesAsk, mask func(string) string) (*model.Refusal, error) {
	_, name, ok := strings.Cut(at.Tag, ":")
	if !ok {
		name = at.Tag
	}
	var near []string
	var all []asking.Query
	for _, d := range declared {
		all = append(all, asking.Query{Name: d})
		if _, n, _ := strings.Cut(d, ":"); n == name {
			near = append(near, d)
		}
	}
	if len(near) == 0 {
		if n := asking.Nearest(all, at.Tag); n != "" {
			near = []string{n}
		}
	}
	why := "the rulebook declares no tag " + mask(at.Tag)
	next := "gragas status"
	switch {
	case len(near) > 0:
		why += "; nearest: " + mask(strings.Join(near, ", "))
		verb := "add"
		if at.Remove {
			verb = "remove"
		}
		if typed := tagsLine(at.Project.Line, mask, verb, near[0]); typed != "" {
			next = typed
		}
	case len(all) > 0:
		why += "; it declares " + mask(asking.Names(all))
	}
	r, err := model.NewRefusal(model.Refused, why, nil, next)
	if err != nil {
		return nil, fmt.Errorf("say the refusal: %w", err)
	}
	return &r, nil
}

// tagsLine is "gragas tags" with words after it, as a line to paste: a tag is a
// word of the rulebook, so the line maker quotes it. It answers "" where there
// is no line maker or line, and where say would hide one of the words.
func tagsLine(line LineMaker, say func(string) string, words ...string) string {
	if line == nil || slices.ContainsFunc(words, func(w string) bool { return say(w) != w }) {
		return ""
	}
	typed, err := lineOrWords(line, append([]string{"gragas", "tags"}, words...))
	if err != nil {
		return ""
	}
	return typed
}

// rulesInForce are the ids of the rules, active or on trial, that apply in any
// folder of the project l, as check picks them, sorted.
func rulesInForce(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) ([]string, error) {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return nil, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, _, err := projectUnits(ctx, p, fs.FS(repo), l, ask, project.ImplicationsOf(book.Vocabulary))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		if slices.ContainsFunc(units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope }) {
			out = append(out, string(r.ID))
		}
	}
	slices.Sort(out)
	return out, nil
}

// sections are the plan's own lines: the pin, the rules that begin or cease to
// apply, and where a tag taken out is still seen.
func (c tagChange) sections(ctx context.Context, p port.Ports, at PlacesAsk, verb string, mask func(string) string) []model.Section {
	rules := func(word string, ids []string) string {
		if len(ids) == 0 {
			return word + ": none"
		}
		return word + ": " + mask(strings.Join(ids, ", "))
	}
	out := []model.Section{
		{Title: "pin", Lines: []string{mask(c.l.PinPath) + ": tags " + verb + " " + mask(at.Tag) + ", for the whole project"}},
		{Title: "rules", Lines: []string{rules("begin to apply", c.begin), rules("cease to apply", c.cease)}},
	}
	if c.keeps != "" {
		out[0].Lines = append(out[0].Lines, mask(c.keeps)+" is not changed: the package there keeps its own")
	}
	if !at.Remove {
		return out
	}
	if line := c.stillSeen(ctx, p.Dependencies, at, mask); line != "" {
		out = append(out, model.Section{Title: "seen", Lines: []string{line}})
	}
	return out
}

// stillSeen says where the tracked files show the tag taken out, "" where they
// do not, or the pin still has it by another tag that implies it.
func (c tagChange) stillSeen(ctx context.Context, deps port.Dependencies, at PlacesAsk, mask func(string) string) string {
	signs := slices.DeleteFunc(slices.Clone(c.book.Signs), func(s model.Sign) bool { return model.TagName(s.Dimension, s.Tag) != at.Tag })
	scope := project.DeclaredScope(c.book, c.after.Tags)
	held := append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)
	if len(signs) == 0 || slices.Contains(held, at.Tag) {
		return ""
	}
	tracked := trackedFiles(ctx, c.l.Root, at.Project.OpenHistory)
	if !tracked.Known {
		return ""
	}
	seen, where, _ := seenTags(c.l.Root, c.l.Folder, deps, signs, tracked, mask)
	if len(seen) == 0 {
		return ""
	}
	return mask(at.Tag) + ": seen in " + where[0] + "; check will name it again"
}

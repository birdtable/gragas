package coreapi

// What init's questions read from the release the form names, and the plan's
// summary of the rules that apply.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectChoices is what the form's questions are offered from the release it
// names: its layers with their parts, ticked as the files show, and the book
// the summary counts over.
type ProjectChoices struct {
	Layers []model.LayerChoice
	Book   model.Book
}

// TickedParts is the slugs of the parts ticked, in the order the layers list them.
func TickedParts(cs []model.LayerChoice) []string { return project.Ticked(cs) }

// PickParts ticks the numbers an answer names, counted from 1 down the layers,
// keeping the always-on parts; a number outside the list is returned as the
// second value, and an empty answer keeps what was ticked.
func PickParts(cs []model.LayerChoice, answer []int) ([]model.LayerChoice, int) {
	return project.Pick(cs, answer)
}

// ReadProjectChoices reads the release the form names, as the plan does: by the
// path that fetches into the releases cache only when f.Releases says so, and
// verifies the release by its hash. The form needs its release, its source and
// its content hash; kinds are the ones the files show.
func ReadProjectChoices(ctx context.Context, p port.Ports, f ProjectInit, kinds []string) (ProjectChoices, error) {
	got, err := readRelease(ctx, p, f)
	if err != nil {
		return ProjectChoices{}, err
	}
	book := releaseBook(got)
	return ProjectChoices{Layers: project.Choices(book.Structure, kinds), Book: book}, nil
}

// Summary is the rules of the book that apply to the form's parts and kinds,
// as the plan says them before the yes.
func (c ProjectChoices) Summary(parts, kinds []string) model.Counts {
	return project.Count(c.Book, project.DeclaredScope(c.Book, model.DeclaredTags(parts, kinds)))
}

// sayCount is n and the words that follow it, one's for 1 and many's for any
// other number.
func sayCount(n int, one, many string) string {
	if n == 1 {
		many = one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// summarySection is the plan's line of how many rules apply, how many are bound to
// a tool and how many only review text holds.
func summarySection(f ProjectInit, book model.Book, tools map[string]plugin.Tool) model.Section {
	scopes := f.scopes(book, f.tags())
	c := project.Count(book, scopes...)
	unserved := 0
	for _, r := range book.Rules {
		if project.InForce(r, scopes...) && boundUnserved(r, tools) {
			unserved++
		}
	}
	lines := []string{
		sayCount(c.Apply, "rule applies to the parts followed", "rules apply to the parts followed"),
		sayCount(c.Tool-unserved, "is bound to a tool, which enforces it when the project runs it", "are bound to a tool, which enforces them when the project runs it"),
		sayCount(c.Review, "is held only by review text", "are held only by review text"),
		"the release is placed in the releases cache, outside this folder, then verified before any use; a mismatch is discarded",
	}
	if len(f.More) > 0 {
		// after the count, each rulebook's share: a rule two hold is in both
		var shares []string
		for _, v := range f.each() {
			name, own := v.Rulebook, book
			own.Rules = slices.DeleteFunc(slices.Clone(book.Rules), func(r model.Rule) bool { return !slices.Contains(r.Books, name) })
			shares = append(shares, sayCount(project.Count(own, scopes...).Apply, "of them is of the rulebook "+name, "of them are of the rulebook "+name))
		}
		lines = slices.Insert(lines, 1, shares...)
	}
	if unserved > 0 {
		lines = slices.Insert(lines, slices.IndexFunc(lines, func(l string) bool { return strings.HasSuffix(l, "held only by review text") }), sayCount(unserved, "is bound to a tool at a target its plugin doesn't serve, so no tool enforces it", "are bound to a tool at a target its plugin doesn't serve, so no tool enforces them"))
	}
	if n := project.UndecidedRules(book, scopes...); n > 0 {
		where := "with --tags, as kind:<name>"
		// over a pin that stays, and on a move, --tags that differs is refused
		if f.kept || f.moved != nil {
			where = "in the tags of " + projectPinPath + ", as kind:<name>"
		}
		lines = append(lines, "no kind is named and "+sayCount(n, "rule depends on one", "rules depend on one")+", so check will end red: name the project's kinds "+where)
	}
	if f.packagesUnread(book, f.tags()) {
		lines = append(lines, "the packages' manifests could not be read, so these counts, the tools and the hooks are of the pin's own scope alone")
	}
	return model.Section{Title: "the rules that apply", Lines: lines}
}

// boundUnserved says whether every binding that would hold r by a tool is at a
// target the release's plugin for that tool doesn't serve.
func boundUnserved(r model.Rule, tools map[string]plugin.Tool) bool {
	bound := false
	for _, b := range r.Bindings {
		if b.Severity == model.SeverityOff || b.Rung >= model.MaxRung {
			continue
		}
		m, shipped := tools[b.Tool]
		if !shipped || m.Targets == nil || slices.Contains(m.Targets, plugin.Target(b.Target)) {
			return false
		}
		bound = true
	}
	return bound
}

// tagsBring is a line for each tag of the form's pin that no project follows by
// itself, naming the rules that apply with it and not without it, active or on
// trial, as tags add names them.
func tagsBring(f ProjectInit, book model.Book, say func(string) string) []string {
	tags := f.tags()
	var always []string
	for _, l := range book.Structure.Layers {
		if l.Slug != project.BaseLayer {
			continue
		}
		for _, p := range l.Parts {
			always = append(always, model.DeclaredTags([]string{p.Slug}, nil)...)
		}
	}
	applies := func(scopes []project.Scope, r model.Rule) bool {
		return slices.ContainsFunc(scopes, func(s project.Scope) bool { return project.Applies(r, s) })
	}
	with := f.scopes(book, tags)
	var out []string
	for i, tag := range tags {
		if slices.Contains(always, tag) {
			continue
		}
		without := f.scopes(book, slices.Delete(slices.Clone(tags), i, i+1))
		var ids []string
		for _, r := range book.Rules {
			if (r.Status == model.Active || r.Status == model.Trial) && applies(with, r) && !applies(without, r) {
				ids = append(ids, string(r.ID))
			}
		}
		if len(ids) > 0 {
			slices.Sort(ids)
			out = append(out, say(tag+" brings: "+strings.Join(ids, ", ")))
		}
	}
	return out
}

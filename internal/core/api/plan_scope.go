package coreapi

// What a plan says of where the rules apply, and of the pin's own members.

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// applies gives in the rules that begin and cease to apply in the project
// between was and now, whose rules differ by diff. Where the scope of a package
// can't be read with the pin of one side, as with a manifest that names a kind
// only the other pin has, both are told by their pin's tags alone, and the lines
// it answers say so.
func (pl *planner) applies(ctx context.Context, in *project.PlanInput, was, now planSide, diff []release.RuleDiff) ([]project.Said, error) {
	var said []project.Said
	before, after, err := pl.inForce(ctx, pl.ask, was, now)
	if err != nil {
		why := Reason(err)
		said = append(said, func(say func(string) string) string {
			return "which rules apply, by the pin's tags alone, since the packages can't be read on both sides: " + saidSentence(why, say)
		})
		alone := pl.ask
		alone.Files.Manifest = ""
		if before, after, err = pl.inForce(ctx, alone, was, now); err != nil {
			return nil, err
		}
	}
	for _, d := range diff {
		if at := slices.Index(before, d.Was); at >= 0 && d.Was != "" {
			before[at] = d.ID
		}
	}
	in.Begins, in.Ceases = onlyIn(after, before), onlyIn(before, after)
	return said, ctx.Err()
}

// inForce are the rules in force in the project before and after.
func (pl *planner) inForce(ctx context.Context, ask ProjectAsk, was, now planSide) (before, after []model.RuleID, err error) {
	var out [2][]model.RuleID
	for i, s := range []planSide{was, now} {
		ids, err := rulesInForce(ctx, pl.p, s.l, ask, s.book)
		if err != nil {
			return nil, nil, err
		}
		for _, id := range ids {
			out[i] = append(out[i], model.RuleID(id))
		}
	}
	return out[0], out[1], nil
}

// onlyIn are those of a that b lacks.
func onlyIn[T comparable](a, b []T) []T {
	return slices.DeleteFunc(slices.Clone(a), func(v T) bool { return slices.Contains(b, v) })
}

// pinDiffers is what differs of a pin's rulebook, tags, publishers, source and
// places, a line for each member and the same for the document. No way of it is
// stricter to gragas. Two values are not said: a source can hold a login, and a
// place is a folder of the project.
func pinDiffers(was, now model.Pin) (lines []project.Said, changes []model.Change) {
	for _, m := range []struct {
		name     string
		was, now []string
	}{{"rulebook", []string{was.Rulebook}, []string{now.Rulebook}}, {"tags", was.Tags, now.Tags}, {"publishers", was.Publishers, now.Publishers}} {
		came, gone := onlyIn(m.now, m.was), onlyIn(m.was, m.now)
		if len(came)+len(gone) == 0 {
			continue
		}
		lines = append(lines, memberLine(m.name, came, gone, nil))
		changes = append(changes, model.Change{Entity: "pin", Field: m.name, Before: strings.Join(m.was, ", "), After: strings.Join(m.now, ", ")})
	}
	if before, after := takeLines(was.Take), takeLines(now.Take); !slices.Equal(before, after) {
		lines = append(lines, memberLine("take", onlyIn(after, before), onlyIn(before, after), nil))
		changes = append(changes, model.Change{Entity: "pin", Field: "take", Before: strings.Join(before, ", "), After: strings.Join(after, ", ")})
	}
	if was.Source != now.Source {
		lines = append(lines, func(func(string) string) string { return "source: another one, its address not shown" })
		changes = append(changes, model.Change{Entity: "pin", Field: "source", Before: "set", After: "set to another value"})
	}
	had, has := canon.SortedKeys(was.Places), canon.SortedKeys(now.Places)
	came, gone := onlyIn(has, had), onlyIn(had, has)
	other := slices.DeleteFunc(onlyIn(has, came), func(id string) bool { return inJSON(was.Places[id]) == inJSON(now.Places[id]) })
	if len(came)+len(gone)+len(other) == 0 {
		return lines, changes
	}
	for _, p := range []struct {
		ids           []string
		before, after string
	}{{came, "", " set"}, {gone, " set", ""}, {other, " set", " set to another value"}} {
		for _, id := range p.ids {
			changes = append(changes, model.Change{Entity: "pin", Field: "places", Before: placeStands(id, p.before), After: placeStands(id, p.after)})
		}
	}
	return append(lines, memberLine("places", came, gone, other)), changes
}

// takeLines is each line of take in words, sorted.
func takeLines(take []model.Take) []string {
	var out []string
	for _, k := range take {
		line := "rule " + k.Rule
		if k.Rule == "" {
			line = "subject " + k.Subject
		}
		if len(k.In) > 0 {
			line += " in " + strings.Join(k.In, " and ")
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}

// placeStands is how the place id stands, "" for one that is not named.
func placeStands(id, how string) string {
	if how == "" {
		return "not set"
	}
	return id + how
}

// memberLine is a member of the pin, with what is put in, taken away and other.
func memberLine(name string, came, gone, other []string) project.Said {
	return func(say func(string) string) string {
		var parts []string
		for _, p := range []struct {
			words []string
			what  string
		}{{came, " put in"}, {gone, " taken away"}, {other, " has another value"}} {
			for _, w := range p.words {
				parts = append(parts, saidBy(":", w, say)+p.what)
			}
		}
		return name + ": " + strings.Join(parts, ", ")
	}
}

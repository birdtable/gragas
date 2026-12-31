package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// dropped is why a binding of the book is in no entry: the chain withholds it,
// or it waits for a place.
type dropped struct {
	chain model.Chain
	waits []link.Unnamed
}

// completedWith is the entries of m's tool a project's build is given, taken
// from the book as a release takes its own, at m's targets alone, and left as
// link.Released leaves them with the places in names; and what it left out.
// Where in has units, only the rules judged in one of them, or waiting for a
// kind there, are filled and joined: the chain is the whole book's either way.
func completedWith(ctx context.Context, installed port.Plugins, at model.Root, in projectBooked, m plugin.Tool) ([]link.Entry, dropped, error) {
	f, err := newPlaceFill(in.book, in.pinned)
	if err != nil {
		return nil, dropped{}, err
	}
	told, chain, err := presetChain(ctx, port.Ports{Plugins: installed}, at, settledByLeftOut(in.book, goneOf(in.leftOut, followedBy(in.units))))
	if err != nil {
		return nil, dropped{}, err
	}
	f.book = told
	f.reads(in.modules)
	if in.units != nil {
		follows := followedBy(in.units)
		f.book.Rules = slices.DeleteFunc(slices.Clone(told.Rules), func(r model.Rule) bool { return !follows(r) })
	}
	left, done, err := f.released(chain, m)
	if err != nil {
		return nil, dropped{}, fmt.Errorf("the entries of %s could not be completed: %w", m.Tool, err)
	}
	return left, dropped{chain, done.Waits}, nil
}

// followedBy is whether a rule is judged, or waits for a kind, in one of units.
func followedBy(units []unit) func(model.Rule) bool {
	return func(r model.Rule) bool {
		return slices.ContainsFunc(units, func(u unit) bool {
			v := u.scope.Applies(r).Verdict
			return v == project.InScope || v == project.Undecided
		})
	}
}

// noteClashes says of each key the built file of tool holds neither value of,
// and gives check the rules to count as not held. A trial rule's value an active
// rule's takes the place of is said too, and ends no run.
func (o ownSettings) noteClashes(tool string, met []clash, to *toPlace) {
	for _, c := range met {
		said := func(say func(string) string) string {
			folders := make([]string, len(c.folders))
			for i, f := range c.folders {
				folders[i] = say(f)
			}
			in := "in " + strings.Join(folders, ", ")
			if slices.Equal(c.folders, []string{"."}) {
				in = "at the repository's root"
			}
			names := make([]string, len(c.rules))
			for i, id := range c.rules {
				names[i] = say(string(id))
			}
			last := len(names) - 1
			if c.trial {
				noun := "the trial rule " + names[0] + " says"
				if len(names) > 1 {
					noun = "the trial rules " + strings.Join(names, ", ") + " say"
				}
				return "the file placed for " + say(tool) + " leaves out what " + noun + " of " + say(c.key) + " " + in +
					": an active rule sets it another way"
			}
			return "the file placed for " + say(tool) + " holds neither value of " + say(c.key) + " " + in + ", which " +
				strings.Join(names[:last], ", ") + " and " + names[last] + " set two ways: neither rule is held there"
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
		if !c.trial {
			to.lacking = append(to.lacking, lackingLine{tool: tool, rules: c.rules, msg: said(o.say), ends: true, clash: true})
		}
	}
}

// unbuilt are the files of placed for tool that built holds no file to load at.
func unbuilt(tool string, placed []project.PlaceFile, built []plugin.BuiltFile) []project.PlaceFile {
	var left []project.PlaceFile
	for _, f := range placed {
		if f.Tool == tool && !slices.ContainsFunc(built, func(b plugin.BuiltFile) bool { return b.Role == plugin.RoleBuilt && b.Path == f.Name }) {
			left = append(left, f)
		}
	}
	return left
}

// listedInputs is the files the manifest's build.inputs names, as the release
// holds them: each held to the release's list and read once, so a plugin is
// given the bytes that were checked.
func listedInputs(tree port.Tree, held release.Fetched, m plugin.Tool, follows string) ([]plugin.File, error) {
	inputs := []plugin.File{}
	for _, name := range m.Build.Inputs {
		data, err := listedFile(tree, held, path.Join(presetsDir, m.Tool, name), follows)
		if err != nil {
			return nil, err
		}
		text := string(data)
		inputs = append(inputs, plugin.File{Path: name, Data: plugin.Bytes{Text: &text}})
	}
	return inputs, nil
}

// goneOf is whether a rule is left out of the project whole: by a line of left,
// or because followed finds no package that follows it.
func goneOf(left []plugin.RuleLeftOut, followed func(model.Rule) bool) func(model.Rule) bool {
	whole := leftOutWhole(left)
	return func(r model.Rule) bool { return whole[r.ID] || !followed(r) }
}

// settledByLeftOut is book with each rule that is gone bound no more where a
// rule of another rulebook that stays sets the entry otherwise: one of the two
// is left, so nothing is open between them. book itself is left as it is.
func settledByLeftOut(book model.Book, gone func(model.Rule) bool) model.Book {
	if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Books) > 0 }) {
		return book
	}
	out := book
	out.Rules = slices.Clone(book.Rules)
	for i, r := range out.Rules {
		if !gone(r) {
			continue
		}
		out.Rules[i].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(x model.Binding) bool {
			return slices.ContainsFunc(book.Rules, func(o model.Rule) bool {
				return !gone(o) && apartBooks(r.Books, o.Books) && slices.ContainsFunc(o.Bindings, func(y model.Binding) bool {
					return samePair(book, x, y) && !sameEntry(x, y)
				})
			})
		})
	}
	return out
}

// samePair is whether the chain of book holds a and b to be one entry, as
// link.Conflicts groups them: by tool and key, and by target only for a tool
// whose presets are written by hand.
func samePair(book model.Book, a, b model.Binding) bool {
	return a.Tool == b.Tool && a.Key == b.Key && (a.Target == b.Target || !slices.Contains(book.Identity.HandWrittenPresets, a.Tool))
}

// sameEntry is whether a and b set their entry alike, filled from the same
// places.
func sameEntry(a, b model.Binding) bool {
	return a.Severity == b.Severity && project.SameValue(a.Value, b.Value) && project.SameValue(a.Options, b.Options) && project.SameValue(a.Fills, b.Fills)
}

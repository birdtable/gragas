// Package proof is the proof context (domain 4): the proof grid, the result of
// each binding under each tool version, as the engine holds it. It reads the
// grid's file through the Tree port and hands the standing derivation the
// truth of each binding. It decodes nothing of the grid itself: the grid
// document's bytes are read and written by the contract context, and arrive
// here as a decoder argument, since no context imports another (arch.ports.8).
// It also reads the recorded runs of a project through the Tree port, and one
// run and its record from bytes the caller hands in, and judges a record
// against what the caller says of the project.
package proof

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Path is the proof grid's file, relative to a rulebook's root. The grid is a
// generated document the owner commits (S57); release copies it.
const Path = "proof/grid.json"

// Decode reads the bytes of a proof grid document into its cells and tested set. It is the
// contract context's reader, handed in: its *NotReady for a grid in a newer
// version, and any other refusal, pass through Read unchanged.
type Decode func(data []byte) (model.ProofGrid, error)

// Read is the proof grid at Path in the rulebook's folder dir, slash-separated
// and relative to root ("" for a rulebook at the root), read through the Tree
// port. A file that is not there is the empty grid, not an error: a rulebook
// that has proved nothing has no grid. A file that is there is decoded, and
// then held to the invariant of Validate, so a grid with a blank cell is
// refused whole, never used in part. An error from decode, such as a grid in
// a newer contract version, is returned wrapped, and errors.As finds it.
func Read(tree port.Tree, root model.Root, dir string, decode Decode) (model.ProofGrid, error) {
	file := path.Join(dir, Path)
	data, err := tree.Read(root, file)
	if errors.Is(err, fs.ErrNotExist) {
		return model.ProofGrid{}, nil
	}
	if err != nil {
		return model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	grid, err := decode(data)
	if err != nil {
		return model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	if err := Validate(grid.Cells); err != nil {
		return model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	return grid, nil
}

// Say hides what the names list holds in a text a message cuts, before it is
// cut; nil cuts it as it is. It is for messages alone: nothing judged, written
// or compared takes it.
type Say func(text string) string

// Validate is the invariant of a grid: no cell is blank, and no key has two
// cells. A cell names its binding, its tool version and a result of the four,
// carries a run level and a rung from 0 to 6, never holds pass or fail at
// rung 6 (S9), and has a reason when it was not run and none otherwise. An
// adapter version may be empty, for a run no adapter made. Every breach is
// named, in the order of the cells; none is a panic.
func Validate(cells []model.Cell) error {
	var bad []error
	seen := map[model.CellKey]int{}
	for i, c := range cells {
		at := fmt.Sprintf("cell %d", i+1)
		for _, why := range breaches(c) {
			bad = append(bad, fmt.Errorf("%s: %s", at, why))
		}
		if first, dup := seen[c.Key()]; dup {
			bad = append(bad, fmt.Errorf("%s: the same binding and tool version as cell %d", at, first))
		}
		seen[c.Key()] = i + 1
	}
	return errors.Join(bad...)
}

// breaches is what is wrong with c alone, each in a sentence.
func breaches(c model.Cell) []string {
	var out []string
	if c.Binding == "" || c.ToolVersion == "" {
		out = append(out, "a cell names its binding and its tool version")
	}
	if !slices.Contains(model.Truths(), c.Result) {
		out = append(out, fmt.Sprintf("the result %q is none of pass, fail, not run or reviewed", clip(nil, string(c.Result))))
	}
	if !slices.Contains(model.RunLevels(), c.Level) {
		out = append(out, fmt.Sprintf("the run level %q is none of fixture, pair or project", clip(nil, string(c.Level))))
	}
	if c.Rung < 0 || c.Rung > 6 {
		out = append(out, fmt.Sprintf("the rung %d is not 0 to 6", c.Rung))
	}
	if c.Rung == 6 && (c.Result == model.TruthPass || c.Result == model.TruthFail) {
		out = append(out, fmt.Sprintf("a rung-6 cell is never %s: a review is never pass or fail", c.Result))
	}
	if c.Result == model.TruthReviewed && c.Rung != 6 {
		out = append(out, "a reviewed cell is rung 6: only a review is reviewed")
	}
	switch {
	case c.Result == model.TruthNotRun && !slices.Contains(model.Reasons(), c.Reason):
		out = append(out, fmt.Sprintf("a cell that was not run says why, and %q is none of no pair, tool missing, limit hit, sandbox missing or tool failed", clip(nil, string(c.Reason))))
	case c.Result != model.TruthNotRun && c.Reason != "":
		out = append(out, "a cell that has a result gives no reason")
	}
	return out
}

// BindingText is the text a cell names a binding by: the rule's id and the
// digest of what decides the binding (model.Binding.Ref), so a binding since
// changed or unbound matches no cell, and the text carries no path or name of
// the host (S57).
func BindingText(ref model.BindingRef) string {
	return string(ref.Rule) + "#" + digest.Hex([]byte(ref.Binding))
}

// Named is cells with each one's binding named by rule, tool, target and
// entry, as book holds them: a book holds no two bindings alike in the four.
// The four are taken from the digest match each time and never from what a
// cell already says, so a cell kept from before a binding changed matches
// none, has none of the four and proves nothing.
func Named(book model.Book, cells []model.Cell) []model.Cell {
	type name struct {
		rule model.RuleID
		b    model.Binding
	}
	names := map[string]name{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			names[BindingText(b.Ref(r.ID))] = name{r.ID, b}
		}
	}
	out := slices.Clone(cells)
	for i := range out {
		n := names[out[i].Binding]
		out[i].Rule, out[i].Tool, out[i].Target, out[i].Entry = n.rule, n.b.Tool, n.b.Target, n.b.Key
	}
	return out
}

// Truths is the grid the standing derivation reads: for each binding of the
// book that has a cell, or a tested version with none, the truth the cells
// give it across every tool version. One failing cell makes the binding fail,
// else one not run makes it not run, else its cells agree: pass, or reviewed.
// A cell whose rung is not the binding's reads as not run, so a cell cannot
// state a rung to be taken for a review.
//
// Partial proof is unproven (S32): each version of the binding's tool that
// the book's tested set names and no cell of the binding has reads as a cell
// not run, so a pass on one version of two is not run. A tested set that
// names no version of the binding's tool reads as one more not run, whatever
// cells there are: the binding was proven on nothing the rulebook is tested
// on, and a pass of it is never enforced (fail closed). A binding at rung 6
// runs no tool, and the tested set asks nothing of it. Nor does it of a binding
// on a check taken from a base (Binding.Taken): the release it was taken with
// holds a cell for each version the base was tested on. A book with no tested
// set has its versions taken as the cells name them. A binding with neither
// is not in the grid, and reads as not run. A cell for a binding the book no
// longer holds matches none, and changes nothing. A binding that gragas
// computes is run on no pair: it is never proven, whatever cell names it.
func Truths(book model.Book, cells []model.Cell) model.Grid {
	byText := index(cells)
	grid := model.Grid{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			ref := b.Ref(r.ID)
			got, ok := behind(book, byText, r, b)
			if !ok {
				continue
			}
			results := make([]model.Truth, 0, len(got.Cells)+len(got.Missing))
			for _, c := range got.Cells {
				if c.Rung != int(b.Rung) {
					results = append(results, model.TruthNotRun) // a cell that states another rung proves nothing here
					continue
				}
				results = append(results, c.Result)
			}
			for range got.Missing {
				results = append(results, model.TruthNotRun)
			}
			if got.OutsideTested || got.Computed {
				results = append(results, model.TruthNotRun)
			}
			grid[ref] = reduce(results)
		}
	}
	return grid
}

// Behind is what the grid holds of one binding, for a person to read: its
// cells, in the grid's order, and each version of its tool the book's tested
// set names that no cell of it has, in the tested set's order. Display only:
// what decides is the truth Truths makes of it.
//
// OutsideTested is a book whose tested set names no version of the binding's
// tool: the binding reads not run, because its tool is not in the tested set.
//
// Computed is a binding whose answer gragas computes, where the tested set
// names gragas or a cell names the binding: no pair of it is run, so it is
// asked for no cell, and it reads not run.
type Behind struct {
	Cells         []model.Cell
	Missing       []string
	OutsideTested bool
	Computed      bool
}

// Behinds is what the grid holds of each binding of the book that Truths
// names, so that explain and check can say which cell, version and reason
// made a binding's truth.
func Behinds(book model.Book, cells []model.Cell) map[model.BindingRef]Behind {
	byText := index(cells)
	out := map[model.BindingRef]Behind{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if got, ok := behind(book, byText, r, b); ok {
				out[b.Ref(r.ID)] = got
			}
		}
	}
	return out
}

// index is the cells by the binding text they name, each in the grid's order.
func index(cells []model.Cell) map[string][]model.Cell {
	byText := map[string][]model.Cell{}
	for _, c := range cells {
		byText[c.Binding] = append(byText[c.Binding], c)
	}
	return byText
}

// behind is what the grid holds of the binding b of the rule r, and false
// when it holds nothing: no cell, and no tested version missing.
func behind(book model.Book, byText map[string][]model.Cell, r model.Rule, b model.Binding) (Behind, bool) {
	got := Behind{Cells: byText[BindingText(b.Ref(r.ID))]}
	if Computed(b) {
		return behindComputed(book.Identity.Tested, len(got.Cells) > 0)
	}
	if !b.Taken && b.Rung < model.MaxRung && book.Identity.Tested.NamesTools() {
		got.OutsideTested = !slices.ContainsFunc(book.Identity.Tested.Tools, func(v model.Version) bool { return v.Name == b.Tool })
		for _, v := range book.Identity.Tested.Tools {
			if v.Name != b.Tool || slices.Contains(got.Missing, v.Version) {
				continue
			}
			if !slices.ContainsFunc(got.Cells, func(c model.Cell) bool { return c.ToolVersion == v.Version }) {
				got.Missing = append(got.Missing, v.Version)
			}
		}
	}
	return got, len(got.Cells) > 0 || len(got.Missing) > 0 || got.OutsideTested
}

// reduce is the one truth of the results one binding has under its tool
// versions: fail beats not run, and not run beats the rest.
func reduce(results []model.Truth) model.Truth {
	switch {
	case slices.Contains(results, model.TruthFail):
		return model.TruthFail
	case slices.Contains(results, model.TruthNotRun):
		return model.TruthNotRun
	case slices.Contains(results, model.TruthPass):
		return model.TruthPass
	}
	return model.TruthReviewed
}

// clip is s cut for a message, so a hostile grid cannot make an error long.
func clip(say Say, s string) string {
	const most = 80
	s = strings.ToValidUTF8(s, "?")
	if len([]rune(s)) <= most {
		return s
	}
	if say != nil {
		s = say(s)
	}
	if runes := []rune(s); len(runes) > most {
		return model.CutWords(s, len(string(runes[:most])), "...")
	}
	return s
}

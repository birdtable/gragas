package coreapi

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releasedOver is the parent's release an overlay is released over: what of it
// the overlay's own release is held to and says (S54).
type releasedOver struct {
	// name is the parent's, as the overlay's pin gives it.
	name string
	book model.Book
	// cells are its proof grid's, and proven is false where it left some out
	// as out of date, or doesn't say.
	cells  []model.Cell
	proven bool
	// up are its flattened sets, by tool.
	up map[string]model.Upstream
}

// releaseOver reads the parent's release book is released over, nil for a
// rulebook that is no overlay. One that is not read here, or that has a parent
// itself, is a *ParentError: nothing would say what the overlay resolves to. One
// whose files are not at the pin's content hash is refused, as planRefusal says.
// Each file is read at the digest the release's list gives it. Where the parent
// was never fetched the next line is the one that fetches it, never the release
// with --apply: that would write what nobody has read as a plan.
func releaseOver(ctx context.Context, p port.Ports, rs Releases, book model.Book) (*releasedOver, error) {
	rs.Again = ""
	rel, err := parentBundle(ctx, p, rs, book)
	if err != nil {
		pin, _ := parentPin(book)
		return nil, planRefusal(err, pin, rs.Again)
	}
	if rel == nil {
		return nil, nil
	}
	if past := pastTwoLayers(rel); past != nil {
		return nil, past
	}
	out := &releasedOver{name: rel.pin.rulebook, book: rel.book, proven: true}
	grid, there, err := releaseGrid(p.Tree, rel.held, gridDecoder(p, rs.Contracts))
	if err != nil {
		return nil, fmt.Errorf("the parent %s: %w", rel.pin.name(), err)
	}
	if there {
		out.cells = grid.Cells
		if out.proven, err = provenWhole(p.Tree, rel.held); err != nil {
			return nil, fmt.Errorf("%w: the parent %s: %w", ErrNotReady, rel.pin.name(), err)
		}
	}
	sum := map[string]string{}
	for _, e := range rel.held.List.Files {
		sum[e.Path] = e.Digest
	}
	if out.up, err = readUpstream(&heldTree{Tree: p.Tree, root: rel.held.Root, sum: sum}, rel.held.Root, "", p.Schema); err != nil {
		return nil, fmt.Errorf("%w: the parent %s: %w", ErrNotReady, rel.pin.name(), err)
	}
	return out, nil
}

// draftOver is the bundle ask names of book, over the parent's release that it
// sets in ask: each later bundle of the plan is made over the same one.
func draftOver(ctx context.Context, p port.Ports, rs Releases, book model.Book, ask *BundleAsk) (model.Bundle, error) {
	over, err := releaseOver(ctx, p, rs, book)
	if err != nil {
		return model.Bundle{}, err
	}
	ask.over = over
	return AssembleBundle(ctx, p, *ask)
}

// provenWhole is whether the release got says its proof grid holds every
// result there was: its health gives no pass rate where one was left out. A
// release that lists no health says nothing, which is not a yes.
func provenWhole(tree port.Tree, got release.Fetched) (bool, error) {
	if listedDigest(got, FolderHealth) == "" {
		return false, nil
	}
	data, err := listedFile(tree, got, FolderHealth, "its proof is not counted")
	if err != nil {
		return false, err
	}
	numbers, err := contract.ReadHealth(data)
	if err != nil {
		return false, fmt.Errorf("read %s of the release: %w", FolderHealth, err)
	}
	return !slices.ContainsFunc(numbers, func(n model.BundleNumber) bool { return n.Reason == model.HealthStaleProof }), nil
}

// chainOf is the chain of book, over the parent where it has one. The options
// that join are said of both layers' bindings at once, since the two may differ
// only between them.
func (o *releasedOver) chainOf(ctx context.Context, rk *rankers, book model.Book) model.Chain {
	if o == nil {
		return link.ChainOf(book, rk.of(ctx))
	}
	whole := rk.told(ctx, link.Effective(book, o.book))
	from := len(whole.Rules) - len(book.Rules)
	own, parent := book, o.book
	parent.Rules, own.Rules = whole.Rules[:from:from], whole.Rules[from:]
	return link.ChainOver(own, parent, rk.of(ctx))
}

// resolve sets what bundle says of its resolved chain: each entry with the
// layer it is from, and the second set of health numbers. A chain that does not
// resolve is refused, each fault by itself. up are the overlay's own flattened
// sets, and one of them stands for the parent's of the same tool.
func (o *releasedOver) resolve(ctx context.Context, p port.Ports, bundle *model.Bundle, whole bool, up map[string]model.Upstream) error {
	if o == nil {
		return nil
	}
	book := bundle.Book
	resolved, err := link.Resolve(book, []model.ChainLayer{parentLayer(o.name, o.book.Rules)})
	for _, why := range eachError(err) {
		bundle.Refusals = append(bundle.Refusals, model.BundleRefusal{Subject: "the resolved chain", Why: why.Error()})
	}
	bundle.Resolved = resolved
	effective := link.Effective(book, o.book)
	parent := o.book
	parent.Rules = effective.Rules[:len(effective.Rules)-len(book.Rules)]
	held, err := ViewStanding(ctx, p, nil, parent, proof.Truths(parent, o.cells), bundle.Chain)
	if err != nil {
		return fmt.Errorf("derive what the parent %s holds: %w", o.name, err)
	}
	sets := maps.Clone(o.up)
	if sets == nil {
		sets = map[string]model.Upstream{}
	}
	maps.Copy(sets, up)
	grid := model.ProofGrid{Cells: slices.Concat(o.inForce(parent, bundle.Chain), bundle.Grid.Cells)}
	truth := release.HealthTruth{
		Coverage:      link.Coverage(effective, slices.Concat(held, bundle.Held), sets),
		ProofComplete: whole && o.proven,
	}
	bundle.HealthResolved = release.ResolvedHealthOf(truth, grid, effective, bundle.Release.Date).Published()
	return nil
}

// inForce are the parent's cells of a binding that is still one in the chain:
// of a rule the overlay excludes, and of a binding it replaced with a tighter
// one, the proof says nothing of what the overlay ships.
func (o *releasedOver) inForce(parent model.Book, chain model.Chain) []model.Cell {
	gone := map[string]bool{}
	for _, ref := range chain.Tightened {
		gone[proof.BindingText(ref)] = true
	}
	return slices.DeleteFunc(proof.Named(parent, o.cells), func(c model.Cell) bool { return c.Rule == "" || gone[c.Binding] })
}

// eachError is each error err joins, err itself where it joins none.
func eachError(err error) []error {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return joined.Unwrap()
	}
	if err != nil {
		return []error{err}
	}
	return nil
}

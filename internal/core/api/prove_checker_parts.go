package coreapi

// The parts a proof runs apart. A preset that imports a checker's code loads
// only where that code can be loaded, so the rules of its tool that name no
// checker are run with a preset that imports none: their cells depend on no
// checker, built or not, at either level. prove and the age of a cell
// (inputsNow) make the parts here, so the two key alike.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// proofPart is bindings that are run with one preset.
type proofPart struct {
	// holds says which bindings of the book are the part's.
	holds func(model.Binding) bool
	// book is what the preset is made from, filled as it was made.
	book, filled model.Book
	served       map[string]port.Plugin
	gen          link.Generated
}

// proofParts are the parts of one proof, none holding a binding of another's.
type proofParts struct {
	chain model.Chain
	parts []proofPart
}

// parts is the parts book is proven in, served being the plugins that write a
// preset. The first holds every binding, told of the checkers; where a checker
// is told of, the tool's bindings that name none are a second, told nothing.
func (c proveCheckers) parts(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) (proofParts, error) {
	out := proofParts{chain: chain}
	add := func(holds func(model.Binding) bool, book model.Book, served map[string]port.Plugin) error {
		filled, gen, err := proofPresets(ctx, p, root, book, chain, served)
		out.parts = append(out.parts, proofPart{holds: holds, book: book, filled: filled, served: served, gen: gen})
		return err
	}
	told := maps.Clone(served)
	tellCheckers(told, book.Rules, c.rulebook, c.sent, c.takes)
	// bare are the plugins told of a checker, as they are when told nothing
	bare := map[string]port.Plugin{}
	for tool, pl := range told {
		if _, ok := pl.(toldChecker); ok {
			bare[tool] = served[tool]
		}
	}
	imports := len(bare) > 0
	plainOfChecker := func(b model.Binding) bool {
		_, ok := bare[b.Tool]
		return ok && b.Checker == ""
	}
	var plain model.Book
	if imports {
		plain = book
		plain.Rules = slices.Clone(book.Rules)
		for i, r := range plain.Rules {
			plain.Rules[i].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(b model.Binding) bool {
				_, ok := bare[b.Tool]
				return ok && b.Checker != ""
			})
		}
		imports = slices.ContainsFunc(plain.Rules, func(r model.Rule) bool { return slices.ContainsFunc(r.Bindings, plainOfChecker) })
	}
	if !imports {
		return out, add(func(model.Binding) bool { return true }, book, told)
	}
	if err := add(func(b model.Binding) bool { return !plainOfChecker(b) }, book, told); err != nil {
		return out, err
	}
	return out, add(plainOfChecker, plain, bare)
}

// jobs is the jobs of the bindings of rules, each with its part's preset and
// switches, and the tools no plugin of served serves.
func (ps proofParts) jobs(say proof.Say, rules []model.Rule, pairs []proof.Pair, served map[string]port.Plugin, versions map[string][]string) (jobs []proof.Job, unserved []string, err error) {
	for i, part := range ps.parts {
		tools, none := proveTools(part.book, served, part.gen, versions)
		if i == 0 {
			unserved = none
		}
		of := slices.Clone(rules)
		for k, r := range of {
			of[k].Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(b model.Binding) bool { return !part.holds(b) })
		}
		got, err := proof.Jobs(say, of, pairs, tools)
		if err != nil {
			return nil, nil, fmt.Errorf("plan the jobs: %w", err)
		}
		one, both := switches(part.book, ps.chain, part.served)
		for k := range got {
			got[k].Switches, got[k].Both = one[got[k].Tool], both[got[k].Tool]
		}
		jobs = append(jobs, got...)
	}
	// the order of proof.Jobs, whole
	slices.SortStableFunc(jobs, func(a, b proof.Job) int {
		if a.Tool != b.Tool {
			return strings.Compare(a.Tool, b.Tool)
		}
		return strings.Compare(a.Version, b.Version)
	})
	return jobs, unserved, nil
}

// switched writes a job's config with options flipped, over the book its part
// was made from.
func (ps proofParts) switched(p port.Ports, root model.Root) proof.Switched {
	return func(ctx context.Context, j proof.Job, flip []string) ([]model.File, error) {
		// a job's cases are all of one part
		at := slices.IndexFunc(ps.parts, func(part proofPart) bool { return part.holds(j.Cases[0].Binding) })
		part := ps.parts[at]
		return switched(p, root, part.filled, ps.chain, part.served)(ctx, j, flip)
	}
}

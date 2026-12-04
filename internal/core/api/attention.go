package coreapi

// The attention list of a rulebook: what needs its maintainer, read from the
// book and the day the clock gives. The lifecycle context judges; this reads
// the book, asks the Clock port for the day and hands both over, so the engine
// keeps no timer (S55, arch.ports.1).

import (
	"context"
	"fmt"
	"time"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// AttentionSchema is the schema number of AttentionDocument.
const AttentionSchema = 1

// OverrideRate is the override rate of the rules. The batches it is read from
// are not written yet, so it is not established, and says why (cli.output.9).
type OverrideRate struct {
	Value  *float64 `json:"value"`
	Reason string   `json:"reason"`
}

// AttentionDocument is the --json document of attention.
type AttentionDocument struct {
	Schema       int          `json:"schema"`
	OverrideRate OverrideRate `json:"override_rate"`
	model.AttentionListing
}

// Attention lists what needs the maintainer of the rulebook at root, as of the
// day the Clock says. The standing comes from the rulebook's proof grid
// (proof.Path), read through the Tree port and decoded by contracts, as
// explain reads it, so a rule held unproven is listed as an unproven binding.
// A rulebook with findings is listed from the rules that were read, with the
// findings and no proof judged, as check leaves its grid. No rulebook is
// ErrNoBook, one in a newer format is ErrNotReady, and a grid that cannot be
// read is its error.
func Attention(ctx context.Context, p port.Ports, root model.Root, contracts port.Schema) (model.AttentionListing, error) {
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return model.AttentionListing{}, err
	}
	book, err := LoadBook(ctx, p, root)
	if err != nil {
		return model.AttentionListing{}, err
	}
	var held []model.Held
	if len(book.Findings) == 0 {
		g, err := proof.Read(p.Tree, root, book.Dir, gridDecoder(p, contracts))
		if err != nil {
			return model.AttentionListing{}, fmt.Errorf("read the proof grid: %w", err)
		}
		if held, err = link.Derive(book.Book, proof.Truths(book.Book, g.Cells), model.Chain{}); err != nil {
			return model.AttentionListing{}, fmt.Errorf("derive what is held: %w", err)
		}
	}
	out := lifecycle.Attend(book.Book, held, p.Clock.Now().UTC().Format(time.DateOnly))
	out.Findings = append(out.Findings, book.Findings...)
	return out, nil
}

// AttentionDoc is the document of a listing: the listing and the override
// rate, which is null until batches are given.
func AttentionDoc(l model.AttentionListing) AttentionDocument {
	return AttentionDocument{Schema: AttentionSchema, AttentionListing: l,
		OverrideRate: OverrideRate{Reason: "no batches given"}}
}

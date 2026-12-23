package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// loadBookComposed is loadBookWith over the parent and the imports compose
// gives for the book read, nil for none.
func loadBookComposed(ctx context.Context, p port.Ports, root model.Root, namesFile string, statements map[model.RuleID]model.Digest, compose func(model.Book) (format.Composed, error)) (BookReport, error) {
	r, err := bookAsRead(ctx, p, root, namesFile, statements, compose)
	r.say = SayBeforeCut(p.Owned, namesFile)
	return r, err
}

// LoadBookReleased is LoadBookNamed with the parent and the imports the book
// pins read through readPinned from the releases rs names, so the overlay and
// import contracts are checked against them. A pin that cannot be read is
// left out, and its notice says why; one refused is a finding.
func LoadBookReleased(ctx context.Context, p port.Ports, root model.Root, namesFile string, rs Releases) (BookReport, error) {
	r, err := loadBookComposed(ctx, p, root, namesFile, nil, func(b model.Book) (format.Composed, error) {
		return composedOf(ctx, p, rs, b)
	})
	return r.saying(rs.Say), err
}

// saying is r with say, the run's one func, in place of its own; a nil say
// leaves r as it is.
func (r BookReport) saying(say proof.Say) BookReport {
	if say != nil {
		r.say = say
	}
	return r
}

package coreapi

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bookStandingFiles are the files of the standing tables for the rulebook at
// root, from the grid and the chain explain reads. A rulebook the store
// refuses has none: the load that follows says why. proofs says that the grid
// holds results, whose age a query does not compare.
func bookStandingFiles(ctx context.Context, p port.Ports, root model.Root, contracts port.Schema) (files []model.StoreFile, proofs bool, uncounted string, err error) {
	rep, err := LoadBook(ctx, p, root)
	if err != nil || rep.Refused {
		return nil, false, "", err
	}
	g, err := proof.Read(p.Tree, root, rep.Dir, gridDecoder(p, contracts))
	if err != nil {
		return nil, false, "", fmt.Errorf("read the proof grid: %w", err)
	}
	book, chain, err := presetChain(ctx, p, root, rep.Book)
	if err != nil {
		return nil, false, "", err
	}
	rep.Book = book
	files, err = standingFiles(rep.Book, proof.Truths(rep.Book, g.Cells), chain)
	if err != nil {
		return nil, false, "", err
	}
	trials, err := bookTrials(ctx, p, root, rep.Dir, rep.Book)
	if err != nil {
		return nil, false, "", err
	}
	trialRows, err := trialFiles(trials.Releases)
	if err != nil {
		return nil, false, "", err
	}
	files = append(files, trialRows...)
	// Only here: a project's query reads no chain, and holds no conflict.
	conflicts, err := conflictFiles(chain)
	return append(files, conflicts...), slices.ContainsFunc(g.Cells, hasResult), trials.NotCounted, err
}

// NotCheckedQueryProofAge is what a query of a rule's standing says beside its
// rows over a rulebook's folder whose grid holds results.
const NotCheckedQueryProofAge = "the age of the proofs: not compared, since query opens no plugin; gragas check compares it"

// standingFiles are the rows of the standing tables (link.StandingFacts) as
// the files the store reads them from, a line a row. Without them
// rule_standing says of every rule that nothing is proven.
func standingFiles(book model.Book, grid model.Grid, chain model.Chain) ([]model.StoreFile, error) {
	proven, blocked := link.StandingFacts(book.Rules, grid, chain)
	names := contract.StandingTableFiles()
	var files []model.StoreFile
	for _, t := range []struct {
		name string
		rows []model.BindingPlace
	}{{"binding_proofs", proven}, {"blocked_bindings", blocked}} {
		var data []byte
		for _, row := range t.rows {
			line, err := json.Marshal(row)
			if err != nil {
				return nil, fmt.Errorf("write the %s rows: %w", t.name, err)
			}
			data = append(append(data, line...), '\n')
		}
		if data != nil {
			files = append(files, model.StoreFile{Name: names[t.name], Data: data})
		}
	}
	return files, nil
}

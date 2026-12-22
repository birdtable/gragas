package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SavedQueries are gragas's queries with those of the rulebook whose files are
// book, and a finding for each of the rulebook's that takes a shipped name.
func SavedQueries(assets port.Assets, book []model.StoreFile) ([]asking.Query, []model.Finding, error) {
	var shipped []byte
	for _, name := range []string{asking.ShippedFile, asking.DocumentsFile} {
		rows, err := assets.Read(name)
		if err != nil {
			return nil, nil, fmt.Errorf("the shipped queries: %w", err)
		}
		shipped = append(shipped, rows...)
	}
	var own []byte
	for _, f := range book {
		if f.Name == contract.TableFiles()["saved_queries"] {
			own = f.Data
		}
	}
	set, findings, err := asking.Set(shipped, own)
	if err != nil {
		return nil, nil, fmt.Errorf("saved queries: %w", err)
	}
	return set, findings, nil
}

// RunSaved runs the saved query name on rb, which LoadFacts loaded from book.
// The rows of the shipped query find are answered ranked (link.Ranked).
func RunSaved(ctx context.Context, assets port.Assets, rb port.Rulebook, book []model.StoreFile, name string, params ...any) (model.StoreRows, error) {
	set, _, err := SavedQueries(assets, book)
	if err != nil {
		return model.StoreRows{}, err
	}
	got, err := asking.Run(ctx, rb, set, name, params...)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("saved query: %w", err)
	}
	return ranked(name, got)
}

// ranked is what the saved query name answers: the rows of the shipped query
// find ranked (link.Ranked), and any other's as they are.
func ranked(name string, got model.StoreRows) (model.StoreRows, error) {
	if name != asking.Find {
		return got, nil
	}
	found, err := link.Ranked(got)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("saved query %s: %w", name, err)
	}
	return found, nil
}

// RulesForFiles answers the rules in force for paths, grouped by the scope that
// held, the proposed rules among them only with all. rb is what LoadFacts
// answered, which holds the project's facts.
func RulesForFiles(ctx context.Context, assets port.Assets, rb port.Rulebook, paths []string, all bool) (answer.Grouped, error) {
	set, _, err := SavedQueries(assets, nil)
	if err != nil {
		return answer.Grouped{}, err
	}
	out, err := asking.ForFiles(ctx, rb, set, paths, all)
	if err != nil {
		return answer.Grouped{}, fmt.Errorf("the rules for the files: %w", err)
	}
	return out, nil
}

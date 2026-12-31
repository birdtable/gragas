package coreapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// loadedTables are the tables every load declares, whatever files it reads: the
// store's fill (StoreFill) reads and drops some of them on each one.
func loadedTables() []contract.Table {
	return slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables())
}

// loadTables loads a rulebook's files into s: the tables and checks the contract
// context declares, the derived tables among them, and the views the link
// context keeps, which only core/api may bring together (arch.ports.6).
func loadTables(ctx context.Context, s port.Store, files []model.StoreFile) (port.Rulebook, error) {
	return loadChecked(ctx, s, files, loadChecks)
}

// loadOwnTables is loadTables for a rulebook's own files, in the working folder
// or at a commit, never a release's: on a base, a rule of theirs may be related
// to one of the base's (contract.OpenRelations).
func loadOwnTables(ctx context.Context, s port.Store, files []model.StoreFile) (port.Rulebook, error) {
	return loadChecked(ctx, s, files, func() ([]port.TableCheck, error) {
		checks, err := loadChecks()
		return contract.OpenRelations(checks), err
	})
}

// loadChecked is loadTables under the checks read answers.
func loadChecked(ctx context.Context, s port.Store, files []model.StoreFile, read func() ([]port.TableCheck, error)) (port.Rulebook, error) {
	if err := readRuleLines(files); err != nil {
		return nil, err
	}
	tables := loadedTables()
	if err := readTableRows(tables, files); err != nil {
		return nil, err
	}
	checks, err := read()
	if err != nil {
		return nil, err
	}
	book, err := s.Load(ctx, tables, checks, link.StandingDefinitions(), files)
	if errors.Is(err, port.ErrRulebookRefused) {
		if short := readRulebookRow(files); short != nil {
			return nil, short
		}
		return nil, placedRefusal(ctx, s, tables, files, err)
	}
	return book, err
}

// storeLoad binds format.StoreLoad to the Store port p holds.
func storeLoad(p port.Ports) format.StoreLoad {
	return func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return loadTables(ctx, p.Store, files)
	}
}

// ownLoad binds format.StoreLoad to loadOwnTables.
func ownLoad(p port.Ports) format.StoreLoad {
	return func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return loadOwnTables(ctx, p.Store, files)
	}
}

// StoreFill is what fills the derived tables on every load, and then drops the
// tables that only read files in: the statements the wiring makes the store
// with. The contract context declares the word table and the link context says
// what text its words are read from.
func StoreFill() []string {
	return slices.Concat(contract.FillRulebookFile(), contract.FillRuleLines(), []string{link.FillWords()}, contract.DropReadIn())
}

// loadChecks are the checks every load of a rulebook runs: every rule of the
// tables, and those the reader of the YAML form made that rows can hold.
func loadChecks() ([]port.TableCheck, error) {
	held, err := contract.LoaderChecks()
	if err != nil {
		return nil, fmt.Errorf("the checks of a load: %w", err)
	}
	return append(slices.Concat(contract.TableChecks(), held, contract.RulebookFileChecks()), OneRuleAKey()), nil
}

// jsonValue is the decoder of the tables' JSON cells (format.JSONDecoder).
func jsonValue(text string) (any, error) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("decode: more than one value")
	}
	if pastExponent(v) {
		return nil, fmt.Errorf("decode: the exponent of a number is out of range")
	}
	return plainNumbers(v), nil
}

// pastExponent says whether a number of v has an exponent past canon's bound.
func pastExponent(v any) bool {
	switch x := v.(type) {
	case json.Number:
		return canon.ExponentOut(x.String()) != 0
	case []any:
		return slices.ContainsFunc(x, pastExponent)
	case map[string]any:
		return slices.ContainsFunc(slices.Collect(maps.Values(x)), pastExponent)
	}
	return false
}

// plainNumbers is v with each number an int64, or a float64 where it is none.
func plainNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, err := x.Float64()
		if err != nil {
			return x.String() // past what a float64 holds: kept as written
		}
		return f
	case []any:
		for i := range x {
			x[i] = plainNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = plainNumbers(x[k])
		}
	}
	return v
}

// readRulebookRow refuses a rulebook.json that leaves out a key it cannot do
// without, in place of the store's words about a column once a load is refused.
// A row that is no JSON object is the load's to say.
func readRulebookRow(files []model.StoreFile) error {
	for _, f := range files {
		if f.Name != format.RulebookRowFile {
			continue
		}
		v, err := jsonValue(string(f.Data))
		row, object := v.(map[string]any)
		if err != nil || !object {
			continue
		}
		for _, key := range contract.RulebookRequired() {
			if row[key] == nil {
				return fmt.Errorf("%w: %s holds no %s: write it there", port.ErrRulebookRefused, format.RulebookFile, key)
			}
		}
	}
	return nil
}

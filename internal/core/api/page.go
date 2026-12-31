package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RowsFile is the name of the page's rows: the data block that holds them, and
// the file beside a hosted page.
const RowsFile = "rows.json"

// ErrPageBlock is the refusal of a page that has no single empty block for the
// rows.
var ErrPageBlock = errors.New("the page has no single empty data block for " + RowsFile)

// pageDocument is the page's rows as it reads them. The page and the program
// ship together, so it is no part of the published contract: program is the
// version of the program that wrote it, and a page of another version does not
// read it. Rows holds each page query's rows by its name.
type pageDocument struct {
	Program string `json:"program"`
	// Released is false for a page of a working build. No table holds it:
	// the program that writes the page knows.
	Released bool                        `json:"released"`
	Rows     map[string][]map[string]any `json:"rows"`
	// Documents stands apart from Rows: what a release's files hold, not
	// what the store answers.
	Documents model.PageDocuments `json:"documents"`
}

// PageRulebook loads files as PageRows reads them: the rulebook's tables, the
// standing tables, filled from standing, and the history table, with the views
// of standing.
// The caller closes the answer.
func PageRulebook(ctx context.Context, s port.Store, files []model.StoreFile, standing model.PageStanding) (port.Rulebook, error) {
	conflicts, err := conflictFiles(model.Chain{Conflicts: standing.Open})
	if err != nil {
		return nil, fmt.Errorf("the page's conflicts: %w", err)
	}
	shipped, err := trialFiles(standing.Trials.Releases)
	if err != nil {
		return nil, fmt.Errorf("the page's trials: %w", err)
	}
	all := slices.Concat(files, conflicts, shipped)
	for table, places := range map[string][]model.BindingPlace{"binding_proofs": standing.Proven, "blocked_bindings": standing.Blocked} {
		var data []byte
		for _, at := range places {
			line, err := json.Marshal(at)
			if err != nil {
				return nil, fmt.Errorf("the page's standing rows: %w", err)
			}
			data = append(append(data, line...), '\n')
		}
		if len(data) > 0 {
			all = append(all, model.StoreFile{Name: contract.StandingTableFiles()[table], Data: data})
		}
	}
	cells, err := cellRows(standing.Cells)
	if err != nil {
		return nil, err
	}
	if len(cells) > 0 {
		all = append(all, model.StoreFile{Name: contract.StandingTableFiles()["proof_cells"], Data: cells})
	}
	tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.StandingTables(), contract.HistoryTables(), contract.LineTables())
	rb, err := s.Load(ctx, tables, contract.TableChecks(), link.StandingDefinitions(), all)
	if err != nil {
		return nil, fmt.Errorf("the page's rulebook: %w", err)
	}
	return pageBook{Rulebook: rb, notChecked: notCheckedRows(standing)}, nil
}

// standingTables are the files of the tables gragas works out itself, which
// a release may hold and a rulebook's folder never does.
func standingTables() []string {
	return slices.Sorted(maps.Values(contract.StandingTableFiles()))
}

// PageCells are the grid's cells as a page holds them, each named by the
// binding of book its text matches.
func PageCells(book model.Book, cells []model.Cell) []model.Cell {
	return proof.Named(book, cells)
}

// CellBinding is the text a cell of the grid names a binding by.
func CellBinding(ref model.BindingRef) string { return proof.BindingText(ref) }

// cellRows are the rows of proof_cells, one a line. A cell that names no
// binding, one changed or unbound since it was written, has no row.
func cellRows(cells []model.Cell) ([]byte, error) {
	var data []byte
	for _, c := range cells {
		if c.Rule == "" {
			continue
		}
		line, err := json.Marshal(map[string]any{
			"rule_id": c.Rule, "tool_id": c.Tool, "target": c.Target, "entry": c.Entry,
			"tool_version": c.ToolVersion, "rung": c.Rung, "result": c.Result,
		})
		if err != nil {
			return nil, fmt.Errorf("the page's proof rows: %w", err)
		}
		data = append(append(data, line...), '\n')
	}
	return data, nil
}

// pageBook is a page's rulebook with the rows no table holds: what the other
// rows could not be made from.
type pageBook struct {
	port.Rulebook
	notChecked []map[string]any
}

// maskedPage is rb, a page's rulebook, with each listed name hidden in what it
// selects. The mask stands inside the page's book, so PageRows still finds the
// rows no table holds.
func maskedPage(rb port.Rulebook, names *format.Names) port.Rulebook {
	if b, ok := rb.(pageBook); ok {
		return pageBook{Rulebook: maskedBook{b.Rulebook, names}, notChecked: b.notChecked}
	}
	return maskedBook{rb, names}
}

// notCheckedRows are the rows of the "not-checked" set, none where all was
// counted.
func notCheckedRows(standing model.PageStanding) []map[string]any {
	rows := []map[string]any{}
	if why := standing.Trials.NotCounted; why != "" {
		rows = append(rows, map[string]any{"what": "rule-trials", "why": why})
	}
	return rows
}

// PageRows is the explorer page's rows.json: the page queries run on rb, which
// holds the rulebook's tables, the standing tables and the link context's
// views, and the documents of a release's files, none for a rulebook with no
// release. program is the version of the program that writes it, and released
// says whether the page is of a release.
func PageRows(ctx context.Context, assets port.Assets, rb port.Rulebook, files []model.File, program string, released bool) ([]byte, error) {
	documents, err := pageDocuments(files)
	if err != nil {
		return nil, err
	}
	return pageRows(ctx, assets, rb, pageDocument{Program: program, Released: released, Documents: documents}, nil)
}

// pageRows is doc, with the page queries' rows of rb.
// several, for a pin of several rulebooks alone, adds its two sets of rows, so
// the page of one reads as it did.
func pageRows(ctx context.Context, assets port.Assets, rb port.Rulebook, doc pageDocument, several *model.PageSeveral) ([]byte, error) {
	queries, err := assets.Read(asking.PageQueriesFile)
	if err != nil {
		return nil, fmt.Errorf("the page queries: %w", err)
	}
	rows, err := asking.PageRows(ctx, rb, queries)
	if err != nil {
		return nil, fmt.Errorf("page rows: %w", err)
	}
	if b, ok := rb.(pageBook); ok {
		rows["not-checked"] = b.notChecked
	}
	if several != nil {
		rows["releases"], rows["rule-rulebooks"] = []map[string]any{}, []map[string]any{}
		for _, r := range several.Releases {
			rows["releases"] = append(rows["releases"], map[string]any{"rulebook": r.Rulebook, "version": r.Version})
		}
		for _, r := range several.Rules {
			rows["rule-rulebooks"] = append(rows["rule-rulebooks"], map[string]any{"id": r.ID, "rulebook": r.Rulebook})
		}
	}
	doc.Rows = rows
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("write the page's rows: %w", err)
	}
	return out, nil
}

// PutRows is page with document in its empty block for the rows. Every "<" of
// the document is written as \u003c, which JSON reads as the same character,
// so no text of a rulebook can end the block or open another tag. In JSON a
// "<" stands only inside a string, where the escape is allowed.
func PutRows(page, document []byte) ([]byte, error) {
	if !json.Valid(document) {
		return nil, fmt.Errorf("the rows for the page, %s, are not valid JSON", RowsFile)
	}
	open := fmt.Appendf(nil, `<script type="application/json" data-file="%s">`, RowsFile)
	empty := append(bytes.Clone(open), "</script>"...)
	if bytes.Count(page, open) != 1 || bytes.Count(page, empty) != 1 {
		return nil, ErrPageBlock
	}
	safe := bytes.ReplaceAll(document, []byte("<"), []byte(`\u003c`))
	filled := append(bytes.Clone(open), safe...)
	return bytes.Replace(page, empty, append(filled, "</script>"...), 1), nil
}

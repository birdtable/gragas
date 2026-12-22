package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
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
	Program string                      `json:"program"`
	Rows    map[string][]map[string]any `json:"rows"`
}

// PageRulebook loads files as PageRows reads them: the rulebook's tables and
// the standing tables, with the views of standing. Empty standing tables say
// nothing is proven and nothing blocked. The caller closes the answer.
func PageRulebook(ctx context.Context, s port.Store, files []model.StoreFile) (port.Rulebook, error) {
	tables := append(contract.Tables(), contract.StandingTables()...)
	rb, err := s.Load(ctx, tables, contract.TableChecks(), link.StandingDefinitions(), files)
	if err != nil {
		return nil, fmt.Errorf("the page's rulebook: %w", err)
	}
	return rb, nil
}

// PageRows is the explorer page's rows.json: the page queries run on rb, which
// holds the rulebook's tables, the standing tables and the link context's
// views, written by the program of version program.
func PageRows(ctx context.Context, assets port.Assets, rb port.Rulebook, program string) ([]byte, error) {
	queries, err := assets.Read(asking.PageQueriesFile)
	if err != nil {
		return nil, fmt.Errorf("the page queries: %w", err)
	}
	rows, err := asking.PageRows(ctx, rb, queries)
	if err != nil {
		return nil, fmt.Errorf("page rows: %w", err)
	}
	out, err := json.Marshal(pageDocument{Program: program, Rows: rows})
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
		return nil, errors.New("the page's rows are not JSON")
	}
	open := []byte(`<script type="application/json" data-file="` + RowsFile + `">`)
	empty := append(bytes.Clone(open), "</script>"...)
	if bytes.Count(page, open) != 1 || bytes.Count(page, empty) != 1 {
		return nil, ErrPageBlock
	}
	safe := bytes.ReplaceAll(document, []byte("<"), []byte(`\u003c`))
	filled := append(bytes.Clone(open), safe...)
	return bytes.Replace(page, empty, append(filled, "</script>"...), 1), nil
}

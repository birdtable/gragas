package generate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// The explorer page's rows.json: its TypeScript types and zod schema, made
// from the columns the page queries give on the engine's store.

const (
	// PageRowsFile is the module the explorer reads rows.json with.
	PageRowsFile = "explorer/packages/core/data/rows.gen.ts"
	// PageQueriesFile is where the page queries are written.
	PageQueriesFile = "internal/host/assets/queries/page_queries.jsonl"
)

// PageQuery is one page query: its name, its SELECT, and the columns the
// store says it gives, in order.
type PageQuery struct {
	Name    string
	SQL     string
	Columns []SharedColumn
	// Words are the values a column holds one of, by the column's name, for a
	// column that holds one of a closed set.
	Words map[string][]string
}

// PageQueries reads the rows of the page queries' file, their columns not yet
// known.
func PageQueries(data []byte) ([]PageQuery, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var out []PageQuery
	for d.More() {
		var q sharedQuery
		if err := d.Decode(&q); err != nil {
			return nil, fmt.Errorf("page rows: %s: %w", PageQueriesFile, err)
		}
		out = append(out, PageQuery{Name: q.Name, SQL: q.SQL})
	}
	return out, nil
}

// zodType is the zod schema of a DuckDB type a page query gives. A cell of
// rows.json is one value, so a list or a struct is refused.
func zodType(t string) (string, bool) {
	switch t {
	case "VARCHAR":
		return "z.string()", true
	case "BIGINT":
		return "z.int()", true
	case "BOOLEAN":
		return "z.boolean()", true
	}
	return "", false
}

// pageDocumentsSchema is the zod schema of model.PageDocuments. A generator
// imports the leaves only, so it is written here and a test of cmd/gragas holds
// it to the type.
const pageDocumentsSchema = `z.strictObject({
    changelog: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      version: z.string(),
      date: z.string(),
      bump: z.string(),
      entries: z.array(z.strictObject({
        entity: z.string(),
        change: z.string(),
        sentence: z.string(),
        consumer_action: z.string(),
        remedy: z.string(),
        diff: z.string(),
      })),
    })),
    health: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      name: z.string(),
      value: z.number().nullable(),
      reason: z.string(),
    })),
    proof: z.array(z.strictObject({
      binding: z.string(),
      result: z.string(),
    })),
    rule_maps: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      toward: z.string(),
      rows: z.array(z.strictObject({
        left: z.string(),
        arrived: z.string(),
        mark: z.string(),
      })),
    })),
    presets: z.array(z.strictObject({
      tool: z.string(),
      path: z.string(),
      size: z.int(),
      hash: z.string(),
    })),
    checkers: z.array(z.strictObject({
      path: z.string(),
      size: z.int(),
      hash: z.string(),
    })),
  })`

// pageSeveralRows are the two sets of rows the page of a pin of several
// rulebooks holds beside its queries', which no query gives.
const pageSeveralRows = `    "releases": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
      }),
    ).exactOptional(),
    "rule-rulebooks": z.array(
      z.strictObject({
        "id": z.string(),
        "rulebook": z.string(),
      }),
    ).exactOptional(),
`

// PageRowsModule writes the TypeScript module of the page queries.
func PageRowsModule(queries []PageQuery) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// " + Marker + " from the columns of " + PageQueriesFile + " and of link.PageWords; edits are lost, so edit the source and run task gen.\n")
	b.WriteString("import * as z from \"zod\";\n")
	b.WriteString("\n/** The page's rows.json: the version of the program that wrote it, each page query's rows, and what the page takes from a release's files. */\n")
	b.WriteString("export const RowsDocument = z.strictObject({\n")
	b.WriteString("  program: z.string(),\n")
	b.WriteString("  released: z.boolean(),\n")
	b.WriteString("  rows: z.strictObject({\n")
	for _, q := range queries {
		fmt.Fprintf(&b, "    %q: z.array(\n      z.strictObject({\n", q.Name)
		for _, c := range q.Columns {
			typ, ok := zodType(c.Type)
			if !ok {
				return nil, fmt.Errorf("page rows: the column %q of %q has the type %q, which rows.json has no place for", c.Name, q.Name, c.Type)
			}
			if words := q.Words[c.Name]; len(words) > 0 {
				typ = "z.enum([\"" + strings.Join(words, "\", \"") + "\"])"
			}
			fmt.Fprintf(&b, "        %q: %s,\n", c.Name, typ)
		}
		b.WriteString("      }),\n    ),\n")
	}
	b.WriteString(pageSeveralRows)
	b.WriteString("  }),\n  documents: " + pageDocumentsSchema + ",\n});\n")
	b.WriteString("\nexport type RowsDocumentValue = z.output<typeof RowsDocument>;\n")
	return []byte(b.String()), nil
}

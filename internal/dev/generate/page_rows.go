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
	// column of a set the engine computes.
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

// PageRowsModule writes the TypeScript module of the page queries.
func PageRowsModule(queries []PageQuery) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// " + Marker + " from the columns of " + PageQueriesFile + " and of link.PageSets; edits are lost, so edit the source and run task gen.\n")
	b.WriteString("import * as z from \"zod\";\n")
	b.WriteString("\n/** The page's rows.json: the version of the program that wrote it, and each set of rows: a page query's, or one the engine computes. */\n")
	b.WriteString("export const RowsDocument = z.strictObject({\n")
	b.WriteString("  program: z.string(),\n")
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
	b.WriteString("  }),\n});\n")
	b.WriteString("\nexport type RowsDocumentValue = z.output<typeof RowsDocument>;\n")
	return []byte(b.String()), nil
}

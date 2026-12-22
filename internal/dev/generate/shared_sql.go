package generate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// The engine's SQL, written once for the explorer, which runs it on DuckDB's
// browser build. The tables and the views are Go values, handed in by the
// program; the shipped saved queries are their file's bytes.

const (
	// SharedSQLFile is the module the explorer's tests import the engine's SQL from,
	// in the test folder so that no page build picks it up.
	SharedSQLFile = "explorer/packages/core/test/shared-sql.gen.ts"
	// SavedQueriesFile is where the shipped saved queries are written.
	SavedQueriesFile = "internal/host/assets/queries/saved_queries.jsonl"
)

// SharedSQL is what the module is made from.
type SharedSQL struct {
	// Tables are those a load with a project's facts makes, in the order they
	// are written.
	Tables []SharedTable
	// Views are the link context's views, each able to read the ones before it.
	Views []SharedView
	// SavedQueries is the bytes of the shipped saved queries, one row a line.
	SavedQueries []byte
}

// SharedTable is one table: its name and its columns in order.
type SharedTable struct {
	Name    string
	Columns []SharedColumn
}

// SharedColumn is one column, its Type the name go-sql's ddl gives it. An
// Identity column is numbered by the database, so no line holds it.
type SharedColumn struct {
	Name, Type string
	Identity   bool
}

// SharedView is one view: its name and its SELECT.
type SharedView struct {
	Name string `json:"name"`
	SQL  string `json:"sql"`
}

type sharedQuery struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SQL         string `json:"sql"`
}

// duckType is the DuckDB name of a ddl type that a table of the engine has. A
// type not here is refused, so a new one is named before the explorer reads it.
func duckType(t string) (string, bool) {
	switch t {
	case "text":
		return "VARCHAR", true
	case "integer":
		return "BIGINT", true
	case "bool":
		return "BOOLEAN", true
	case "text[]":
		return "VARCHAR[]", true
	case "json":
		return "JSON", true
	}
	return "", false
}

// SharedSQLModule writes the TypeScript module of s.
func SharedSQLModule(s SharedSQL) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// " + Marker + " from internal/core/contract, internal/core/link and " + SavedQueriesFile + "; edits are lost, so edit the source and run task gen.\n")
	b.WriteString("\n/** Each table's columns and their DuckDB types, those of a load with a project's facts. */\n")
	b.WriteString("export const tables: Readonly<Record<string, Readonly<Record<string, string>>>> = {\n")
	for _, t := range s.Tables {
		b.WriteString("  " + t.Name + ": {\n")
		for _, c := range t.Columns {
			typ, ok := duckType(c.Type)
			if !ok {
				return nil, fmt.Errorf("shared sql: %s.%s has the type %q, which has no DuckDB name here", t.Name, c.Name, c.Type)
			}
			fmt.Fprintf(&b, "    %s: %q,\n", c.Name, typ)
		}
		b.WriteString("  },\n")
	}
	b.WriteString("};\n")
	b.WriteString("\n/** The column of a table that the database numbers, in line order, so no file holds it. */\n")
	b.WriteString("export const numbered: Readonly<Record<string, string>> = {\n")
	for _, t := range s.Tables {
		for _, c := range t.Columns {
			if c.Identity {
				b.WriteString("  " + t.Name + ": \"" + c.Name + "\",\n")
			}
		}
	}
	b.WriteString("};\n")
	b.WriteString("\n/** The views in the order they are made: each reads only those before it. */\n")
	b.WriteString("export const views: readonly { readonly name: string; readonly sql: string }[] = ")
	if err := writeJSON(&b, s.Views); err != nil {
		return nil, err
	}
	queries, err := sharedQueries(s.SavedQueries)
	if err != nil {
		return nil, err
	}
	b.WriteString("\n/** The saved queries gragas ships. */\n")
	b.WriteString("export const savedQueries: readonly { readonly name: string; readonly description: string; readonly sql: string }[] = ")
	if err := writeJSON(&b, queries); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

// sharedQueries reads the rows of the saved queries' file.
func sharedQueries(data []byte) ([]sharedQuery, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var out []sharedQuery
	for d.More() {
		var q sharedQuery
		if err := d.Decode(&q); err != nil {
			return nil, fmt.Errorf("shared sql: %s: %w", SavedQueriesFile, err)
		}
		out = append(out, q)
	}
	return out, nil
}

// writeJSON writes v as a TypeScript literal that ends the statement, with the
// SQL's < and > as they are.
func writeJSON(b *strings.Builder, v any) error {
	e := json.NewEncoder(b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		return fmt.Errorf("shared sql: %w", err)
	}
	b.WriteString(";\n")
	return nil
}

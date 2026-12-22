// Package schema is the schema command: it lists the tables a query can name,
// or the columns of one of them. It holds no table itself: it asks the session,
// which asks the core, and draws what comes back.
package schema

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 233

// Row is the one declaration of schema (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "schema", Order: Order, Spec: true, Context: kit.Anywhere, Ends: kit.EndsListing, State: kit.Built,
		Summary: "List the tables and columns a query reads",
		Examples: [2]kit.Example{
			{Line: "gragas schema", Does: "list the tables"},
			{Line: "gragas schema rules", Does: "list one table's columns"},
		},
		Exits:    []model.Word{model.Done},
		JSONKind: "schema",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	return &cobra.Command{
		Use:   "schema [table]",
		Short: Row().Summary,
		Long: `Lists the tables gragas query reads, each with what it holds and where
its rows come from: the rulebook, or the project, whose tables are there
only when the query is asked in one. With a table's name it lists that
table's columns, each with its type, whether it is part of the key,
whether it may be null, and what it holds. --json gives every table with
its columns.

Below the tables it names what else a query can read: the views made
from them, such as file_rules, the rules that apply to a file. A name no
table has ends usage and lists the ones there are. It needs no rulebook,
and it reads and changes nothing.

  gragas schema
  gragas schema rules
  gragas schema --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name, one := "", len(args) == 1
			if one {
				name = args[0]
			}
			return s.Exit(run(c, s, name, one))
		},
	}
}

func run(c *cobra.Command, s kit.Session, name string, one bool) int {
	if one && name == "" {
		return s.End(kit.Ending{Word: model.Usage, What: "a table's name is not empty", Next: "gragas schema"})
	}
	got := s.SchemaTables(c.Context(), name)
	if got.Usage != "" {
		if s.JSON() {
			s.Document(got)
		}
		return s.End(kit.Ending{Word: model.Usage, What: got.Usage + ". The tables are listed above", Next: "gragas schema",
			Lead: []model.Block{model.List{Items: got.Known}}})
	}
	if one {
		t := got.Tables[0]
		return kit.EndListing(s, got, t.Name+", "+model.Plural(len(t.Columns), "column"), columns(t))
	}
	return kit.EndListing(s, got, model.Plural(len(got.Tables), "table"), []model.Block{tables(got.Tables), views(got.Views)})
}

// views is a row for each thing a query reads beside the tables.
func views(all []model.SchemaView) model.Table {
	rows := make([][]string, len(all))
	for i, v := range all {
		rows[i] = []string{v.Name, v.From, v.Comment}
	}
	return listing("View", rows)
}

// tables is a row for each table.
func tables(all []model.SchemaTable) model.Table {
	rows := make([][]string, len(all))
	for i, one := range all {
		rows[i] = []string{one.Name, one.From, one.Comment}
	}
	return listing("Table", rows)
}

// listing is rows of a name, where it is from and what it holds. A short width
// drops where it is from first.
func listing(name string, rows [][]string) model.Table {
	return model.Table{Columns: []model.Column{{Title: name, Priority: 9}, {Title: "From", Priority: 3}, {Title: "What it holds", Priority: 8}}, Rows: rows}
}

// columns is what t holds, and a row for each of its columns.
func columns(t model.SchemaTable) []model.Block {
	rows := model.Table{Columns: []model.Column{{Title: "Column", Priority: 9}, {Title: "Type", Priority: 8}, {Title: "Key", Priority: 4}, {Title: "Null", Priority: 3}, {Title: "What it holds", Priority: 7}}}
	for _, c := range t.Columns {
		rows.Rows = append(rows.Rows, []string{c.Name, c.Type, yes(c.Key), yes(c.Nullable), c.Comment})
	}
	return []model.Block{model.Note{Text: t.Comment}, rows}
}

func yes(is bool) string {
	if is {
		return "yes"
	}
	return ""
}

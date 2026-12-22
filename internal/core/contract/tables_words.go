package contract

import "github.com/birdtable/go-sql/ddl"

// CopyTables are the tables a load derives, as go-sql ddl.Table values. One is
// rebuilt on every load, from rows the asking context selects, and is no file
// of a rulebook, so it is kept out of Tables, whose every table is a published
// file (TableFiles). A load hands the store these beside Tables, and the store
// is made with the statements that fill them; it holds no table name.
func CopyTables() []ddl.Table {
	return []ddl.Table{words()}
}

// words are the words of an item's text, one row a word of an item, for ranked
// word search. Which text feeds them (names, terms linked to tags, statements)
// is the asking context's. An item's length is the sum of its occurrences, so
// no second table keeps it.
func words() ddl.Table {
	return ddl.Table{
		Name:    "words",
		Comment: "words are the words of an item's text, one row a word of an item, for ranked word search.",
		Columns: []ddl.Column{
			required("item_id", "the thing the text was read from: what a search returns"),
			required("word", "one word of the item's text, as the asking context folds it"),
			{Name: "occurrences", Type: ddl.Integer, Check: "occurrences > 0", Comment: "how often the word is in the item's text"},
		},
		PrimaryKey: []string{"item_id", "word"},
	}
}

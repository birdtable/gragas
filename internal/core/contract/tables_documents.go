package contract

import "github.com/birdtable/go-sql/ddl"

// The tables that say where a guide is found and where it applies. A guide is
// found by the tags it is filed under, the same tags a rule is, and it applies
// where its scope holds, a row of the same scopes table a rule uses (D33): no
// second tag table and no second scope table. A row names a document, a tag
// and a scope that exist, or the load refuses it, since each is a foreign key
// that ddl.References turns into a query. The documents table is declared with
// the content tables (tables_content.go).

// documentTags are the tags a guide is filed under: a guide tagged part:go is
// the one a query over this table returns for a Go package.
func documentTags() ddl.Table {
	return link("document_tags", "the tags a guide is filed under", "document_id", "documents", "tag_id", "tags")
}

// documentScopes are the scopes a guide applies in.
func documentScopes() ddl.Table {
	return link("document_scopes", "the scopes a guide applies in", "document_id", "documents", "scope_id", "scopes")
}

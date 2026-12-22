package contract

import "github.com/birdtable/go-sql/ddl"

// sources are the things the rules cite: a standard, a guide, a study, an
// incident, a decision record, a vendor's document or an own decision.
func sources() ddl.Table {
	return ddl.Table{
		Name:    "sources",
		Comment: "sources are the things the rules cite: a standard, a guide, a study, an incident, a decision record, a vendor's document or an own decision.",
		Columns: []ddl.Column{
			required("source_id", "the source's slug, which a citation names"),
			oneOf("kind", "what it is", "standard", "guide", "study", "incident", "decision-record", "vendor-document", "own-decision"),
			required("title", "what it is called"),
			required("locator", "where it is: a URL, an ISBN, a DOI, an RFC or a decision slug"),
			optional("attribution", "who wrote it, when credited"),
			optional("verified", "the day someone opened it, YYYY-MM-DD"),
		},
		PrimaryKey: []string{"source_id"},
	}
}

// decisions are what was decided, with the reasons. What a decision cites, the
// sources, the rules and the bindings, are lists of names, as a rule's pros are.
func decisions() ddl.Table {
	return ddl.Table{
		Name:    "decisions",
		Comment: "decisions are what was decided, with the reasons. What a decision cites, the sources, the rules and the bindings, are lists of names.",
		Columns: []ddl.Column{
			required("decision_id", "the decision's slug, which history, exclusions and rules name"),
			required("title", "what it is called"),
			required("text", "what was decided and why"),
			{Name: "rejected", Type: ddl.List, Comment: "the options that were not taken, [] when none"},
			{Name: "cited_sources", Type: ddl.List, Comment: "the slugs of the sources it rests on, [] when none"},
			{Name: "cited_rules", Type: ddl.List, Comment: "the ids of the rules it rests on, [] when none"},
			{Name: "cited_bindings", Type: ddl.List, Comment: "the bindings it rests on, each <rule id> <tool> <key>, [] when none"},
			required("who", "who decided it"),
			required("decided_on", "the day, YYYY-MM-DD"),
			optional("supersedes", "the decision this one replaces"),
			optional("superseded_by", "the decision that replaced this one"),
			position("where the decision stands among those of its day, from 1; none comes last"),
		},
		PrimaryKey: []string{"decision_id"},
		ForeignKeys: []ddl.ForeignKey{
			{Columns: []string{"supersedes"}, Ref: "decisions", RefColumns: []string{"decision_id"}},
			{Columns: []string{"superseded_by"}, Ref: "decisions", RefColumns: []string{"decision_id"}},
		},
	}
}

// terms are the words a rulebook defines once.
func terms() ddl.Table {
	active := "'active'"
	status := oneOf("status", "a retired term stays in the file and no statement may use it", "active", "retired")
	status.Default = &active
	return ddl.Table{
		Name:    "terms",
		Comment: "terms are the words a rulebook defines once.",
		Columns: []ddl.Column{
			required("term_id", "the term's slug"),
			required("definition", "what the word means"),
			optional("literal", "the header name, package or other literal it stands for"),
			status,
		},
		PrimaryKey: []string{"term_id"},
	}
}

// documents are the guides a rulebook carries, each one a source. The text of
// a document is in its sections, which are a table of their own.
func documents() ddl.Table {
	return ddl.Table{
		Name:    "documents",
		Comment: "documents are the guides a rulebook carries, each one a source. The text of a document is in its sections, which are a table of their own.",
		Columns: []ddl.Column{
			required("document_id", "the document's slug"),
			required("source_id", "the source the document is"),
			required("title", "what it is called"),
		},
		PrimaryKey:  []string{"document_id"},
		ForeignKeys: []ddl.ForeignKey{refer("sources", "source_id")},
	}
}

// documentSections hold a document's long text, one row for each section in
// the order it is read.
func documentSections() ddl.Table {
	n := required("n", "the section's position, from 1")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	return ddl.Table{
		Name:    "document_sections",
		Comment: "document_sections hold a document's long text, one row for each section in the order it is read.",
		Columns: []ddl.Column{
			required("document_id", "the document"),
			n,
			required("heading", "its heading"),
			required("body", "its text"),
		},
		PrimaryKey:  []string{"document_id", "n"},
		ForeignKeys: []ddl.ForeignKey{refer("documents", "document_id")},
	}
}

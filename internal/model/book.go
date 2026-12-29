package model

// The rulebook's types: what a rulebook's files describe once they are read
// (format v3, docs/architecture.md section 7.1). They are types only (A4,
// arch.layers.11): no method reads a disk, and loading files into them is
// the format context's work.
//
// Every field's JSON name is its name in the schema under
// internal/host/assets/format/schema/v3/, and a repository test holds the two
// to each other in both directions. A field that carries text a person wrote
// says "display only", or "decides" when the engine acts on it (arch.ports.19):
// nothing a file says decides anything unless its comment says so.

// FormatVersion is the format version these types and schemas describe. A
// file carries its version inside it; a reader that finds an older one
// migrates it forward and one that finds a newer one stops and names both
// versions (store.schemas.2).
const FormatVersion = 3

// DocumentsEngine is the oldest gragas that reads the documents this one
// writes, contract 3.2's. An older one meets a bundle it can't read, so no
// release names a minimum below it.
const DocumentsEngine = "0.13.0"

// ContractVersion is the version of the contract, the documents gragas emits
// under --json: the one place it is written. Every document names it in one
// top-level field (cli.output.1), but SARIF in properties.contract, and the
// schemas under
// internal/host/assets/contract/schema/ are those of this version.
const ContractVersion = "3.2"

// RuleID is a rule's id, part.concern.number, frozen at birth and never
// reused. Decides: it is the key every reference to a rule uses.
type RuleID string

// Book is one rulebook as the format context loads it: the identity and the
// structure, and every entity of the other files. It is assembled, not read
// from one file, so no schema describes it as a whole. A rule's standing is
// not derived here: loaded from the tables, each rule carries the standing
// the store's rule_standing view gives it.
type Book struct {
	// Identity is rulebook.json.
	Identity RulebookIdentity
	// Structure is the layers, parts, concerns and kinds.
	Structure Structure
	// Rules are the rules of every YAML file and every Markdown block, in the
	// order of the structure.
	Rules []Rule
	// Clashed are the rules read whose id another rule of the book held
	// already, in the order read. They are no part of Rules and no check reads
	// them: only a renumber does, to give one of them an id of its own.
	Clashed []Rule `json:"-"`
	// Anchors is the anchor of the Markdown section each rule stands in, by
	// rule id. A rule written in YAML has none.
	Anchors map[RuleID]string
	// Terms are the rows of the terms.
	Terms []Term
	// Sources are the rows of the sources.
	Sources []Source
	// Decisions are the rows of the decisions.
	Decisions []Decision
	// Exclusions are the rows of the exclusions.
	Exclusions []Exclusion
	// RuleMaps are the files of rulemap/, in path order: each the rows this
	// rulebook declares toward one other.
	RuleMaps []RuleMapDecl
	// History is history.jsonl, in the order of its lines.
	History []HistoryEntry
	// ToolParts are, by tool, the parts the book's tools table says it is for.
	// A tool with none is for every project.
	ToolParts map[string][]string `json:"-"`
	// Signs are what shows a tag in a project, for the tags of every dimension
	// the book declares: the file_present and dependency matchers, and the path
	// matchers of a part's or a kind's tag; ordered by dimension, tag and row.
	Signs []Sign `json:"-"`
	// Vocabulary is what a tag can be, in a book loaded from the tables.
	Vocabulary Vocabulary `json:"-"`
}

// Opaque is a file kept opaque: its path below the book's folder, the digest
// of its bytes ("sha256:" and the sum in lower-case hex) and the bytes as they
// are. Nothing in it is read or checked by the format context; the context
// that owns its meaning reads it. The bindings/ records of an overlay are
// these (link owns what they mean).
type Opaque struct {
	// Path is relative to the book's folder, slash-separated.
	Path string
	// Digest is the digest of Data, as the file stands.
	Digest Digest
	// Data is the file's whole content.
	Data []byte
}

// A Sign is one way a tag shows in a project: a file whose path matches
// Pattern, or a dependency named Dependency in a manifest. One of the two is set.
type Sign struct {
	// Dimension and Tag are the tag as a project declares it, dimension:name.
	Dimension  string
	Tag        string
	Pattern    string
	Dependency string
}

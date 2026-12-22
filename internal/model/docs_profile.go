package model

// DocsPlace is where a host takes one exported field (docs/spec.md S49).
type DocsPlace string

// The places a docs profile may give a field.
const (
	DocsFrontMatter DocsPlace = "front matter"
	DocsBody        DocsPlace = "body"
	DocsOmitted     DocsPlace = "omitted"
)

// DocsField is where one exported field goes and what fills it: a column of a
// published table or view, or a fixed word. An omitted field has neither.
type DocsField struct {
	Name  string
	Place DocsPlace
	// Column is "table.column", "" when Value fills the field or it is omitted.
	Column string
	// Value is the word every page takes, as the page type of a host.
	Value string
	// Dimension keeps only the tags of one dimension, for rule_tags.tag_id.
	Dimension string
}

// DocsNav is the form a host takes its navigation in.
type DocsNav string

// The forms of a navigation fragment.
const (
	DocsNavMarkdown   DocsNav = "markdown"
	DocsNavDocusaurus DocsNav = "docusaurus"
)

// DocsProfile is how a docs host takes the exported pages. It is data: it
// holds no expression, condition or reference.
type DocsProfile struct {
	Name string
	// Fields are in the order of the exported fields.
	Fields []DocsField
	// RuleURL and GuideURL are the patterns of a rule's page and of a guide's
	// anchor under the docs base URL, with {table.column} holes.
	RuleURL  string
	GuideURL string
	// Nav is the form of the navigation fragment, "" for a host that takes none.
	Nav DocsNav
}

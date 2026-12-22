package model

// DocsPage is one page of a docs export, in bytes. No file is written for it
// here: Path is where the writer puts it, under the export's folder, with
// slashes.
type DocsPage struct {
	Path string
	// Title names the page where a navigation lists it.
	Title string
	Data  []byte
	// Source is the rows the page was made from, in one form, so that the same
	// rows give the same digest.
	Source []byte
	// Rendering is what the manifest lists of the page. Its two hashes are set
	// by whoever digests Data and Source.
	Rendering Rendering
}

// DocsTarget is where a rule's page, or a section of a guide, is published.
type DocsTarget struct {
	// Rule is set for a rule, Guide and Anchor for a section of a guide.
	Rule   string
	Guide  string
	Anchor string
	// URL is under the rulebook's docs base URL and Explorer under its
	// explorer URL; each is "" where the rulebook gives no such address.
	URL      string
	Explorer string
}

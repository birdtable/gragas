package model

// DocsPage is one page of a docs export, in bytes. No file is written for it
// here: Path is where the writer puts it, under the export's folder, with
// slashes.
type DocsPage struct {
	Path string
	Data []byte
	// Source is the rows the page was made from, in one form, so that the same
	// rows give the same digest.
	Source []byte
	// Rendering is what the manifest lists of the page. Its two hashes are set
	// by whoever digests Data and Source.
	Rendering Rendering
}

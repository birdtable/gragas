package model

// ExplorerCopy is the manifest of the explorer the program embeds.
type ExplorerCopy struct {
	// Version is the program's version the copy was built with.
	Version string `json:"version"`
	// Digest is over one line for each file, in the manifest's order.
	Digest     string              `json:"digest"`
	Packagings []ExplorerPackaging `json:"packagings"`
}

// ExplorerPackaging is one packaging's files.
type ExplorerPackaging struct {
	Name  string         `json:"name"`
	Files []ExplorerFile `json:"files"`
}

// ExplorerFile is one file: its path below the packaging's folder, with "/",
// and the digest of its bytes.
type ExplorerFile struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

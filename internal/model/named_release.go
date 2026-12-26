package model

// NamedRelease is a release a person names by its words, with no pin read: the
// repository it comes from, its version and the content hash it is held to.
type NamedRelease struct {
	Source, Version, ContentHash string
}

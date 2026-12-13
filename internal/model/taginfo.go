package model

// TagInfo is what a fetched release's tag says: the commit it names and, for
// an annotated tag, its message. A release's tag states the fingerprint of its
// tree in that message (release.ParseTagMessage), and the commit is what a
// project's lock keeps, so a tag moved to another commit is seen.
type TagInfo struct {
	// Commit is the full object name of the commit the tag names, the one
	// whose files the release's folder holds.
	Commit string
	// Message is the annotated tag's message as the tag object stores it:
	// everything after the first blank line, which ends the object's header
	// lines, so a signature block, if there is one, is in it. It is "" for a
	// lightweight tag, which has none.
	Message string
	// Annotated is false for a lightweight tag.
	Annotated bool
	// Folder is true when the source is a versions folder and not a git
	// repository: it has no tag, so no commit and no message, and it states
	// no fingerprint. The release is held to the content hash the maintainer
	// gives, or the one the fetch computes is shown for the yes.
	Folder bool
}

// FolderTag is what Remote.TagFolder made of a release folder: one commit
// whose tree is the folder's, and the annotated tag on it. Nothing else is
// made or moved.
type FolderTag struct {
	// Tag is the tag's name, v and the release's version.
	Tag string
	// Object is the full object name of the annotated tag.
	Object string
	// Commit is the full object name of the commit the tag names.
	Commit string
	// Tree is the full object name of the commit's tree, the folder's files.
	Tree string
	// Parent is the commit HEAD named when the step ran, the commit's one
	// parent, "" when the repository had no commit yet.
	Parent string
}

package release

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TagPlan is what the release tag step makes of a release folder: the tag's
// name, v and the release's version, and its message, WriteTagMessage's,
// which the commit holds too.
type TagPlan struct {
	// Tag is v and the version the folder's rulebook.json states.
	Tag string
	// Stated is what the message states: the rulebook's name and version
	// from its rulebook.json, and the fingerprint recomputed from the folder.
	Stated TagMessage
	// Message is WriteTagMessage's text of Stated.
	Message string
	// Files is how many files the folder holds, every one of them in the
	// tag's tree.
	Files int
	// Unjudged is how many of them are no text, so the names list was not
	// asked of them; 0 where there is no list.
	Unjudged int
}

// PlanTag reads the release folder at book as a fetched release is read
// before anything of it is trusted: one with a release entry of the old
// layout, a file that is not plain or past the bound, more files than a
// release may hold, no rulebook.json, or a contract of another major than
// this engine's is refused (or not ready), as Fetch refuses it. walked is the walk of the folder, made
// by the caller from the folder itself, and its fingerprint is the one
// stated, never one read from a file in the folder. The files counted and the
// rulebook.json read are held to that walk, so one that changed, came or went since
// is refused, and so is a folder that is no package an installer takes as it
// stands (Package.Holds), or that holds a name say hides (Unlisted; a nil say is
// no names list). The message is WriteTagMessage's, so it is the one form
// ParseTagMessage reads back.
func PlanTag(tree port.Tree, book model.Root, walked model.TreeSum, say func(string) string) (TagPlan, error) {
	if err := noLegacy(tree, book); err != nil {
		return TagPlan{}, err
	}
	files := walked.Files
	if files == nil {
		files = map[string]string{} // a walk that found no file is still a walk
	}
	list, err := listTree(tree, book, files)
	if err != nil {
		return TagPlan{}, err
	}
	line, err := tableNames(list.FormBytes)
	if err != nil {
		return TagPlan{}, err
	}
	stated := TagMessage{Rulebook: line.name, Version: line.version, Fingerprint: walked.Fingerprint}
	msg, err := WriteTagMessage(stated)
	if err != nil {
		return TagPlan{}, err
	}
	paths, read := summedFiles(tree, book, list)
	if err := (Package{Name: line.name, Version: line.version, License: line.license}).Holds(paths, read); err != nil {
		return TagPlan{}, err
	}
	unjudged, err := Unlisted(paths, read, say)
	if err != nil {
		return TagPlan{}, err
	}
	return TagPlan{Tag: "v" + line.version, Stated: stated, Message: msg, Files: len(list.Files), Unjudged: unjudged}, nil
}

// tableNames is the rulebook table's line, which names the rulebook and the
// release's version.
func tableNames(table []byte) (rulebookLine, error) {
	line, err := rulebookOf(table)
	if err != nil {
		return rulebookLine{}, err
	}
	if line.name == "" || line.version == "" {
		return rulebookLine{}, refuse(FileNotPlain, "%s states no name or no version, so the release it is cannot be named", RulebookTable)
	}
	return line, nil
}

// TableName is the rulebook's name a release's rulebook.json states, read as the
// tag step reads it. The name is text of the release, and no one has judged it.
func TableName(table []byte) (string, error) {
	line, err := tableNames(table)
	return line.name, err
}

// TableVersion is the version a release's rulebook.json states, read as the
// tag step reads it; false where it states no one.
func TableVersion(table []byte) (string, bool) {
	line, err := tableNames(table)
	return line.version, err == nil
}

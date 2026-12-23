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
}

// PlanTag reads the release folder at book as a fetched release is read
// before anything of it is trusted: one with a release entry of the old
// layout, a file that is not plain or past the bound, more files than a
// release may hold, no rulebook.json, or a contract of another major than
// this engine's is refused (or not ready), as Fetch refuses it. walked is the walk of the folder, made
// by the caller from the folder itself, and its fingerprint is the one
// stated, never one read from a file in the folder. The files counted and the
// rulebook.json read are held to that walk, so one that changed, came or went since
// is refused. The message is WriteTagMessage's, so it is the one form
// ParseTagMessage reads back.
func PlanTag(tree port.Tree, book model.Root, walked model.TreeSum) (TagPlan, error) {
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
	name, version, err := tableNames(list.FormBytes)
	if err != nil {
		return TagPlan{}, err
	}
	stated := TagMessage{Rulebook: name, Version: version, Fingerprint: walked.Fingerprint}
	msg, err := WriteTagMessage(stated)
	if err != nil {
		return TagPlan{}, err
	}
	return TagPlan{Tag: "v" + version, Stated: stated, Message: msg, Files: len(list.Files)}, nil
}

// tableNames is the rulebook's name and the release's version, as the
// rulebook table states them.
func tableNames(table []byte) (name, version string, err error) {
	line, err := rulebookOf(table)
	if err != nil {
		return "", "", err
	}
	if line.name == "" || line.version == "" {
		return "", "", refuse(FileNotPlain, "%s states no name or no version, so the release it is cannot be named", RulebookTable)
	}
	return line.name, line.version, nil
}

// TableVersion is the version a release's rulebook.json states, read as the
// tag step reads it; false where it states no one.
func TableVersion(table []byte) (string, bool) {
	_, version, err := tableNames(table)
	return version, err == nil
}

package release

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// TagPlan is what the release tag step makes of a release folder: the tag's
// name, v and the release's version, and its message, WriteTagMessage's,
// which the commit holds too.
type TagPlan struct {
	// Tag is v and the version the folder's bundle states.
	Tag string
	// Stated is what the message states: the rulebook's name and version
	// from the bundle, and the fingerprint recomputed from the folder.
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
// release may hold, no bundle.json, or a contract of another major than
// this engine's is refused (or not ready), as Fetch refuses it. The bundle's
// identity.name is the rulebook's name and its release.version the version,
// which identity.version must equal. walked is the walk of the folder, made
// by the caller from the folder itself, and its fingerprint is the one
// stated, never one read from a file in the folder. The files counted and the
// bundle read are held to that walk, so one that changed, came or went since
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
	names := bundleNames
	if Form(list) == RulebookTable {
		names = tableNames
	}
	name, version, err := names(list.FormBytes)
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

// bundleNames is the rulebook's name, the bundle's identity.name, and the
// release's version, its release.version, which identity.version states
// too: a bundle that lacks either, or whose two versions differ, is
// refused, for the tag would name a release the folder is not.
func bundleNames(bundle []byte) (name, version string, err error) {
	doc, err := ordered.ParseStrict(bundle)
	head, ok := doc.(*ordered.Map)
	if err != nil || !ok {
		return "", "", refuse(FileNotPlain, "%s is not a JSON document", BundlePath)
	}
	identity, identityIsMap := head.Val("identity").(*ordered.Map)
	rel, releaseIsMap := head.Val("release").(*ordered.Map)
	if !identityIsMap || !releaseIsMap || identity == nil || rel == nil {
		return "", "", refuse(FileNotPlain, "%s holds no identity or no release, so the release it is cannot be named", BundlePath)
	}
	name, nameIsText := identity.Val("name").(string)
	version, versionIsText := rel.Val("version").(string)
	if !nameIsText || !versionIsText || name == "" || version == "" {
		return "", "", refuse(FileNotPlain, "%s states no identity.name or no release.version, so the release it is cannot be named", BundlePath)
	}
	own, ownIsText := identity.Val("version").(string)
	if !ownIsText || own != version {
		return "", "", refuse(FileNotPlain, "%s states the release %s and the identity %s, so it is no one release a tag could name",
			BundlePath, clip(version), clip(own))
	}
	return name, version, nil
}

// BundleVersion is the version a release folder's bundle states, read as the
// tag step reads it (bundleNames); false where the bundle states no one.
func BundleVersion(bundle []byte) (string, bool) {
	_, version, err := bundleNames(bundle)
	return version, err == nil
}

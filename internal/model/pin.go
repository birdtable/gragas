package model

import "strings"

// Pin is a project's pin, the one small file in which a repository names its
// rulebook (.gragas/pin.json): one JSON object on one line, in the canonical
// form go-files' jsonl writes, its members in byte order. Its version is
// Format, an integer from 1, as the lock's is. It holds four members always,
// the release a pin follows, Version and ContentHash, both or neither, and,
// each on its own, the fingerprint of the key its releases are signed with and
// the publishers of checker code the project takes.
type Pin struct {
	// Rulebook is the rulebook's short name, never empty.
	Rulebook string `json:"rulebook"`
	// Source is where the rulebook is. With no Version, a folder of the
	// repository, relative to the folder that holds .gragas/, slash-separated,
	// with no empty, "." or ".." step and no slash at either end; "." alone is
	// that folder itself. With a Version, where its releases are fetched
	// from: a git host, a mirror or a path on this machine, never a folder of
	// the repository.
	Source string `json:"source"`
	// Tags are the tags the project declares, each dimension:name, none twice,
	// in the pin's order. The "part" dimension names the parts in play, at
	// least one, and "kind" the kinds of program (spec 16.2, S73), by which
	// status and the agent files filter and which a manifest narrows.
	Tags []string `json:"tags"`
	// Format is the pin file's own version, an integer from 1 up to the one
	// this gragas reads, named as the lock's is. It is not the rulebook's
	// format.
	Format int `json:"format"`
	// Version is the release the project follows, a semantic version with no
	// v; its tag is v and the version. Empty when the rulebook is a folder of
	// the repository.
	Version string `json:"version,omitzero"`
	// ContentHash is the hash the release's tree must have, go-files'
	// treesum digest: "t2:" and 64 lowercase hex digits, the sha256 of the
	// tree's listing, every folder, file and link but .git, by path, in path
	// order, a file by the sha256 of its bytes. Set exactly when Version is.
	ContentHash string `json:"content_hash,omitzero"`
	// KeyFingerprint is the fingerprint of the key the release's signature
	// must verify with, written key in the pin, in the form
	// ssh.FingerprintSHA256 gives ("SHA256:" and 43 unpadded base64
	// characters); empty when the pin names none. Set only with a Version: a
	// folder of the repository is not signed.
	KeyFingerprint string `json:"key,omitzero"`
	// Places are what the project names, by a place's id: a list of texts,
	// one bare text where the place takes one, or a list by each group's
	// name; nil where the project names nothing.
	Places map[string]any `json:"places,omitzero"`
	// Publishers are the publishers of checker code a person of this project
	// said yes to, each by the name a release gives it (PublisherName), in
	// byte order, none twice; nil when the pin names none. Set only with a
	// Version. A name is text a release states: the release's ContentHash
	// holds the code itself.
	Publishers []string `json:"publishers,omitzero"`
}

// The dimensions whose tags choose rules: a rule's scope names parts and kinds.
const (
	PartDimension = "part"
	KindDimension = "kind"
)

// A MissingTag is a package that declares no tag of a dimension that asks for
// one: it refuses an answer about the package, or warns of it.
type MissingTag struct {
	Package   string
	Dimension string
	// Warns is a dimension that warns. The zero value refuses.
	Warns bool
}

// DeclaredTags are parts and kinds as a pin declares them.
func DeclaredTags(parts, kinds []string) []string {
	var tags []string
	for _, p := range parts {
		tags = append(tags, PartDimension+":"+p)
	}
	for _, k := range kinds {
		tags = append(tags, KindDimension+":"+k)
	}
	return tags
}

// Parts are the names of the pin's part tags, in its order.
func (p Pin) Parts() []string { return p.named(PartDimension) }

// Kinds are the names of the pin's kind tags, in its order; nil when none.
func (p Pin) Kinds() []string { return p.named(KindDimension) }

func (p Pin) named(dimension string) []string {
	var names []string
	for _, t := range p.Tags {
		if name, ok := strings.CutPrefix(t, dimension+":"); ok {
			names = append(names, name)
		}
	}
	return names
}

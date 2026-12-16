package model

// Pin is a project's pin, the one small file in which a repository names its
// rulebook (.gragas/pin.json): one JSON object on one line, in the canonical
// form go-files' jsonl writes, its members in byte order. Its version is
// Format, an integer from 1, as the lock's is. It holds four members always,
// the release a pin follows, Version and ContentHash, both or neither, and
// the kinds the project declares and the fingerprint of the key its releases
// are signed with, each on its own.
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
	// Parts are the parts in play for the project, at least one, none empty,
	// in the pin's order.
	Parts []string `json:"parts"`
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
	// Kinds are the kinds the project declares (spec 16.2, S73), in the pin's
	// order, none empty and none twice; empty when the pin names none.
	// Status and the agent files filter by them, and a manifest narrows them.
	Kinds []string `json:"kinds,omitzero"`
	// KeyFingerprint is the fingerprint of the key the release's signature
	// must verify with, written key in the pin, in the form
	// ssh.FingerprintSHA256 gives ("SHA256:" and 43 unpadded base64
	// characters); empty when the pin names none. Set only with a Version: a
	// folder of the repository is not signed.
	KeyFingerprint string `json:"key,omitzero"`
}

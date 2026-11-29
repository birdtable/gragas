package model

// Pin is a project's pin, the one small file in which a repository names its
// rulebook (.gragas/pin.yaml). Format 1 holds four keys; format 2 adds the
// release a pin follows, Version and ContentHash, both or neither.
type Pin struct {
	// Rulebook is the rulebook's short name, never empty.
	Rulebook string
	// Source is where the rulebook is. With no Version, a folder of the
	// repository, relative to the folder that holds .gragas/, slash-separated,
	// with no empty, "." or ".." step and no slash at either end; "." alone is
	// that folder itself. With a Version, where its releases are fetched
	// from: a git host, a mirror or a path on this machine, never a folder of
	// the repository.
	Source string
	// Parts are the parts in play for the project, at least one, none empty,
	// in the pin's order.
	Parts []string
	// Format is the pin file's own version, a whole number from 1 up to the
	// one this gragas reads. It is not the rulebook's format.
	Format int
	// Version is the release the project follows, a semantic version with no
	// v; its tag is v and the version. Empty when the rulebook is a folder of
	// the repository.
	Version string
	// ContentHash is the hash the release's tree must have, go-files'
	// treesum digest: "t2:" and 64 lowercase hex digits, the sha256 of the
	// tree's listing, every folder, file and link but .git, by path, in path
	// order, a file by the sha256 of its bytes. Set exactly when Version is.
	ContentHash string
}

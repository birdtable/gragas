package model

// LockRecord is the lock of a project in its final form (D18): what the release
// resolved to and the digests that hold it, read from and written to
// .gragas/lock.json. It names every field it holds; a lock with a member it
// does not name is refused when read, so a field added in a file is never
// dropped quietly. It holds no digest of the bundle: the release is held by
// the digest of each of its rule files.
type LockRecord struct {
	// Format is the number of the lock's form, from 1, the same key and
	// numbering as the pin's. A gragas refuses a lock of a newer form.
	Format int `json:"format"`
	// Release is the rulebook's short name.
	Release string `json:"release"`
	// Version is the release, a semantic version written whole with no v.
	Version string `json:"version"`
	// Commit is the commit the release's tag names, in full lower-case hex,
	// as it was when the release was fetched, or empty for a release read
	// from a folder, which has no tag.
	Commit string `json:"commit"`
	// Fingerprint is the release's fingerprint, the sum of its tree that the
	// pin's content hash names.
	Fingerprint string `json:"fingerprint"`
	// Files are the digest of each rule file of the release, by its path
	// within the release, in byte order of the path, as computed when the
	// release was fetched. A file read later is held to its digest.
	Files []LockFile `json:"files"`
	// Tools are the tool files installed for the release, each with its
	// digest, in byte order of the path.
	Tools []LockFile `json:"tools"`
	// Accepted is every plan a person accepted, oldest first. It stays in the
	// lock until the project's yes is held by the history.
	Accepted []LockAccepted `json:"accepted"`
	// Plugins are the plugin entries the release resolved, in byte order of
	// the name.
	Plugins []LockPlugin `json:"plugins"`
}

// LockFile is a file the lock holds by digest.
type LockFile struct {
	// Path is the file's slash-separated path.
	Path string `json:"path"`
	// Digest is the file's digest, as the digest package writes one.
	Digest string `json:"digest"`
}

// LockPlugin is a plugin entry of the lock.
type LockPlugin struct {
	// Name is the plugin's name.
	Name string `json:"name"`
	// Version is the plugin's version, a semantic version with no v.
	Version string `json:"version"`
	// Digest is the digest of the plugin's module.
	Digest string `json:"digest"`
}

// LockAccepted is a plan accepted, with the command that carried it.
type LockAccepted struct {
	// Who is who accepted it.
	Who string `json:"who"`
	// When is the day, as 2006-01-02.
	When string `json:"when"`
	// Plan is the digest of the plan.
	Plan string `json:"plan"`
	// Command is the command that carried the plan.
	Command string `json:"command"`
}

// ReleaseVersion is the release the lock holds, or "" when there is no lock.
func (l *LockRecord) ReleaseVersion() string {
	if l == nil {
		return ""
	}
	return l.Version
}

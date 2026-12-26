package model

import "strings"

// Placed is one release a storage medium placed or holds: the folder of its
// files in the releases cache, and what its source says of it beside the
// files. A git source says the commit its tag names and the tag's message; a
// versions folder has neither, so Info.Folder is true and it states no
// fingerprint.
type Placed struct {
	// Root is the absolute folder under the releases cache that holds the
	// release's files.
	Root Root
	// Info is what the source says of the release.
	Info TagInfo
	// Filled is set for a copy made from an installed package and found by its
	// fingerprint alone. Info is then the zero value where no source was asked,
	// which says nothing of the release's tag, not that it states nothing. A
	// check that asked for the tag puts what it says there.
	Filled bool
}

// ProjectRelease is one release a project is held to: which one it is, the
// fingerprint the project has recorded for it, and where the project has it
// installed.
type ProjectRelease struct {
	// Root is the project's root, which no package is taken from outside of.
	Root Root
	// Rulebook is the rulebook's short name.
	Rulebook string
	// Source is where the release is fetched from.
	Source string
	// Version is the release's version, with no v.
	Version string
	// Fingerprint is the one the project's own files record, "" where none
	// does, and then no copy is found by it.
	Fingerprint string
	// Package is the place of the installed package that holds the release, a
	// slash path below Root, "" where the lock names none.
	Package string
}

// TreeSum is what one walk of a release's folder answers: the fingerprint of
// the tree and the digest of each file it was made from. The zero value is no
// walk, and holds nothing.
type TreeSum struct {
	// Root is the folder walked, as the caller named it. Decides: the answer
	// holds for this folder and no other.
	Root Root
	// Fingerprint is the tree's digest, as Remote.Sum answers it. Decides: a
	// release is read only when its tree has the fingerprint wanted.
	Fingerprint string
	// Files is the lowercase hex of each file's sha256, by its slash path from
	// Root, for every file the fingerprint covers. Decides: a file is used only
	// with the bytes that have its digest here.
	Files map[string]string
}

// TreeSumOf is the walk of root that gave fingerprint, read from the listing
// go-files' treesum hashes: a line for each entry, its kind, its path and, for
// a file, the hex of its bytes, tabs between. A folder and a link give no
// digest. A path holds no tab and no newline, since treesum refuses both.
func TreeSumOf(root Root, fingerprint string, listing []byte) TreeSum {
	files := map[string]string{}
	for line := range strings.Lines(string(listing)) {
		kind, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if at, sum, ok := strings.Cut(rest, "\t"); ok && kind == "file" {
			files[at] = sum
		}
	}
	return TreeSum{Root: root, Fingerprint: fingerprint, Files: files}
}

// Newest is the highest of versions, each major.minor.patch, by number and not
// by text, or "" for none: 1.10.0 is above 1.9.0. A version that is no
// major.minor.patch is never named.
func Newest(versions []string) string {
	best, bestKey := "", [3]int{-1, -1, -1}
	for _, v := range versions {
		k, ok := versionKey(v)
		if !ok {
			continue
		}
		if k[0] > bestKey[0] || k[0] == bestKey[0] && (k[1] > bestKey[1] || k[1] == bestKey[1] && k[2] > bestKey[2]) {
			best, bestKey = v, k
		}
	}
	return best
}

// versionKey reads v as three whole numbers split at its two dots; none other
// is a version.
func versionKey(v string) ([3]int, bool) {
	var k [3]int
	part, n := 0, 0
	digits := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c >= '0' && c <= '9':
			n = n*10 + int(c-'0')
			digits = true
			if n > 1<<30 {
				return k, false
			}
		case c == '.' && digits && part < 2:
			k[part] = n
			part, n, digits = part+1, 0, false
		default:
			return k, false
		}
	}
	if !digits || part != 2 {
		return k, false
	}
	k[2] = n
	return k, true
}

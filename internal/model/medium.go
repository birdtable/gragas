package model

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

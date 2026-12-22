package pinned

import "regexp"

// PublicTextCommitFile is the file that names the birdtable/ci commit the copies under gate/public-text are
// taken at. The push tier runs that copy on a person's machine, so it is a full commit a change names and a
// reviewer reads, and never main.
const PublicTextCommitFile = "gate/public-text-commit.txt"

// PublicTextCommit is the commit the text of PublicTextCommitFile names, the one reading that gragas-dev's
// refresh of gate/public-text and the test of its pin both use. It is false unless exactly one line of the
// text is a full commit.
func PublicTextCommit(text []byte) (string, bool) {
	m := regexp.MustCompile(`(?m)^[0-9a-f]{40}$`).FindAll(text, -1)
	if len(m) != 1 {
		return "", false
	}
	return string(m[0]), true
}

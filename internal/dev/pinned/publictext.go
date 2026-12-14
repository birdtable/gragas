package pinned

import "regexp"

// PublicTextCall is the birdtable/ci commit workflow, the text of .github/workflows/public-text.yml, calls, the one
// reading of that line that gragas-dev's refresh of gate/public-text and the test of its pin both use. It is false
// when the workflow calls none at a full commit.
func PublicTextCall(workflow []byte) (string, bool) {
	m := regexp.MustCompile(`birdtable/ci/\.github/workflows/public-text\.yml@([0-9a-f]{40})\b`).FindSubmatch(workflow)
	if m == nil {
		return "", false
	}
	return string(m[1]), true
}

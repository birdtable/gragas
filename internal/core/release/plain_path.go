package release

import (
	"io/fs"
	"strings"
	"unicode"
)

// PlainPath says whether at is a clean slash path below the folder it is read
// from, in UTF-8, with no control character, no backslash and no step that is
// .git in any case.
func PlainPath(at string) bool {
	if at == "." || !fs.ValidPath(at) || strings.Contains(at, `\`) || strings.ContainsFunc(at, unicode.IsControl) {
		return false
	}
	for step := range strings.SplitSeq(at, "/") {
		if strings.EqualFold(step, ".git") {
			return false
		}
	}
	return true
}

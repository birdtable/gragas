package release

import (
	"strconv"
	"strings"
)

// MarshalList writes l in the format ParseList reads, for the tests that
// build a digest list to read. No release writes one.
func MarshalList(l List) []byte {
	var b strings.Builder
	b.WriteString(header(ListVersion) + "\n")
	b.WriteString("format " + strconv.Itoa(l.Format) + "\n")
	b.WriteString("contract " + l.Contract + "\n")
	for _, e := range l.Files {
		b.WriteString(e.Digest + "  " + e.Path + "\n")
	}
	return []byte(b.String())
}

package model

import (
	"fmt"
	"strings"
)

// ExplorerLink is the address of the rule's view in the explorer that is at
// base: the explorer's routes are hashes, so the route follows the address as
// the rulebook writes it, since a host may not take a slash it did not give.
// It is "" where base is, and where base holds a "#" of its own, which a route
// cannot follow (S72). The id is escaped as one segment of a path.
func ExplorerLink(base string, id RuleID) string {
	if base == "" || strings.Contains(base, "#") {
		return ""
	}
	var b strings.Builder
	b.WriteString(base + "#/rules/")
	for i := range len(id) {
		if c := id[i]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~$&+=:@", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

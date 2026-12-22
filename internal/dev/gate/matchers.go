package gate

import (
	"fmt"
	"strings"
)

// PathMatchers holds the path matchers of rules (the paths of each rule's
// scope) to the one meaning of a glob, internal/pathglob's: a * stops at a /,
// so a pattern that starts with * but not **/ holds a file at the root and
// nothing deeper. *.go is no Go file of a folder, though it reads as one. A
// matcher means the depth it writes: **/*.go for any depth, a root file named
// literally (go.mod). Each finding names the rule's file and line, the rule and
// the pattern.
func PathMatchers(rules []Rule) []string {
	var out []string
	for _, r := range rules {
		scope := r.Fields.Sub("scope")
		if scope == nil {
			continue
		}
		for _, p := range scope.List("paths") {
			g, ok := p.(string)
			if !ok || !strings.HasPrefix(g, "*") || g == "**" || strings.HasPrefix(g, "**/") {
				continue
			}
			// A rule read from a bundle has no file: its id names it.
			at := r.ID
			if r.File != "" {
				at = fmt.Sprintf("%s:%d: %s", r.File, r.Line, r.ID)
			}
			out = append(out, Printable(fmt.Sprintf("%s: scope.paths %q starts with * but not **/, so it holds only a file at the root; start it with **/ for any depth, or name the root file literally",
				at, g)))
		}
	}
	return out
}

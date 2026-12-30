// Package link is the enforcement link's context: how the book's bindings
// reach the tools. It settles the entries each plugin is given to write a
// tool's preset (Shippable), names the mark a generated preset carries, and
// holds a rulebook's checker code to the rows that declare it (Checkers).
// Nothing in this package names a tool: a tool's own reading is its plugin's.
package link

import "regexp"

// subjectForm is a rule id as the format schema holds one
// (defs.schema.json, id).
var subjectForm = regexp.MustCompile(`^[a-z]+\.[a-z0-9]+(?:-[a-z0-9]+)*\.[1-9][0-9]*$`)

// IsRuleID says s has the form of a rule id.
func IsRuleID(s string) bool { return subjectForm.MatchString(s) }

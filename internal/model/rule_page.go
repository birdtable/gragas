package model

import "strings"

// RulePage is the address of the page of the rule id below base, the
// rulebook's docs or explorer address: "" where the identity gives no base,
// for an address is never guessed.
func RulePage(base string, id RuleID) string {
	if base == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + "/" + string(id)
}

package model

import (
	"fmt"
	"strings"
)

// BrokenCheck is what one check of the tables found in a load: its first rows, each the
// values its query answered, and how many more there were. A value is quoted as
// Go quotes a string, is NULL, or is said by its length alone when it is long.
type BrokenCheck struct {
	Check string
	Rows  [][]string
	More  int
}

// BrokenChecks is what the store's refusal of a load carries when checks find rows:
// every such check, in the order they were handed over. errors.As reaches it,
// and the refusal matches port.ErrRulebookRefused.
type BrokenChecks struct {
	Checks []BrokenCheck
}

// Error is each check by name with its rows, on one line.
func (b *BrokenChecks) Error() string {
	checks := make([]string, len(b.Checks))
	for i, c := range b.Checks {
		rows := make([]string, len(c.Rows))
		for j, r := range c.Rows {
			rows[j] = strings.Join(r, " ")
		}
		checks[i] = fmt.Sprintf("the check %q found a row: %s", c.Check, strings.Join(rows, ", "))
		if c.More > 0 {
			checks[i] += fmt.Sprintf(" and %d more", c.More)
		}
	}
	return strings.Join(checks, "; ")
}

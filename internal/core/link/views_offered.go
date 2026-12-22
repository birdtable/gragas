package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// StandingNotOffered is why a query that reads rule_standing is refused.
const StandingNotOffered = "rule_standing is not offered: a rule's standing is what gragas status says"

// OfferedViews are the views gragas query offers, the one list of them.
// rule_standing is not on it: a query's tables do not hold all that a rule's
// standing is read from.
func OfferedViews() []string {
	return []string{
		"rules_in_force", "tag_levels", "tag_closure", "scope_needs", "package_context", "file_context",
		"file_scopes", "package_scopes", "exemption_scopes", "rule_packages", "file_rules", "package_rules",
		// proposed rules, which no check holds
		"proposed_rule_packages", "proposed_file_rules", "proposed_package_rules",
	}
}

// AsOffered is views as a query loads them: each one OfferedViews does not name
// keeps its name, so the engine binds a query to it however the query names it,
// and reading it raises StandingNotOffered in place of rows. No offered view
// may read one that is not.
func AsOffered(views []port.Definition) []port.Definition {
	offered := OfferedViews()
	// Every column raises it and the filter does too: a count reads no column,
	// and the engine drops a join on a constant column without reading a row.
	raise := `CAST(error('` + strings.ReplaceAll(StandingNotOffered, "'", "''") + `') AS VARCHAR)`
	out := slices.Clone(views)
	for i, d := range out {
		if !slices.Contains(offered, d.Name) {
			out[i].Query = "SELECT " + raise + " AS rule_id, " + raise + " AS status, " + raise + " AS strength, " + raise +
				" AS standing WHERE " + raise + " IS NULL"
		}
	}
	return out
}

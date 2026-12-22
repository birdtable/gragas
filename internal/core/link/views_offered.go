package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// StandingNotOffered is why a query that reads rule_standing is refused.
const StandingNotOffered = "rule_standing is not offered: a rule's standing is what gragas status says"

// An OfferedView is a view gragas query offers: its name, and one sentence of
// what it holds.
type OfferedView struct{ Name, Holds string }

// Offered are the views gragas query offers, the one list of them.
// rule_standing is not on it: a query's tables do not hold all that a rule's
// standing is read from.
func Offered() []OfferedView {
	return slices.Concat([]OfferedView{
		{"rules_in_force", "the rules a check holds, those active or on trial, each with its strength"},
		{"tag_levels", "each tag, whether it is judged for a file or for a package, and the field a scope counts it in"},
		{"tag_closure", "each tag with every tag it implies, directly or through another"},
		{"scope_needs", "each scope, how many fields it requires a tag of, and whether it is judged for a file"},
		{"package_context", "each package's tags as scopes and exemptions read them, and whether each is declared"},
		{"file_context", "each file's tags, its own and its package's, as scopes read them"},
		{"file_scopes", "each file with each scope judged for a file that holds for it"},
		{"package_scopes", "each package with each scope judged for a package that holds for it"},
		{"exemption_scopes", "each package with each scope whose exemptions hold there, judged by its folder"},
	}, offeredRules("", "rules in force"),
		offeredRules("proposed_", "proposed rules, which no check holds"))
}

// offeredRules are the three views ruleViews writes with prefix, whose rules
// are what of says.
func offeredRules(prefix, of string) []OfferedView {
	return []OfferedView{
		{prefix + "rule_packages", "each package with each rule of its parts, among the " + of},
		{prefix + "file_rules", "each file with each rule that applies to it and the scope that held, among the " + of},
		{prefix + "package_rules", "each package with each rule that a scope judged for a package gives it, among the " + of},
	}
}

// OfferedViews are the names of Offered, in its order.
func OfferedViews() []string {
	offered := Offered()
	names := make([]string, len(offered))
	for i, v := range offered {
		names[i] = v.Name
	}
	return names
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

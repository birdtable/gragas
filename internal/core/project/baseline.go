package project

import (
	"cmp"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// ParseBaseline is the old findings of the record at file (spec 16.7), by
// tool, rule and file.
func ParseBaseline(file string, data []byte) ([]model.BaselineRow, error) {
	record, err := ParseWeakerRecord(file, data)
	return record.Findings, err
}

type baselineKey struct{ tool, rule, path string }

func keyOf(r model.BaselineRow) baselineKey { return baselineKey{r.Tool, r.Rule, r.Path} }

func byBaselineKey(a, b model.BaselineRow) int {
	return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Path, b.Path))
}

// Counted is what a report holds against the record, for the report's tool.
type Counted struct {
	// Next is the whole record as a yes would leave it.
	Next []model.BaselineRow
	// Grown are the rows of the report no flag lets in, each above what the
	// record holds.
	Grown []Growth
	// Added are the rows that go up and are let in.
	Added []Growth
	// Fewer is how many findings the record holds that the report does not.
	Fewer int
}

// Growth is a rule in a file with more findings than recorded.
type Growth struct {
	Rule, Path string
	Was, Now   int
}

// Recording is how a report may raise the record.
type Recording struct {
	// First says there is no record: every finding is old.
	First bool
	// NewRules lets in rules the record holds nothing of for the tool, and
	// Moved files it holds nothing of: for each rule, no more in all than the
	// record holds in files where the report now finds nothing.
	NewRules, Moved bool
}

// recordedOf is what have holds for tool: the count of each rule and file, and
// the rules and files it names.
func recordedOf(have []model.BaselineRow, tool string) (counts map[baselineKey]int, rules, files map[string]bool) {
	counts, rules, files = map[baselineKey]int{}, map[string]bool{}, map[string]bool{}
	for _, row := range have {
		if row.Tool == tool {
			counts[keyOf(row)] = row.Count
			rules[row.Rule], files[row.Path] = true, true
		}
	}
	return counts, rules, files
}

// goneCounts is, for each rule, the findings the record holds in files where
// found holds nothing: what a move may bring into another file.
func goneCounts(recorded map[baselineKey]int, found []model.BaselineRow) map[string]int {
	now := map[string]bool{}
	for _, row := range found {
		now[row.Path] = true
	}
	out := map[string]int{}
	for k, n := range recorded {
		if !now[k.path] {
			out[k.rule] += n
		}
	}
	return out
}

// CountReport is what found, the rows a report of tool holds, make of the
// record have. Rows of other tools stay. A row goes down or away with no
// flag; it goes up only as how lets it, and where one may not, Next is have.
func CountReport(have, found []model.BaselineRow, tool string, how Recording) Counted {
	recorded, rules, files := recordedOf(have, tool)
	moved := goneCounts(recorded, found)
	out := Counted{Next: []model.BaselineRow{}}
	for _, row := range have {
		if row.Tool != tool {
			out.Next = append(out.Next, row)
		}
	}
	for _, row := range slices.SortedFunc(slices.Values(found), byBaselineKey) {
		was := recorded[keyOf(row)]
		delete(recorded, keyOf(row))
		out.Next = append(out.Next, row)
		if row.Count <= was {
			out.Fewer += was - row.Count
			continue
		}
		g := Growth{Rule: row.Rule, Path: row.Path, Was: was, Now: row.Count}
		switch {
		case how.First || was == 0 && how.NewRules && !rules[row.Rule]:
			out.Added = append(out.Added, g)
		case was == 0 && how.Moved && !files[row.Path] && row.Count <= moved[row.Rule]:
			moved[row.Rule] -= row.Count
			out.Added = append(out.Added, g)
		default:
			out.Grown = append(out.Grown, g)
		}
	}
	for _, n := range recorded {
		out.Fewer += n
	}
	slices.SortFunc(out.Next, byBaselineKey)
	if len(out.Grown) > 0 {
		out.Next = have
	}
	return out
}

// OfBugs is whether r is a rule of the subject bugs, whose old findings are
// shown first and apart.
func OfBugs(r model.Rule) bool {
	_, ok := bearsOn(r, "", "bugs")
	return ok
}

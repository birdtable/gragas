package proof

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// ErrToolTwice is what Jobs answers when one version of one tool is given
// twice: two jobs of one version would make two cells of one key, and the
// grid holds one.
var ErrToolTwice = errors.New("a tool version is given twice")

// Tool is one version of a tool a run proves, as the caller found it: what
// reads its output, the config set its plugin makes from the book, and the
// path in that set the tool is told to read, or "" for a run that names none.
type Tool struct {
	Name, Version, Adapter string
	Config                 []model.File
	ConfigPath             string
}

// Jobs is the work of proving the rules on the tools: one job for each tool
// version that a binding of the rules names, holding a case for every binding
// of that tool, with the pair the binding names from pairs, or the zero Pair
// for a binding that names none. A binding Run would place whose pair pairs
// does not hold (one that did not load, or a pair path with no pair number,
// which Place would lay out as two empty files) is in no job, and nor is a binding of
// a tool not in tools: it has no cell and reads as not run, and the load's
// finding names the missing pair. Handed on, it would stop the whole run at
// Place, which refuses a pair of another number. A review, or a binding with
// no pair path, places nothing and keeps its case with the zero Pair. A tool
// no binding names makes no job, and a binding that gragas computes is in none: no pair of it is run.
//
// The order is the tree's and never the order things were found or given in:
// jobs by the tool's name and then its version, and the cases of a job by the
// rule's id and then the binding's place in its rule. The placed cases of a
// job stand in each other's Inputs in that order, so two reads of one tree
// must give one order, or a second plan would see every cell stale.
//
// Jobs is pure: it reads only its arguments.
func Jobs(say Say, rules []model.Rule, pairs []Pair, tools []Tool) ([]Job, error) {
	type key struct {
		rule model.RuleID
		n    int
	}
	byNumber := make(map[key]Pair, len(pairs))
	for _, p := range pairs {
		byNumber[key{p.Rule, p.Number}] = p
	}
	ordered := slices.Clone(rules)
	slices.SortStableFunc(ordered, func(a, b model.Rule) int { return cmp.Compare(a.ID, b.ID) })
	casesOf := map[string][]Case{}
	for _, r := range ordered {
		for _, b := range r.Bindings {
			if computed(b) {
				continue
			}
			c := Case{Rule: r.ID, Binding: b}
			if p, ok := byNumber[key{r.ID, b.Pair}]; ok {
				c.Pair = p
			} else if Places(c) {
				continue
			}
			casesOf[b.Tool] = append(casesOf[b.Tool], c)
		}
	}
	given := slices.Clone(tools)
	slices.SortStableFunc(given, func(a, b Tool) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
	})
	var jobs []Job
	for i, t := range given {
		if i > 0 && given[i-1].Name == t.Name && given[i-1].Version == t.Version {
			return nil, fmt.Errorf("%w: %s %s", ErrToolTwice, clip(say, t.Name), clip(say, t.Version))
		}
		cases := casesOf[t.Name]
		if len(cases) == 0 {
			continue
		}
		jobs = append(jobs, Job{Tool: t.Name, Version: t.Version, Adapter: t.Adapter,
			Config: slices.Clone(t.Config), ConfigPath: t.ConfigPath, Cases: slices.Clone(cases)})
	}
	return jobs, nil
}

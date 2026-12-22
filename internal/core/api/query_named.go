package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/asking"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// allParam is the value of the shipped rules-for-files that asks for the
// proposed rules too. Asked by name without it, the answer is the rules in
// force.
const allParam = "all"

// namedQuery is q with the SELECT of the saved query it names in place of the
// name, and that name; a q that holds a SELECT is as it was, with no name. book
// is the rulebook's table files. A name no query has, and a value the query
// reads that was not given, are a *model.QueryUsage, so nothing is read for either.
func namedQuery(assets port.Assets, book []model.StoreFile, q model.QueryAsk) (model.QueryAsk, string, error) {
	name := q.SQL
	if !asking.IsName(name) {
		return q, "", nil
	}
	set, _, err := SavedQueries(assets, book)
	if err != nil {
		return q, "", err
	}
	i := slices.IndexFunc(set, func(s asking.Query) bool { return s.Name == name })
	if i < 0 {
		msg := fmt.Sprintf("no saved query is named %q", name)
		end := "."
		if n := asking.Nearest(set, name); n != "" {
			msg, end = fmt.Sprintf("%s; did you mean %q", msg, n), "?"
		}
		return q, "", &model.QueryUsage{Msg: msg + end + " The saved queries are " + asking.Names(set)}
	}
	for _, want := range asking.Params(set[i].SQL) {
		if want == model.QueryFiles {
			if q.Files == nil {
				return q, "", &model.QueryUsage{Msg: fmt.Sprintf("the saved query %s needs paths: give each as --file", name)}
			}
		} else if !slices.ContainsFunc(q.Params, func(p model.QueryParam) bool { return p.Name == want }) {
			if name == asking.RulesForFiles && want == allParam {
				q.Params = append(slices.Clip(q.Params), model.QueryParam{Name: allParam, Value: "false"})
				continue
			}
			return q, "", &model.QueryUsage{Msg: fmt.Sprintf("the saved query %s needs --param %s=", name, want)}
		}
	}
	q.SQL = set[i].SQL
	return q, name, nil
}

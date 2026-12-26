package porttest

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// standinSilencer is the word a comment in a source file switches rules off
// with: the keys after it, and with none every rule.
const standinSilencer = "standin-disable"

// standinRulesByKey is the rules of the entries of in's packages, by key.
func standinRulesByKey(in plugin.ReportRequest) map[string][]string {
	rules := map[string][]string{}
	for _, p := range in.Packages {
		for _, e := range p.Entries {
			for _, rule := range e.Rules {
				if !slices.Contains(rules[e.Key], rule) {
					rules[e.Key] = append(rules[e.Key], rule)
				}
			}
		}
	}
	return rules
}

// standinReport counts the findings of a report, lines of
// "path:line:key:message", by rule and file. A key no entry of any package has
// is unknown.
func standinReport(in plugin.ReportRequest) (plugin.ReportResponse, error) {
	var none plugin.ReportResponse
	text, ok := textOf(&in.Report.Data)
	if !ok {
		return none, standinError(plugin.CodeUnreadable, "/report/data", "the report is not text")
	}
	rules := standinRulesByKey(in)
	type at struct{ rule, path string }
	counted := map[at]int{}
	unknown := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f, err := findingOf(line, "/report/data")
		if err != nil {
			return none, err
		}
		if len(rules[f.Key]) == 0 {
			unknown[f.Key] = true
		}
		for _, rule := range rules[f.Key] {
			counted[at{rule, *f.Path}]++
		}
	}
	out := plugin.ReportResponse{Counts: []plugin.RuleCount{}, Unknown: slices.AppendSeq([]string{}, maps.Keys(unknown))}
	slices.Sort(out.Unknown)
	for k, n := range counted {
		out.Counts = append(out.Counts, plugin.RuleCount{Rule: k.rule, Path: k.path, Count: n})
	}
	slices.SortFunc(out.Counts, func(x, y plugin.RuleCount) int {
		return cmp.Or(strings.Compare(x.Rule, y.Rule), strings.Compare(x.Path, y.Path))
	})
	return out, nil
}

// standinComments answers each line of the files that holds the silencer, in
// the order of the files and then of their lines. It knows no rule of a key
// here, so a comment names keys only.
func standinComments(in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	out := []plugin.Comment{}
	for i, f := range in.Files {
		text, ok := textOf(&f.Data)
		if !ok {
			return plugin.CommentsResponse{}, standinError(plugin.CodeUnreadable, "/files/"+strconv.Itoa(i)+"/data", "the file is not text")
		}
		n := 0
		for line := range strings.SplitSeq(text, "\n") {
			n++
			_, after, found := strings.Cut(line, standinSilencer)
			if !found {
				continue
			}
			out = append(out, plugin.Comment{
				Path: f.Path, Line: n, EndLine: n,
				Keys: append([]string{}, strings.Fields(after)...), Rules: []string{},
				Text: strings.TrimSpace(line),
			})
		}
	}
	slices.SortStableFunc(out, func(x, y plugin.Comment) int { return strings.Compare(x.Path, y.Path) })
	return plugin.CommentsResponse{Comments: out}, nil
}

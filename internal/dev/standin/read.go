package main

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The two calls that read what a project holds: report, the answers of a run of
// the tool, and comments, the lines in the code that switch a rule off.

// silencer is the word a comment in a source file switches rules off with: the
// keys after it, and with none every rule.
const silencer = "standin-disable"

// rulesByKey is the rules of the entries of packages, by key.
func rulesByKey(packages list) map[string][]string {
	rules := map[string][]string{}
	for _, p := range packages {
		for _, e := range get[list](get[obj](p)["entries"]) {
			o := get[obj](e)
			key := get[string](o["key"])
			for _, r := range get[list](o["rules"]) {
				if rule := get[string](r); !slices.Contains(rules[key], rule) {
					rules[key] = append(rules[key], rule)
				}
			}
		}
	}
	return rules
}

// report counts the findings of a report, lines of "path:line:key:message", by
// rule and file. A key no entry of any package has is unknown.
func report(b obj) []byte {
	body, isText := text(get[obj](b["report"])["data"])
	if !isText {
		return failure(plugin.CodeUnreadable, "/report/data", "%s", "the report is not text")
	}
	rules := rulesByKey(get[list](b["packages"]))
	type at struct{ rule, path string }
	counted := map[at]int{}
	unknown := map[string]bool{}
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f, refused := findingOf(line, "/report/data")
		if refused != nil {
			return refused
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
	return doc(wire.Canonical(out.ToCanon()))
}

// comments answers each line of the files that holds the silencer, in the order
// of the files and then of their lines. The standin knows no rule of a key here,
// so a comment names keys only.
func comments(b obj) []byte {
	out := []plugin.Comment{}
	for i, f := range get[list](b["files"]) {
		o := get[obj](f)
		body, isText := text(o["data"])
		if !isText {
			return failure(plugin.CodeUnreadable, "/files/"+strconv.Itoa(i)+"/data", "%s", "the file is not text")
		}
		n := 0
		for line := range strings.SplitSeq(body, "\n") {
			n++
			_, after, found := strings.Cut(line, silencer)
			if !found {
				continue
			}
			out = append(out, plugin.Comment{
				Path: get[string](o["path"]), Line: n, EndLine: n,
				Keys: append([]string{}, strings.Fields(after)...), Rules: []string{},
				Text: strings.TrimSpace(line),
			})
		}
	}
	slices.SortStableFunc(out, func(x, y plugin.Comment) int { return strings.Compare(x.Path, y.Path) })
	return doc(wire.Canonical(plugin.CommentsResponse{Comments: out}.ToCanon()))
}

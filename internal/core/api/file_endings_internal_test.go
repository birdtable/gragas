package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEndingReadOnlyWhereNamedIsNamed: an entry with no files of its own
// covers the files of an ending its tool reads only where named, where a rule
// of the entry names it and there are such files, and no other entry changes.
// Risk: a rule that names .astro is held in no .astro file, with nothing said,
// or a project with none gets another config.
func TestAnEndingReadOnlyWhereNamedIsNamed(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "web.astro.1", Files: []string{"**/*.ts", "**/*.astro"}},
		{ID: "web.script.1", Files: []string{"**/*.ts"}},
		{ID: "web.scoped.1", Files: []string{"**/*.astro"}, Scope: &model.RuleScope{Paths: []string{"app/**"}}},
	}
	entry := func(key string, rule model.RuleID) link.Entry {
		return link.Entry{Binding: model.Binding{Tool: "standin", Target: "source", Key: key, Severity: "error"}, Rules: []model.RuleID{rule}}
	}
	entries := []link.Entry{entry("a", "web.astro.1"), entry("b", "web.script.1"), entry("c", "web.scoped.1")}
	m := plugin.Tool{ToolVersions: ">=1.0.0 <2.0.0", Build: &plugin.ManifestBuild{},
		FileEndings: &plugin.FileEndings{ByDefault: []string{".ts"}, WhereNamed: []string{".astro"}}}
	req, _, err := releaseBuild(model.Book{Rules: rules}, "standin", m, nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	files := func(packages []plugin.BuildPackage) map[string][]string {
		out := map[string][]string{}
		for _, e := range packages[0].Entries {
			out[e.Key] = e.Files
		}
		return out
	}
	scoped, named := []string{"app/**"}, []string{"**", "**/*.astro"}
	none := m
	none.FileEndings = nil
	unnamed, _, err := releaseBuild(model.Book{Rules: rules}, "standin", none, nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	plain := unnamed.Packages
	for name, c := range map[string]struct {
		got  []plugin.BuildPackage
		want []string
	}{
		"a release":            {req.Packages, named},
		"a project with one":   {namedEndings(m, rules, func(string) bool { return true }, plain), named},
		"a project with none":  {namedEndings(m, rules, func(string) bool { return false }, plain), nil},
		"nothing asked":        {namedEndings(m, rules, nil, plain), nil},
		"a plugin with no say": {namedEndings(plugin.Tool{}, rules, func(string) bool { return true }, plain), nil},
	} {
		got := files(c.got)
		if !slices.Equal(got["a"], c.want) || len(got["b"]) != 0 || !slices.Equal(got["c"], scoped) {
			t.Errorf("%s: the entries cover %q, want a %q, b all, c %q", name, got, c.want, scoped)
		}
	}
	if got := files(plain); len(got["a"]) != 0 {
		t.Errorf("the packages given were changed: %q", got)
	}
}

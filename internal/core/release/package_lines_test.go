package release_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// npmLine is a tool's install words: npm's line to save packages for
// development, with words behind it.
func npmLine(tool, words string) release.ToolWords {
	return release.ToolWords{Tool: tool, Words: strings.Fields("npm install --save-dev --save-exact " + words)}
}

// planSaid is a plan in one text: a line for each package and each tool left
// out, in the plan's order.
func planSaid(p release.PackagePlan) string {
	var out []string
	for _, l := range p.Lines {
		line := fmt.Sprintf("%s %s@%s for %s", l.State, l.Name, l.Version, strings.Join(l.Tools, "+"))
		if l.Has != "" {
			line += ", has " + l.Has
		}
		if l.Under != "" {
			line += ", under " + l.Under
		}
		out = append(out, line)
	}
	for _, r := range p.Refused {
		out = append(out, "refused "+r.Tool+": "+r.Why)
	}
	if p.GoneUnread {
		out = append(out, "gone unread")
	}
	return strings.Join(out, "\n")
}

// TestAPlanTakesAnInstallLineWholeOrNotAtAll reads one tool's words.
//
// Risk: a word that names an address, a range or a flag reaches a project's package.json, or a part of a line is taken
// for the whole.
func TestAPlanTakesAnInstallLineWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	const form = "which is no package at one exact version and no flag gragas knows"
	for name, c := range map[string]struct{ words, want string }{
		"one package":           {"npm install --save-dev alpha@1.0.0", "added alpha@1.0.0 for lint"},
		"the short flags":       {"npm install -D -E @zorb/quux@1.2.3-rc.1", "added @zorb/quux@1.2.3-rc.1 for lint"},
		"npm's peer waiver":     {"npm install --save-dev --legacy-peer-deps alpha@1.0.0", "added alpha@1.0.0 for lint"},
		"no words":              {"", ""},
		"another installer":     {"go install example.com/lint@v1.0.0", "refused lint: its line does not begin with npm install\ngone unread"},
		"npm's short word":      {"npm i --save-dev alpha@1.0.0", "refused lint: its line does not begin with npm install\ngone unread"},
		"npm alone":             {"npm", "refused lint: its line does not begin with npm install\ngone unread"},
		"not for development":   {"npm install alpha@1.0.0", "refused lint: its line does not save the packages for development\ngone unread"},
		"no package":            {"npm install --save-dev", "refused lint: its line names no package\ngone unread"},
		"another flag":          {"npm install --save-dev alpha@1.0.0 --force", `refused lint: its line holds "--force", ` + form + "\ngone unread"},
		"a flag with a value":   {"npm install --save-dev --registry=https://example.com alpha@1.0.0", `refused lint: its line holds "--registry=https://example.com", ` + form + "\ngone unread"},
		"a range":               {"npm install --save-dev alpha@1.0.0 beta@^2.0.0", `refused lint: its line holds "beta@^2.0.0", ` + form + "\ngone unread"},
		"a tag":                 {"npm install --save-dev alpha@latest", `refused lint: its line holds "alpha@latest", ` + form + "\ngone unread"},
		"no version":            {"npm install --save-dev alpha", `refused lint: its line holds "alpha", ` + form + "\ngone unread"},
		"a scope alone":         {"npm install --save-dev @zorb/quux", `refused lint: its line holds "@zorb/quux", ` + form + "\ngone unread"},
		"another name":          {"npm install --save-dev alpha@npm:beta@1.0.0", `refused lint: its line holds "alpha@npm:beta@1.0.0", ` + form + "\ngone unread"},
		"a name in capitals":    {"npm install --save-dev Alpha@1.0.0", `refused lint: its line holds "Alpha@1.0.0", ` + form + "\ngone unread"},
		"one package, two ways": {"npm install --save-dev alpha@1.0.0 alpha@1.0.1", "refused lint: its line names alpha twice\ngone unread"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := release.PlanPackages([]byte("{}"), []release.ToolWords{{Tool: "lint", Words: strings.Fields(c.words)}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if said := planSaid(got); said != c.want {
				t.Errorf("the plan says\n%s\nwant\n%s", said, c.want)
			}
		})
	}
}

// TestAPlanSaysHowEachPackageStands reads one package in a package.json.
//
// Risk: a value the project chose is changed without a word, or a package is added a second time beside the place it has.
func TestAPlanSaysHowEachPackageStands(t *testing.T) {
	t.Parallel()
	dev := func(value string) string { return `{"devDependencies":{"@zorb/quux":"` + value + `"}}` }
	kept := func(value string) string { return "kept @zorb/quux@1.2.3 for lint, has " + value }
	differs := func(value string) string { return "differs @zorb/quux@1.2.3 for lint, has " + value }
	under := func(key string) string { return "elsewhere @zorb/quux@1.2.3 for lint, under " + key }
	const added = "added @zorb/quux@1.2.3 for lint"
	for name, c := range map[string]struct{ file, want string }{
		"not there":                 {`{}`, added},
		"the same":                  {dev("1.2.3"), "same @zorb/quux@1.2.3 for lint, has 1.2.3"},
		"another version":           {dev("1.2.4"), differs("1.2.4")},
		"a range that holds it":     {dev("^1.2.3"), differs("^1.2.3")},
		"a range of two":            {dev(">=1.2 <2"), differs(">=1.2 <2")},
		"a span":                    {dev("1.0.0 - 2.x"), differs("1.0.0 - 2.x")},
		"one range or another":      {dev("^1 || ^2"), differs("^1 || ^2")},
		"any version":               {dev("*"), differs("*")},
		"a catalog":                 {dev("catalog:"), kept("catalog:")},
		"a workspace":               {dev("workspace:^"), kept("workspace:^")},
		"a file":                    {dev("file:../quux"), kept("file:../quux")},
		"git":                       {dev("git+https://example.com/quux.git#v1.2.3"), kept("git+https://example.com/quux.git#v1.2.3")},
		"a short address":           {dev("zorb/quux#1.2.3"), kept("zorb/quux#1.2.3")},
		"another package":           {dev("npm:quux@1.2.3"), kept("npm:quux@1.2.3")},
		"a tag":                     {dev("latest"), kept("latest")},
		"a version and a word":      {dev("1.2.3 quux"), kept("1.2.3 quux")},
		"a dependency":              {`{"dependencies":{"@zorb/quux":"1.0.0"}}`, under("dependencies")},
		"a peer":                    {`{"peerDependencies":{"@zorb/quux":"1.0.0"}}`, under("peerDependencies")},
		"an optional one":           {`{"optionalDependencies":{"@zorb/quux":"1.0.0"}}`, under("optionalDependencies")},
		"a peer and here":           {`{"peerDependencies":{"@zorb/quux":"1"},"devDependencies":{"@zorb/quux":"1.0.0"}}`, "elsewhere @zorb/quux@1.2.3 for lint, has 1.0.0, under peerDependencies"},
		"an override":               {`{"overrides":{"@zorb/quux":"1.0.0"}}`, under("overrides")},
		"an override of a version":  {`{"overrides":{"@zorb/quux@^1":"1.0.0"}}`, under("overrides")},
		"an override inside":        {`{"overrides":{"alpha":{"@zorb/quux":"1.0.0"}}}`, under("overrides")},
		"a resolution":              {`{"resolutions":{"alpha/@zorb/quux":"1.0.0"}}`, under("resolutions")},
		"a resolution at any depth": {`{"resolutions":{"**/@zorb/quux":"1.0.0"}}`, under("resolutions")},
		"pnpm's override":           {`{"pnpm":{"overrides":{"alpha@1>@zorb/quux":"1.0.0"}}}`, under("pnpm.overrides")},
		"a longer name":             {`{"overrides":{"@zorb/quux-more":"1.0.0"}}`, added},
		"a name before another's":   {`{"resolutions":{"@zorb/quux/alpha":"1.0.0"}}`, added},
		"a key nobody installs":     {`{"zorb":{"@zorb/quux":"1.0.0"}}`, added},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := release.PlanPackages([]byte(c.file), []release.ToolWords{npmLine("lint", "@zorb/quux@1.2.3")}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if said := planSaid(got); said != c.want {
				t.Errorf("the plan says\n%s\nwant\n%s", said, c.want)
			}
		})
	}
}

// TestAPlanTellsAScopeFromAPackageBeforeAnother holds an override of a scoped package apart from one of its last step.
//
// Risk: the plan leaves out a package for an override that names another one.
func TestAPlanTellsAScopeFromAPackageBeforeAnother(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ key, want string }{
		"in a scope":               {"@zorb/quux", "added"},
		"in a scope, behind one":   {"alpha/@zorb/quux", "added"},
		"behind a package":         {"alpha/quux", "elsewhere"},
		"behind a scoped package":  {"@zorb/alpha/quux", "elsewhere"},
		"behind pnpm's mark":       {"alpha>quux@1", "elsewhere"},
		"the end of a longer name": {"alpha-quux", "added"},
		"twice, the second whole":  {"quuxquux/quux", "elsewhere"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := release.PlanPackages([]byte(`{"resolutions":{"`+c.key+`":"1.0.0"}}`), []release.ToolWords{npmLine("lint", "quux@1.2.3")}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Lines) != 1 || string(got.Lines[0].State) != c.want {
				t.Errorf("the plan says %s, want one line that is %s", planSaid(got), c.want)
			}
		})
	}
}

// TestAPlanOfSeveralToolsAndTwoReleases joins tools on one package and names what the next release no longer asks for.
//
// Risk: one tool is given another tool's version, or a package is called gone while a line that nobody could read may
// name it.
func TestAPlanOfSeveralToolsAndTwoReleases(t *testing.T) {
	t.Parallel()
	const has = `{"devDependencies":{"alpha":"1.0.0","beta":"^2.0.0"}}`
	lines := func(tools ...release.ToolWords) []release.ToolWords { return tools }
	other := release.ToolWords{Tool: "other", Words: []string{"go", "install", "example.com/other@v1.0.0"}}
	const otherSaid = "refused other: its line does not begin with npm install\ngone unread"
	for name, c := range map[string]struct {
		next, held []release.ToolWords
		want       string
	}{
		"one package, one version": {lines(npmLine("lint", "gamma@3.0.0"), npmLine("types", "gamma@3.0.0")), nil, "added gamma@3.0.0 for lint+types"},
		"one package, two versions": {
			lines(npmLine("lint", "gamma@3.0.0 delta@4.0.0"), npmLine("types", "gamma@3.0.1"), npmLine("format", "delta@4.0.0")), nil,
			"added delta@4.0.0 for format\nrefused lint: it asks for gamma at 3.0.0, and types asks for it at 3.0.1\nrefused types: it asks for gamma at 3.0.1, and lint asks for it at 3.0.0",
		},
		"two packages, two versions each": {
			lines(npmLine("lint", "gamma@3.0.0 delta@4.0.0"), npmLine("types", "gamma@3.0.1 delta@4.0.1")), nil,
			"refused lint: it asks for gamma at 3.0.0, and types asks for it at 3.0.1\nrefused types: it asks for gamma at 3.0.1, and lint asks for it at 3.0.0",
		},
		"no longer named":        {lines(npmLine("lint", "alpha@1.0.0")), lines(npmLine("lint", "alpha@1.0.0 beta@2.0.0")), "same alpha@1.0.0 for lint, has 1.0.0\ngone beta@2.0.0 for lint, has ^2.0.0"},
		"named by another tool":  {lines(npmLine("types", "beta@2.1.0")), lines(npmLine("lint", "beta@2.0.0")), "differs beta@2.1.0 for types, has ^2.0.0"},
		"gone for two tools":     {nil, lines(npmLine("lint", "beta@2.0.0"), npmLine("types", "beta@2.0.0")), "gone beta@2.0.0 for lint+types, has ^2.0.0"},
		"gone from the project":  {nil, lines(npmLine("lint", "gamma@3.0.0")), ""},
		"a next line unread":     {lines(other), lines(npmLine("lint", "beta@2.0.0")), otherSaid},
		"a line of the held one": {lines(npmLine("lint", "alpha@1.0.0")), lines(other, npmLine("lint", "beta@2.0.0")), "same alpha@1.0.0 for lint, has 1.0.0\ngone unread"},
		"asked for in two that clash": {
			lines(npmLine("lint", "beta@2.0.0"), npmLine("types", "beta@2.1.0")), lines(npmLine("lint", "beta@2.0.0")),
			"refused lint: it asks for beta at 2.0.0, and types asks for it at 2.1.0\nrefused types: it asks for beta at 2.1.0, and lint asks for it at 2.0.0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := release.PlanPackages([]byte(has), c.next, c.held)
			if err != nil {
				t.Fatal(err)
			}
			if said := planSaid(got); said != c.want {
				t.Errorf("the plan says\n%s\nwant\n%s", said, c.want)
			}
		})
	}
}

// TestAPackageFileThatIsNotPlainIsRefused reads files no plan is made from.
//
// Risk: a plan is made from one of two readings of a file, and the installer takes the other.
func TestAPackageFileThatIsNotPlainIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, want string }{
		"empty":                  {"", "can't be read"},
		"a list":                 {"[]", "holds no object"},
		"a key twice":            {`{"name":"a","name":"b"}`, "can't be read"},
		"a package twice":        {`{"devDependencies":{"a":"1","a":"2"}}`, "can't be read"},
		"two objects":            {"{}{}", "can't be read"},
		"a comment":              {"{} // more", "can't be read"},
		"a byte order mark":      {"\ufeff{}", "can't be read"},
		"packages in a list":     {`{"devDependencies":["a"]}`, "is no object"},
		"packages that are null": {`{"devDependencies":null}`, "is no object"},
		"a package with no text": {`{"devDependencies":{"a":1}}`, `give "a" no text`},
		"too long":               {"{}" + strings.Repeat(" ", 1<<20-1), "more than 1048576 bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := release.PlanPackages([]byte(c.file), []release.ToolWords{npmLine("lint", "alpha@1.0.0")}, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("the plan is %s and the error %v, want one that says %q", planSaid(got), err, c.want)
			}
		})
	}
	if _, err := release.PlanPackages([]byte("{}"+strings.Repeat(" ", 1<<20-2)), nil, nil); err != nil {
		t.Errorf("a file of the most bytes: %v", err)
	}
}

package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckSaysAConfigIsOutOfDateAtTheFirstTrackedFileOfAnEnding: a config
// built while the project tracked no file of an ending its tool reads only
// where named is out of date once the repository tracks one. Risk: check builds
// without the tracked endings, and the first such file is held to no rule with
// nothing said.
func TestCheckSaysAConfigIsOutOfDateAtTheFirstTrackedFileOfAnEnding(t *testing.T) {
	t.Parallel()
	const built, named = "every file\n", "every file\nand .astro\n"
	for name, c := range map[string]struct {
		tracked map[string]string
		stale   bool
	}{
		"no such file":       {nil, false},
		"the first, tracked": {map[string]string{"src/page.astro": "<p></p>\n"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{placedAt: built}
			maps.Copy(files, c.tracked)
			p := placedProject{have: built, files: files,
				bundle: ruleOfAstro(t),
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					p.Facts.FileEndings = &plugin.FileEndings{ByDefault: []string{".ts"}, WhereNamed: []string{".astro"}}
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						for _, pkg := range in.Packages {
							for _, e := range pkg.Entries {
								if slices.Contains(e.Files, "**/*.astro") {
									return builtConf(named), nil
								}
							}
						}
						return builtConf(built), nil
					}
					w.SeedRepo(root, porttest.Repo{Index: files,
						Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
						Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/pin.json": "{}"}}}})
					return p
				},
				wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
					a.OpenHistory = func() (port.History, error) { return ports.History, nil }
				},
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := placedSaid(got)
			if stale := strings.Contains(said, placedAt+" is out of date"); stale != c.stale {
				t.Errorf("check says of the placed files:\n%s\nwant out of date: %v", said, c.stale)
			}
		})
	}
}

// ruleOfAstro gives the stand-in bundle's rule std.errors.1, made a
// rule of the part go, an entry of standin over .ts and .astro files.
func ruleOfAstro(t *testing.T) func(string) string {
	t.Helper()
	return func(book string) string {
		const was = `"id": "std.errors.1"`
		before, after, found := strings.Cut(book, was)
		if !found {
			t.Fatal("the stand-in bundle holds no " + was)
		}
		return before + `"files": ["**/*.ts", "**/*.astro"], "id": "go.errors.1"` + strings.Replace(after, `"bindings": [`,
			`"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"},`, 1)
	}
}

package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const pinTool = "golangci-lint"

// pinProject is a project at release 1.0.0 of a book with two rules: go.errors.1
// binds the key keep, and go.errors.2, a rule of the part web, binds the key
// hooks. change changes the second rule's binding and the book.
type pinProject struct {
	tags    string // the pin's tags after part:go, each with its comma
	members string // members put in the pin, each with its comma
	have    string // the placed file the project has
	change  func(doc *model.Book, second *model.Rule)
}

// check runs gragas check, and answers what it says of the placed files and the
// keys the plugin's build was asked to write.
func (c pinProject) check(t *testing.T) (said string, asked []string) {
	t.Helper()
	doc := releasedBook(t)
	doc.Identity.Name, doc.Identity.Version = "example", "1.0.0"
	doc.Identity.Extends, doc.Exclusions = nil, nil
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
	second := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.2" })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Key, b.Target, b.Rung, b.Value, b.Options = pinTool, "keep", "source", 0, true, nil
	for i := range doc.Rules {
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	doc.Rules[at].Bindings = []model.Binding{b}
	b.Key = "hooks"
	doc.Rules[second].Bindings, doc.Rules[second].Status = []model.Binding{b}, doc.Rules[at].Status
	doc.Rules[second].Scope = &model.RuleScope{Parts: []string{"web"}}
	if c.change != nil {
		c.change(&doc, &doc.Rules[second])
	}

	in := placedProject{
		tool:    pinTool,
		have:    c.have,
		tags:    c.tags,
		members: c.members,
		bundle:  func(string) string { return bookText(t, doc) },
		install: func(world *porttest.World, root model.Root) *porttest.StandinPlugin {
			world.SeedSchemas("v3/history.schema.json")
			// the book declares the place views, which a row of no tables holds
			declareViews(world)
			// check holds a placed file only once git tracks it
			world.SeedRepo(root, porttest.Repo{Index: map[string]string{".gragas/presets/" + pinTool + "/standin.conf": c.have}})
			p := reads(world, root)
			p.Facts.Name, p.Facts.Tool, p.Facts.Programs[0].Found.ID = pinTool, pinTool, pinTool
			p.Facts.MembersAdd = []plugin.MembersAdd{{Key: "hooks", Options: []string{"deny"}}}
			world.PluginsOf().Install(string(root), model.PluginRef{Name: pinTool, Version: "1.0.0"}, p)
			p.OnBuild = func(req plugin.BuildRequest) (plugin.BuildResponse, error) {
				asked = nil
				text := releaseAndOwn(req)
				for _, pkg := range req.Packages {
					for _, e := range pkg.Entries {
						asked = append(asked, e.Key)
						line := e.Key + " on"
						if e.Options != nil {
							options, err := canon.Encode(e.Options, canon.Canonical)
							if err != nil {
								return plugin.BuildResponse{}, err
							}
							line += " " + strings.TrimSpace(string(options))
						}
						text += line + "\n"
					}
				}
				return builtConf(text), nil
			}
			return p
		},
	}
	got, _, err := in.check(t)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(asked)
	return placedSaid(got), asked
}

// TestAProjectWithoutTheWebPartIsAskedForNoRuleOfIt: a server's linter file is
// built with no key of a rule of the web part, so its plugin has nothing to
// name a web linter plugin for; the same rule in a part the pin has is asked.
// Risk: a TypeScript server is given React's rules and installs its plugin.
func TestAProjectWithoutTheWebPartIsAskedForNoRuleOfIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*model.Book, *model.Rule)
		want   []string
	}{
		"a rule of the web part":   {want: []string{"keep"}},
		"a rule of the pin's part": {change: func(_ *model.Book, r *model.Rule) { r.Scope.Parts = []string{"go"} }, want: []string{"hooks", "keep"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, asked := pinProject{change: c.change}.check(t)
			if !slices.Equal(asked, c.want) {
				t.Errorf("the build is asked for %v, want %v", asked, c.want)
			}
		})
	}
}

// TestAChangedPinMakesAPlacedFileOutOfDate: a placed file that is right for the
// pin is out of date once a tag or a place of the pin changes.
// Risk: the pin changes, the linter's file does not, and check is green.
func TestAChangedPinMakesAPlacedFileOutOfDate(t *testing.T) {
	t.Parallel()
	const stale = "placed-file-out-of-date .gragas/presets/" + pinTool + "/standin.conf: "
	places := func(_ *model.Book, second *model.Rule) {
		second.Scope = nil
		second.Bindings[0].Options = map[string]any{"deny": []any{nil}}
		second.Bindings[0].Fills = map[string]any{"/deny/0": "views"}
	}
	const keep = presetKeys + "keep on\n"
	const views = keep + `hooks on {"deny":["a/**"]}` + "\n"
	for name, c := range map[string]struct {
		before, after pinProject
	}{
		"a tag": {
			before: pinProject{have: keep},
			after:  pinProject{have: keep, tags: `,"part:web"`},
		},
		"a place": {
			before: pinProject{have: views, change: places, members: `"places":{"views":["a/**"]},`},
			after:  pinProject{have: views, change: places, members: `"places":{"views":["b/**"]},`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if said, asked := c.before.check(t); said != "" {
				t.Fatalf("before the change check says of the placed files (asked %v):\n%s", asked, said)
			}
			said, asked := c.after.check(t)
			if strings.Contains(said, "\n") || !strings.HasPrefix(said, stale) {
				t.Errorf("after the change check says (asked %v):\n%s\nwant the one out of date line", asked, said)
			}
		})
	}
}

package root

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// filled has document read into at, a member whose type this layer does not name.
func filled(t *testing.T, at any, document string) {
	t.Helper()
	if err := json.Unmarshal([]byte(document), at); err != nil {
		t.Fatal(err)
	}
}

// stepping has seed answer program with the result document holds.
func stepping[R any](t *testing.T, seed func(string, R), program, document string) {
	t.Helper()
	var out R
	filled(t, &out, document)
	seed(program, out)
}

// proving is gragas prove with args in a rulebook whose one rule binds lint-a,
// which this machine runs, and zorbquux, which no plugin here does.
func proving(t *testing.T, args ...string) *typedRun {
	t.Helper()
	return provingRules(t, strings.NewReplacer(), args...)
}

// provingRules is proving with edit laid on the text of the rule file.
func provingRules(t *testing.T, edit *strings.Replacer, args ...string) *typedRun {
	t.Helper()
	binding := func(tool string) string {
		return "      - tool: " + tool + "\n        target: source\n        key: wrap-errors\n        value: true\n        severity: error\n        pair: 1\n        pair_path: errors.go\n"
	}
	j := newJournal(t, nil, append([]string{"prove"}, args...)...)
	w := j.sc.out
	root := w.Seed("/repo", map[string]string{
		"rulebook.yaml": "format: 3\nname: example\nversion: 1.0.0\nkind: base\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\nowners: [team-a]\n" +
			"governance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n" +
			"tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n    - {name: zorbquux, version: 2.5.0}\n  min_engine: 0.1.0\n",
		"structure.yaml": "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
		"sources.yaml":   "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n",
		"language/go/rules/errors.yaml": edit.Replace("format: 3\npart: go\nconcern: errors\nrules:\n  - id: go.errors.1\n    statement: Wrap an error.\n    strength: must\n    status: active\n    origin: authored\n" +
			"    sources:\n      - ref: effective-go\n        backs: rule\n    pairs:\n      - number: 1\n        target: source\n    bindings:\n" + binding("lint-a") + binding("zorbquux")),
		"pairs/go.errors.1/1/good.go": "package x\n",
		"pairs/go.errors.1/1/bad.go":  "package x // bad\n",
	})
	j.root = root
	assets := map[string]string{}
	for name, body := range below(t, "../../host/assets/contract/schema/v2") {
		assets[path.Join("contract/schema/v2", name)] = body
	}
	w.SeedAssets(assets)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json", "v2/document-grid.schema.json")
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a.person@host.example"}})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Version, p.Facts.ToolVersions, p.Facts.Extends, p.Facts.CodeConfigs = "lint-a", "1.0.0", ">=2.0.0 <3.0.0", true, []string{}
	filled(t, &p.Facts.Preset, `{"path":"standin.conf","mark":true}`)
	filled(t, &p.Facts.Programs, `[{"found":{"id":"lint-a","versions":">=2.0.0 <3.0.0","version_argv":["--version"]}}]`)
	p.OnPlan = answering(t, p.OnPlan, `{"final":true,"steps":[{"run":{"program":"lint-a","argv":["errors.go"]}}]}`)
	ref := model.PluginRef{Name: "standin-lint-a", Version: "1.0.0"}
	w.PluginsOf().Install(string(root), ref, p)
	w.SeedBundles(string(root), map[model.PluginRef]model.PluginBundle{ref: {Locked: "sha256:" + model.Digest(strings.Repeat("b1", 32))}})
	w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "2.5.0"})
	stepping(t, w.SeedStep, "lint-a", `{"kind":"run","exit":0,"cut":false,"files":[],"stdout":{"text":""},"stderr":{"text":""}}`)
	r := typedAs(j, "", root)
	return r
}

// TestAProveHidesAListedToolThatWasNotRun: prove run to its end where one tool
// it binds is served and one is not says of the one that was not run, on the
// screen and in the document, by the name the list lets be said, for a dry run
// and for one that writes the grid. With another word listed the name is said.
//
// Risk: the name of a private tool read from the note of what was left out.
func TestAProveHidesAListedToolThatWasNotRun(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	for _, mode := range modes() {
		for list, hidden := range map[string]bool{name + "\n": true, "elsewhere\n": false} {
			t.Run(strings.Join(append(slices.Clone(mode), list), " "), func(t *testing.T) {
				t.Parallel()
				r := proving(t, mode...)
				code, said := saidIn(t, r, list)
				want := exit.Declined
				if slices.Contains(mode, "--apply") {
					want = codeOf(model.Findings)
				}
				if code != want || strings.Contains(said, name) == hidden || hidden && !strings.Contains(said, "<name>") || !strings.Contains(said, "lint-a") {
					t.Errorf("exit %d, want %d, the name hidden: %v:\n%s", code, want, hidden, said)
				}
				if _, wrote := r.sc.out.File(r.root, "proof/grid.json"); wrote != slices.Contains(mode, "--apply") {
					t.Errorf("the grid written: %v, under %v", wrote, mode)
				}
			})
		}
	}
}

// noSandbox is a sandbox that prepares no folder with a fixture and says why.
type noSandbox struct {
	port.Sandbox
	why string
}

func (n noSandbox) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	if len(p.Fixtures) == 0 {
		return n.Sandbox.Prepare(ctx, p)
	}
	return model.Scratch{}, fmt.Errorf("%s: %w", n.why, port.ErrUnavailable)
}

// TestAProveSaysWhyThereIsNoSandboxAndNoLogin: a prove whose cases find no
// sandbox says the sandbox's own line, with a names list and with none: a login
// in it is hidden, and a line with none is said as it is.
//
// Risk: a password in what a system answered stays in a build's log.
func TestAProveSaysWhyThereIsNoSandboxAndNoLogin(t *testing.T) {
	t.Parallel()
	const plain = "the start check of the sandbox answered 1"
	for _, list := range []string{"", "zorbquux\n"} {
		for name, why := range map[string]string{"a login": loginSaid, "none": plain} {
			t.Run(fmt.Sprintf("%s, list %t", name, list != ""), func(t *testing.T) {
				t.Parallel()
				r := proving(t, "--apply", "--level", "sandboxed")
				r.p.World.Sandbox = noSandbox{Sandbox: r.p.World.Sandbox, why: why}
				var code int
				var said string
				if list == "" {
					code = r.run()
					said = r.told() + sayOf(r.journalProcess) + r.out.String()
				} else {
					code, said = saidIn(t, r, list)
				}
				if _, wrote := r.sc.out.File(r.root, "proof/grid.json"); code != codeOf(model.Findings) || !wrote {
					t.Fatalf("exit %d, the grid written: %v, want findings and a grid:\n%s", code, wrote, said)
				}
				if why == plain && !strings.Contains(said, plain) {
					t.Errorf("the line is not said as it is:\n%s", said)
				}
				if why == loginSaid && (strings.Contains(said, "zq12pw") || strings.Contains(said, "someone") || !strings.Contains(said, "it may hold a login")) {
					t.Errorf("a login is said, or nothing in its place:\n%s", said)
				}
			})
		}
	}
}

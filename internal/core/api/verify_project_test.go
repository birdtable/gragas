package coreapi_test

import (
	"path"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestVerifyProjectCountsNothingUnrunAsHoldingAndWritesNothing: a verify of a
// project whose tool cannot load says why, answers no rule as holding and
// leaves every file of the project as it was. Risk: a rule nothing judged reads
// as held. Planted failure: verifyOne starts from "holds" and drops why.
func TestVerifyProjectCountsNothingUnrunAsHoldingAndWritesNothing(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	p := e.Ports()
	p.Medium = countedMedium{p.Medium, &e.fetched}
	const pin = ".gragas/pin.json"
	if _, err := coreapi.FetchAt(t.Context(), p, string(e.root), pin, coreapi.FetchAsk{}); err != nil {
		t.Fatalf("fetch the release: %v", err)
	}
	got, err := coreapi.VerifyProject(t.Context(), p, path.Join(string(e.root)), pin, e.ask)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(got.Rules) == 0 || got.Word() != model.NotReady {
		t.Fatalf("verify = %+v ending %q, want rules and not ready", got, got.Word())
	}
	for _, r := range got.Rules {
		if r.Answer != model.VerifyNotChecked || r.Why == "" {
			t.Errorf("%s = %q, why %q; want not checked with why", r.Rule, r.Answer, r.Why)
		}
	}
	for _, tool := range got.Tools {
		if tool.Tool == "review" {
			t.Errorf("tools = %+v, want no tool for what a reader judges", got.Tools)
		}
		if tool.Why == "" {
			t.Errorf("%s = %+v, want why it is not ready", tool.Tool, tool)
		}
	}
	for f, want := range e.files {
		if data, ok := e.File(e.root, f); !ok || data != want {
			t.Errorf("%s = %q, %v after verify; want it as it was", f, data, ok)
		}
	}
}

// TestVerifyProjectSaysAToolItCannotPrepareIsNotReady: a tool whose folder of
// dependencies is not there, and one whose plugin names no config file, are not
// ready with the reason, their rule is not checked, and verify still answers.
// Risk: one plugin ends the whole answer, or a tool is run without what it
// loads. Planted failure: the reason of a config that cannot be told ends the
// run, or verifyLink passes a folder that is not there.
func TestVerifyProjectSaysAToolItCannotPrepareIsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		why   string
	}{
		"no dependencies": {why: "the folder it loads from, node_modules, is not there: install the project's dependencies"},
		"no config named": {files: map[string]string{"node_modules/own/package.json": "{}\n"}, why: "the plugin of lint-b names no config file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := explainWorldOfBook(t, func(b *model.Book) {
				bound := b.Rules[0].Bindings[0]
				bound.Tool = "lint-b"
				b.Rules[0].Bindings = []model.Binding{bound}
				b.Rules = b.Rules[:1]
			}, func(map[string]string) {}, skipping(t), c.files) // the rule's part is taken
			e.Instant(time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC))
			pl := servedBy(e.World, e.root, "b-lint", "1.0.0", "lint-b")
			from := "node_modules"
			pl.Facts.ResolveFrom = &from
			pl.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-b", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			e.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
			e.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun})
			e.ask.Plugins.Plugins = e.Ports().Plugins
			const pin = ".gragas/pin.json"
			p := e.Ports()
			if _, err := coreapi.FetchAt(t.Context(), p, string(e.root), pin, coreapi.FetchAsk{}); err != nil {
				t.Fatalf("fetch the release: %v", err)
			}
			got, err := coreapi.VerifyProject(t.Context(), p, string(e.root), pin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Tools) != 1 || got.Tools[0].Why != c.why {
				t.Errorf("tools = %+v, want lint-b not ready: %s", got.Tools, c.why)
			}
			if len(got.Rules) != 1 || got.Rules[0].Answer != model.VerifyNotChecked || got.Word() != model.NotReady {
				t.Errorf("rules = %+v, word %s; want one not checked, not ready", got.Rules, got.Word())
			}
		})
	}
}

// TestVerifyProjectNamesThePackageThatReadsItsOwnConfig: of two packages, the
// one with its own config is named, and the one that reads the root's is not.
//
// Risk: verify judges the root's config and says it of every package. Planted
// failure: no package is compared.
func TestVerifyProjectNamesThePackageThatReadsItsOwnConfig(t *testing.T) {
	t.Parallel()
	e := monorepoWorld(t)
	got, err := coreapi.VerifyApart(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
	if err != nil || len(got) != 1 || got["golangci-lint"] != "packages/app" {
		t.Errorf("apart = %v, %v; want golangci-lint: packages/app alone", got, err)
	}
}

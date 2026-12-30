package coreapi

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARuleNothingInTheProjectCanCheckIsNamedAndCountedAndEndsNothing: a tool
// with no reader and no plugin in the release ends no run, and its row holds
// its rules and which are a must. A plugin the release holds or one installed,
// a reader, a binding at rung 0 and a release that is not known each keep the
// row that ends the run not ready.
// Planted failures: the tool ends the run whatever the release holds, or a
// locked tool is counted and passed over.
func TestARuleNothingInTheProjectCanCheckIsNamedAndCountedAndEndsNothing(t *testing.T) {
	t.Parallel()
	bs := []audit.Binding{{Rule: "go.errors.1", Tool: "vale", Key: "k"}}
	finding := model.GateFinding{Kind: model.GateToolConfig}
	others := map[string]bool{"other": true}
	for _, c := range []struct {
		name     string
		rung     model.Rung
		locked   map[string]bool
		bound    map[string]plugin.Tool
		sources  []audit.Source
		findings []model.GateFinding
		want     model.Word
	}{
		{name: "locked and not installed or not approved", rung: 1, locked: map[string]bool{"vale": true}, want: model.NotReady},
		{name: "not locked, all else clean", rung: 1, locked: others, want: model.Done},
		{name: "not locked beside a finding", rung: 1, locked: others, findings: []model.GateFinding{finding}, want: model.Findings},
		{name: "installed", rung: 1, locked: others, bound: map[string]plugin.Tool{"vale": {}}, want: model.NotReady},
		{name: "a reader is held", rung: 1, locked: others, sources: []audit.Source{{Tool: "vale", Kind: "entries"}}, want: model.NotReady},
		{name: "at rung 0", locked: others, want: model.NotReady},
		{name: "the release is not known", rung: 1, want: model.NotReady},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Strength: model.Must, Bindings: []model.Binding{{Tool: "vale", Key: "k", Rung: c.rung}}}}}
			rows := []model.NotChecked{{Tool: "vale", Bindings: 1, Msg: "vale: not read"}}
			p := model.ProjectCheck{Findings: c.findings, NotChecked: leftTools(book, bs, c.sources, c.locked, c.bound, rows)}
			if p.Word() != c.want {
				t.Errorf("the run ends %s, want %s: %+v", p.Word(), c.want, p.NotChecked)
			}
			counted := 0
			if c.name == "not locked, all else clean" || c.name == "not locked beside a finding" {
				counted = 1
				if left := p.NotChecked[0].Left; left == nil || !slices.Equal(left.Rules, []model.RuleID{"go.errors.1"}) {
					t.Errorf("the row does not name the rule: %+v", p.NotChecked[0])
				}
			}
			if rules, must := p.Left(false); rules != counted || must != counted {
				t.Errorf("Left() = %d, %d, want %d of each", rules, must, counted)
			}
		})
	}
}

// TestTheLockedToolsAreTheReleasesOwn: the tools with a plugin are the plugin
// folders of the release's list, and with no release or no plugin in it the
// answer is not known. A harness's plugin is of no tool: alone it leaves the
// answer not known, and beside a tool's it adds nothing.
// Planted failure: a harness's folder counts as a tool's, so a release that
// ships one and no tool's plugin lets a check with an unread tool end done.
func TestTheLockedToolsAreTheReleasesOwn(t *testing.T) {
	t.Parallel()
	of := func(paths ...string) *pinnedRelease {
		got := &pinnedRelease{}
		for _, p := range paths {
			got.held.List.Files = append(got.held.List.Files, release.Entry{Path: p})
		}
		return got
	}
	if got := lockedTools(nil, nil); got != nil {
		t.Errorf("no release locks %v, want not known", got)
	}
	if got := lockedTools(nil, of("rulebook.json")); got != nil {
		t.Errorf("a release with no plugin locks %v, want not known", got)
	}
	got := lockedTools(nil, of("plugins/vale/1.0.0/plugin.json", "presets/eslint/x.json"))
	if len(got) != 1 || !got["vale"] {
		t.Errorf("lockedTools = %v, want vale alone", got)
	}

	const manifest = "plugins/fixture/1.0.0/plugin.json"
	files := map[string]string{manifest: `{"contract": 4, "needs": [], "kind": "harness", "name": "fixture", "version": "1.0.0", ` +
		`"harness": {"folder": ".harness/rules", "index": "INDEX.md", "file_pattern": {"field": "paths", "form": "list"}, ` +
		`"hook": {"file": ".harness/settings.json", "event": "BeforeEdit", "matcher": "Edit|Write", "argv": ["gragas", "query", "{query}", "--file-at", "tool_input.file_path", "--hook"]}}, ` +
		`"wasm": "` + digest.Prefixed([]byte("m")) + "\"}\n"}
	w := porttest.NewWorld(t)
	shipped := of()
	shipped.held.Root = w.Seed("released", files)
	shipped.held.List.Files = []release.Entry{{Path: manifest, Digest: digest.Hex([]byte(files[manifest]))}}
	if m, err := releasedTool(w.Ports().Tree, shipped.held, "fixture", "1.0.0"); m != nil || err != nil {
		t.Fatalf("the harness's manifest reads as %v, %v; want no tool and no error", m, err)
	}
	if got := lockedTools(w.Ports().Tree, shipped); got != nil {
		t.Errorf("a release with a harness's plugin alone locks %v, want not known", got)
	}
	shipped.held.List.Files = append(shipped.held.List.Files, release.Entry{Path: "plugins/vale/1.0.0/plugin.json"})
	if got := lockedTools(w.Ports().Tree, shipped); len(got) != 1 || !got["vale"] {
		t.Errorf("lockedTools beside a harness's = %v, want vale alone", got)
	}
}

// TestAToolWithNoConfigIsCountedAndAReaderThatCouldNotReadEndsTheRun: the
// rows the audit itself gives. A tool that takes no config and has no plugin
// ends no run; a held reader whose config cannot be read does.
// Planted failures: the no-config tool ends the run, or the unread config is
// counted and passed over.
func TestAToolWithNoConfigIsCountedAndAReaderThatCouldNotReadEndsTheRun(t *testing.T) {
	t.Parallel()
	bs := []audit.Binding{{Rule: "go.errors.1", Tool: "vale", Key: "k"}}
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Strength: model.Must, Bindings: []model.Binding{{Tool: "vale", Key: "k", Rung: 1}}}}}
	for _, c := range []struct {
		name string
		src  audit.Source
		want model.Word
	}{
		{name: "it takes no config", src: audit.Source{Tool: "vale", Kind: audit.KindNoConfig}, want: model.Done},
		{name: "its config cannot be read", src: audit.Source{Tool: "vale", Kind: audit.KindEntries, Files: []string{"vale.yml"}}, want: model.NotReady},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			sources := []audit.Source{c.src}
			// a folder in the config's place cannot be read
			repo := fstest.MapFS{"vale.yml/x": &fstest.MapFile{}}
			res := audit.Check(t.Context(), audit.Input{Repo: repo, Sources: sources, Bindings: bs, Exempt: func(string, string) (string, bool) { return "", false }})
			if len(res.NotChecked) != 1 {
				t.Fatalf("the audit left %d rows, want 1: %+v", len(res.NotChecked), res)
			}
			p := model.ProjectCheck{NotChecked: leftTools(book, bs, sources, map[string]bool{"other": true}, nil, auditRows(bs, res.NotChecked, nil))}
			if p.Word() != c.want {
				t.Errorf("the run ends %s, want %s: %+v", p.Word(), c.want, p.NotChecked)
			}
		})
	}
}

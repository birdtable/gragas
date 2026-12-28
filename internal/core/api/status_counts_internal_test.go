package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// countedManifest is a release's manifest of golangci-lint, which names the
// tool's config file.
func countedManifest(module string) string {
	return `{"contract": 4, "needs": [], "kind": "tool", "name": "golangci-lint", "version": "1.0.0", "tool": "golangci-lint", "tool_versions": ">=1.0.0 <3.0.0", ` +
		`"targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
		`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "config": {"files": [".golangci.yml"], "beside": [".custom-gcl.yml"]}, "config_loads_code": false, "warning": false, ` +
		`"programs": [{"id": "golangci-lint", "path": "bin/golangci-lint", "version_argv": ["--version"], "versions": ">=1.0.0 <3.0.0"}], "wasm": "` +
		digest.Prefixed([]byte(module)) + "\"}\n"
}

// CheckAndStatusLeft is check's run over l, and the count status makes over l,
// which reads the book and asks as status does: statusRead in status.go says
// how, and a change there is made here too.
func CheckAndStatusLeft(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, model.StatusLeft, []string, error) {
	var none model.StatusLeft
	checked, _, err := checkProject(ctx, p, l, ask)
	if err != nil {
		return checked, none, nil, err
	}
	rep, got, err := projectBook(ctx, p, l, ProjectAsk{Releases: ask.Releases, NamesFile: ask.NamesFile})
	if err != nil {
		return checked, none, nil, err
	}
	left, lines, err := statusLeft(ctx, p, l, ProjectAsk{Files: ask.Files, Readers: ask.Readers, Tiers: ask.Tiers, OpenHistory: ask.OpenHistory, NamesFile: ask.NamesFile}, rep.Book, got)
	return checked, left, lines, err
}

// TestStatusCountsTheRulesNothingChecks: the two counts status says, each with
// the musts among them and its sentence. A rule of a tool of parts no unit has
// is one of other parts, unless the tool's config or a sign of its part is
// there, or another unit keeps the tool; a rule of a tool nothing reads and the
// release ships no plugin for is one with no plugin. Where the counting cannot
// be done, status says so and does not end for it.
//
// Risk: status says a rule is checked that nothing checks, or the other way
// round, or says nothing where it did not count.
func TestStatusCountsTheRulesNothingChecks(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, strength model.Strength, tool string) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Strength: strength, Bindings: []model.Binding{{Tool: tool, Key: "k", Rung: 1}}}
	}
	unread := []model.Rule{bound("base.vet.1", model.Must, "unread"), bound("base.vet.2", model.Should, "unread")}
	lint := []model.Rule{bound("base.lint.1", model.Must, "golangci-lint"), bound("base.lint.2", model.Should, "golangci-lint")}
	prose := []model.Rule{bound("base.words.1", model.Must, "vale"), bound("base.words.2", model.Should, "vale")}
	const manifestName = ".gragas/manifest.json"
	unit := func(part string) string {
		return `{"format":1,"name":"` + part + `","parts":["base","` + part + `"]}` + "\n"
	}
	otherParts := model.StatusLeft{OtherParts: 2, OtherPartsMust: 1}
	for name, c := range map[string]struct {
		rules    []model.Rule
		parts    []string
		files    map[string]string
		units    bool
		noPin    bool
		manifest string
		refused  string
		want     model.StatusLeft
		says     []string
	}{
		"a tool of other parts":                    {rules: lint, want: otherParts, says: []string{"golangci-lint"}},
		"a tool of other parts that nothing reads": {rules: unread, want: otherParts, says: []string{"unread"}},
		"its config is there":                      {rules: lint, files: map[string]string{".golangci.yml": "version: \"2\"\n"}},
		"a go.mod is there":                        {rules: lint, files: map[string]string{"go.mod": "module example.org/p\n"}, says: []string{"seen in go.mod"}},
		"a tool with no plugin":                    {rules: prose, want: model.StatusLeft{NoPlugin: 2, NoPluginMust: 1}, says: []string{"vale"}},
		"another unit keeps it":                    {rules: lint, parts: []string{"base", "go", "ts"}, units: true, files: map[string]string{manifestName: unit("ts"), "web/" + manifestName: unit("go")}},
		"no unit keeps it":                         {rules: lint, parts: []string{"base", "go", "ts"}, units: true, files: map[string]string{manifestName: unit("ts"), "web/" + manifestName: unit("ts")}, want: otherParts, says: []string{"golangci-lint"}},
		"a pin on a folder":                        {rules: append(slices.Clone(lint), prose...), noPin: true},
		"the readers are refused":                  {rules: lint, refused: "the readers' table is refused", says: []string{"were not counted: the readers' table is refused"}},
		"a package is not read":                    {rules: lint, units: true, files: map[string]string{"web/" + manifestName: "{"}, says: []string{"were not counted: ", "manifest.json"}},
		"a manifest is refused":                    {rules: lint, manifest: "{", says: []string{"were not counted: ", "plugins/golangci-lint/1.0.0"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			const module = "\x00asm\x01\x00\x00\x00"
			const at = "plugins/golangci-lint/1.0.0/"
			man := c.manifest
			if man == "" {
				man = countedManifest(module)
			}
			shipped := map[string]string{at + pluginbundle.ManifestFile: man, at + pluginbundle.ModuleFile: module}
			got := &pinnedRelease{held: release.Fetched{Root: w.Seed("/release", shipped)}}
			for file, body := range shipped {
				got.held.List.Files = append(got.held.List.Files, release.Entry{Path: file, Digest: digest.Hex([]byte(body))})
			}
			if c.noPin {
				got = nil
			}
			files := map[string]string{"README.md": "p\n"}
			listed := fstest.MapFS{"README.md": {}}
			for file, body := range c.files {
				files[file], listed[file] = body, &fstest.MapFile{}
			}
			parts := c.parts
			if parts == nil {
				parts = []string{"base", "ts"}
			}
			pin := model.Pin{Format: 1}
			for _, part := range parts {
				pin.Tags = append(pin.Tags, "part:"+part)
			}
			l := project.Loaded{Root: w.Seed("/proj", files), PinPath: ".gragas/pin.json", Pin: pin}
			ask := ProjectAsk{OpenHistory: func() (port.History, error) { return filesListed{files: listed}, nil }}
			ask.Readers.Refused = c.refused
			if c.units {
				ask.Files.Manifest = manifestName
			}
			book := model.Book{
				ToolParts: map[string][]string{"golangci-lint": {"go"}, "unread": {"go"}},
				Signs:     []model.Sign{{Dimension: "part", Tag: "go", Pattern: "go.mod"}},
				Rules:     c.rules,
			}

			left, lines, err := statusLeft(t.Context(), w.Ports(), l, ask, book, got)
			if err != nil {
				t.Fatalf("status ends for its count: %v", err)
			}
			if left != c.want {
				t.Errorf("left = %+v, want %+v; lines %q", left, c.want, lines)
			}
			if c.says == nil && len(lines) > 0 {
				t.Errorf("lines = %q, want none", lines)
			}
			for _, part := range c.says {
				if !strings.Contains(strings.Join(lines, "\n"), part) {
					t.Errorf("lines = %q, want one that says %q", lines, part)
				}
			}
		})
	}
}

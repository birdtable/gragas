package coreapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAToolsFileIsPlacedOnlyWhereThePinHasOneOfItsParts: a tool the book says
// is for some parts is placed where the pin has one of them, and named unused
// where it has none; a tool the book gives no part is placed for every pin.
// Risk: a Go linter's settings in a project with no Go, or a tool's file left
// out of a project that needs it.
func TestAToolsFileIsPlacedOnlyWhereThePinHasOneOfItsParts(t *testing.T) {
	t.Parallel()
	const at = "plugins/standin/1.0.0/"
	mod := "\x00asm\x01\x00\x00\x00"
	man := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], ` +
		`"delivery": "place", "extends": false, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	files := map[string]string{at + "plugin.json": man, at + "plugin.wasm": mod, "presets/standin/standin.conf": "lines\n"}
	for name, c := range map[string]struct {
		of, pin []string
		placed  bool
	}{
		"the book gives no part":     {nil, []string{"code"}, true},
		"the pin has one of them":    {[]string{"go", "ts"}, []string{"code", "ts"}, true},
		"the pin has none of them":   {[]string{"go"}, []string{"code", "ts"}, false},
		"the pin has no part at all": {[]string{"go"}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			got := release.Fetched{Root: w.Seed("/releases/1.0.0", files)}
			for path, data := range files {
				got.List.Files = append(got.List.Files, release.Entry{Path: path, Digest: digest.Hex([]byte(data))})
			}
			from := pinnedRelease{held: got}
			if c.of != nil {
				from.whole = model.Whole(model.Book{ToolParts: map[string][]string{"standin": c.of}})
			}
			out, err := placesOf(w.Ports().Tree, from, c.pin, placedProject{})
			if err != nil {
				t.Fatal(err)
			}
			var tools []string
			for _, f := range out.files {
				tools = append(tools, f.Tool)
			}
			if want := []string{"standin"}; c.placed != slices.Equal(tools, want) || c.placed == out.unused["standin"] {
				t.Errorf("placed for %v, unused %v; want placed %v", tools, out.unused, c.placed)
			}
		})
	}
}

// Planted failure: a file of a private release is placed where the pin does not
// say private, or its rules are taken for checked.
func TestNoFileOfAPrivateReleaseIsPlacedWhereThePinDoesNotSayPrivate(t *testing.T) {
	t.Parallel()
	const at = "plugins/standin/1.0.0/"
	mod := "\x00asm\x01\x00\x00\x00"
	man := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], ` +
		`"delivery": "place", "extends": false, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	files := map[string]string{at + "plugin.json": man, at + "plugin.wasm": mod, "presets/standin/standin.conf": "MARKERWORD\n"}
	book := model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{
		{ID: "a.b.1", Bindings: []model.Binding{{Tool: "standin", Severity: model.SeverityError}}},
		{ID: "a.b.2", Bindings: []model.Binding{{Tool: "other", Severity: model.SeverityError}}},
	}}
	for marked, want := range map[bool]struct{ files, unchecked int }{false: {0, 1}, true: {1, 0}} {
		w := porttest.NewWorld(t)
		got := release.Fetched{Root: w.Seed("/releases/1.0.0", files)}
		for path, data := range files {
			got.List.Files = append(got.List.Files, release.Entry{Path: path, Digest: digest.Hex([]byte(data))})
		}
		from := pinnedRelease{held: got, pin: pinned{marked: marked}, whole: model.Whole(book)}
		out, err := placesOf(w.Ports().Tree, from, nil, placedProject{})
		if err != nil {
			t.Fatal(err)
		}
		uncut, err := uncutRules(w.Ports().Tree, from, book)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.files) != want.files || len(uncut) != want.unchecked {
			t.Errorf("marked %v: placed %v, unchecked %v", marked, out.files, uncut)
		}
	}
}

// TestTheFilesOfAProjectSayWhichToolsItGets: from the signs and the tools'
// parts, both the book's own rows, a web app gets no Go tool, a Go program no
// ESLint, and a repository with both gets both. Risk: a project is given the
// settings of a language it has no file of, or goes without its own.
func TestTheFilesOfAProjectSayWhichToolsItGets(t *testing.T) {
	t.Parallel()
	signs := []model.Sign{{Dimension: "part", Tag: "go", Pattern: "**/go.mod"}, {Dimension: "part", Tag: "web", Dependency: "react"}}
	parts := map[string][]string{"golangci-lint": {"go"}, "eslint": {"web"}}
	react := []project.Dependency{{Name: "react", Manifest: "package.json"}}
	for name, c := range map[string]struct {
		paths  []string
		deps   []project.Dependency
		placed []string
	}{
		"a web app":    {[]string{"package.json", "src/app.tsx"}, react, []string{"eslint"}},
		"a Go program": {[]string{"go.mod", "main.go"}, nil, []string{"golangci-lint"}},
		"both":         {[]string{"go.mod", "package.json"}, react, []string{"eslint", "golangci-lint"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var of, placed []string
			for _, seen := range project.Seen(signs, "", c.paths, c.deps) {
				of = append(of, seen.Tag)
			}
			for _, tool := range slices.Sorted(maps.Keys(parts)) {
				if !toolUnused(parts, tool, of) {
					placed = append(placed, tool)
				}
			}
			if !slices.Equal(placed, c.placed) {
				t.Errorf("parts %v give the tools %v, want %v", of, placed, c.placed)
			}
		})
	}
}

func TestAToolIsUnusedOnlyWhereItNamesPartsAndTheProjectHasNone(t *testing.T) {
	t.Parallel()
	parts := map[string][]string{"eslint": {"ts", "web"}}
	for _, c := range []struct {
		tool string
		of   []string
		want bool
	}{
		{"eslint", []string{"go"}, true},
		{"eslint", []string{"go", "web"}, false},
		{"gitleaks", []string{"go"}, false},
	} {
		if got := toolUnused(parts, c.tool, c.of); got != c.want {
			t.Errorf("toolUnused(%s, %v) = %v, want %v", c.tool, c.of, got, c.want)
		}
	}
}

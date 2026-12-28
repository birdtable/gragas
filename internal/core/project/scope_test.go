package project_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func names() project.Names {
	return project.Names{
		Lock: ".gragas/lock.json", Waivers: ".gragas/waivers.jsonl", Baselines: ".gragas/baselines.json",
		State: ".gragas/state.json", Manifest: ".gragas/manifest.json",
	}
}

// monorepo is a project with three manifests: two that narrow the pin and
// one, packages/ops, that widens it.
func monorepo() map[string]string {
	return git(map[string]string{
		".gragas/pin.json":                        onePin(`"name":"fixture-base","source":"rulebook"`, `"part:base","part:go","part:web","kind:cli","kind:service"`),
		"rulebook/parts.yaml":                     "root\n",
		".golangci.yml":                           "root\n",
		"eslint.config.js":                        "root\n",
		"main.go":                                 "package main\n",
		"packages/api/.gragas/manifest.json":      `{"format":1,"name":"api","parts":["go"]}` + "\n",
		"packages/api/.golangci.yml":              "api\n",
		"packages/api/internal/a.go":              "package a\n",
		"packages/web/.gragas/manifest.json":      `{"format":1,"kinds":["service"],"parts":["web","base"]}` + "\n",
		"packages/web/src/app.ts":                 "export {}\n",
		"packages/ops/.gragas/manifest.json":      `{"format":1,"kinds":["library"],"parts":["go","python"]}` + "\n",
		"packages/ops/tool.go":                    "package ops\n",
		"packages/web/legacy/eslint.config.js":    "legacy\n",
		"packages/web/legacy/deeper/old/index.ts": "export {}\n",
	})
}

// TestTheNearestManifestNarrowsThePin holds each path of the monorepo to the
// golden: the manifest that applies, the parts and kinds in play, the config
// set and what a manifest widened.
func TestTheNearestManifestNarrowsThePin(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, monorepo())
	tree := w.Ports().Tree
	l, err := loadLocked(t, tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if err != nil {
		t.Fatal(err)
	}
	tools := []project.ToolFiles{{Tool: "golangci-lint", Files: []string{".golangci.yml"}}, {Tool: "eslint", Files: []string{"eslint.config.js"}}}
	var got strings.Builder
	for _, p := range []string{"", "main.go", "packages/api/internal/a.go", "packages/web/src/app.ts", "packages/web/legacy/deeper/old", "packages/ops/tool.go"} {
		s, err := project.ScopeOf(tree, l, names(), p)
		if err != nil {
			t.Fatalf("ScopeOf(%q) = %v", p, err)
		}
		set, err := project.ConfigSet(tree, l, tools, p)
		if err != nil {
			t.Fatalf("ConfigSet(%q) = %v", p, err)
		}
		fmt.Fprintf(&got, "path %q\n  manifest %q name %q\n  parts %v\n  kinds %v\n", p, s.Manifest, s.Name, s.Parts, s.Kinds)
		for _, c := range set {
			fmt.Fprintf(&got, "  config %s %s\n", c.Tool, c.Path)
		}
		for _, f := range s.Widened {
			fmt.Fprintf(&got, "  finding %s\n", f)
		}
	}
	want, err := os.ReadFile(filepath.Join("testdata", "scope", "monorepo.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("scopes\n%s\nwant\n%s", got.String(), want)
	}
}

// TestScopeOfReadsNothingOutsideTheProject: a path that climbs, or is above
// the folder of a nested pin, is refused.
func TestScopeOfReadsNothingOutsideTheProject(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{"sub/.gragas/pin.json": cleanPin, "sub/rulebook/x.yaml": "x\n", "other/a.go": "package a\n"}))
	tree := w.Ports().Tree
	l, err := loadLocked(t, tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir+"/sub", pinName)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../x", "/w/repo/sub", "sub/../other", "other/a.go", "subway"} {
		if _, err := project.ScopeOf(tree, l, names(), p); !errors.Is(err, port.ErrOutside) {
			t.Errorf("ScopeOf(%q) = %v; want port.ErrOutside", p, err)
		}
	}
}

// TestReadRecordsTakesAnAbsentFileAsNone, and a refused one as its parser's
// refusal. A waivers.jsonl is none of the records, so whatever it holds is not
// read.
func TestReadRecordsTakesAnAbsentFileAsNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, file, data string
		refused          bool
	}{
		{"no files", "", "", false},
		{"a refused file", ".gragas/baselines.json", "- a\n", true},
		{"a waivers file", ".gragas/waivers.jsonl", "- a\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := git(map[string]string{".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "root\n"})
			if c.file != "" {
				files[c.file] = c.data
			}
			w.Seed(repoDir, files)
			tree := w.Ports().Tree
			l, err := loadLocked(t, tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
			if err != nil {
				t.Fatal(err)
			}
			got, err := project.ReadRecords(tree, l, names())
			_, refused := errors.AsType[*project.FileError](err)
			if refused != c.refused || !c.refused && (err != nil || got.Lock != nil) {
				t.Errorf("ReadRecords = %+v, %v; refused want %v", got, err, c.refused)
			}
		})
	}
}

// TestALayoutFileIsReadUpToItsCapAndNotOneByteOver fills a whole file to the
// cap and to one byte past it, by the length of a rule's name.
//
// boundary: maxLayoutFile
func TestALayoutFileIsReadUpToItsCapAndNotOneByteOver(t *testing.T) {
	t.Parallel()
	const head, tail = `{"format":1,"sets":[{"holds":["a"],"in":"a","rule":"`, `"}]}` + "\n"
	named := names()
	named.Layout = ".gragas/layout.json"
	// the cap is the one the package declares
	for size, refused := range map[int]bool{1 << 20: false, 1<<20 + 1: true} {
		w := porttest.NewWorld(t)
		w.Seed(repoDir, git(map[string]string{
			".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "root\n",
			".gragas/layout.json": head + strings.Repeat("r", size-len(head)-len(tail)) + tail,
		}))
		tree := w.Ports().Tree
		l, err := loadLocked(t, tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
		if err != nil {
			t.Fatal(err)
		}
		got, err := project.ReadRecords(tree, l, named)
		_, said := errors.AsType[*project.FileError](err)
		if said != refused || !refused && (err != nil || got.Layout == nil) {
			t.Errorf("a layout file of %d bytes: %v", size, err)
		}
	}
}

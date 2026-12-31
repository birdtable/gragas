package format

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

const identityYAML = `format: 3
name: example
version: 1.0.0
kind: base
licences:
  rules: CC-BY-4.0
  presets: MIT
language: en
docs_url: https://docs.example.test/example
    parts: [go, cli]
owners: [team-a]
governance:
  contribution: proposals
  decision_required: true
  trial_releases: 2
  review_days: 90
tested:
  tools:
    - name: golangci-lint
      version: 2.1.0
  min_engine: 1.0.0
budgets:
  statement_words: 30
settings:
  agents_max_file_bytes: 8192
`

const structureYAML = `format: 3
layers:
  - slug: language
    name: Language
    parts:
      - slug: go
        name: Go
        owners: [team-a]
        concerns:
          - slug: errors
            name: Errors
          - slug: layout
            name: Layout
            aliases: [folders]
kinds:
  - slug: service
    name: Service
    description: runs as a process
`

// world is a fake world holding a repository with files, with the schemas
// compiled and every document valid unless planted.
func world(t *testing.T, files map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(schemaNames()...)
	return w, w.Seed("repo", files)
}

func schemaNames() []string {
	return []string{identitySchema, structureSchema, termsSchema, sourcesSchema, decisionsSchema, historySchema, rulemapSchema}
}

func TestARulebookBelowASubfolderIsReadFromThere(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{
		"README.md":                 "x",
		"docs/book/" + IdentityFile: identityYAML,
	})
	if dir, err := Find(w.Ports().Tree, root); err != nil || dir != "docs/book" {
		t.Fatalf("Find = %q, %v; want docs/book", dir, err)
	}
}

func TestTwoRulebooksInOneTreeAreRefused(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{
		"a/" + IdentityFile: identityYAML, "a/" + StructureFile: structureYAML,
		"b/" + IdentityFile: identityYAML, "b/" + StructureFile: structureYAML,
	})
	_, err := Find(w.Ports().Tree, root)
	if !errors.Is(err, ErrTwoBooks) || !strings.Contains(err.Error(), "a/rulebook.yaml") || !strings.Contains(err.Error(), "b/rulebook.yaml") {
		t.Fatalf("err = %v; want ErrTwoBooks naming both files", err)
	}
}

// TestTheShallowestRulebookWins: deeper ones are embedded fixtures.
func TestTheShallowestRulebookWins(t *testing.T) {
	t.Parallel()
	deep := "internal/host/assets/fixture/"
	w, root := world(t, map[string]string{
		"rulebook/" + IdentityFile:     identityYAML,
		"rulebook/" + StructureFile:    structureYAML,
		deep + "base/" + IdentityFile:  identityYAML,
		deep + "other/" + IdentityFile: identityYAML,
	})
	if dir, err := Find(w.Ports().Tree, root); err != nil || dir != "rulebook" {
		t.Fatalf("(a) Find = %q, %v; want rulebook", dir, err)
	}
	w, root = world(t, map[string]string{
		"a/" + IdentityFile: identityYAML, "b/" + IdentityFile: identityYAML,
		"a/x/y/" + IdentityFile: identityYAML,
	})
	if _, err := Find(w.Ports().Tree, root); !errors.Is(err, ErrTwoBooks) || !strings.Contains(err.Error(), "a/rulebook.yaml") || !strings.Contains(err.Error(), "b/rulebook.yaml") {
		t.Fatalf("(b) err = %v; want ErrTwoBooks naming both", err)
	}
	w, root = world(t, map[string]string{
		IdentityFile: identityYAML, StructureFile: structureYAML,
		"rulebook/x/" + IdentityFile: identityYAML,
	})
	if dir, err := Find(w.Ports().Tree, root); err != nil || dir != "" {
		t.Fatalf("(c) Find = %q, %v; want the root's own", dir, err)
	}
}

// TestARulebookBelowTestdataOrADotOrUnderscoreFolderIsNoBook: a
// rulebook.yaml in a fixture, a hidden folder or a placed package sits beside the real book and
// the finder returns the real one alone; a lone one there is no book.
func TestARulebookBelowTestdataOrADotOrUnderscoreFolderIsNoBook(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{
		IdentityFile:                          identityYAML,
		StructureFile:                         structureYAML,
		"pkg/testdata/x/" + IdentityFile:      identityYAML,
		"testdata/" + IdentityFile:            identityYAML,
		".hidden/" + IdentityFile:             identityYAML,
		"a/_old/" + IdentityFile:              identityYAML,
		"a/.git-copy/b/" + IdentityFile:       identityYAML,
		"vendor/x/" + IdentityFile:            identityYAML,
		"a/node_modules/@x/y/" + IdentityFile: identityYAML,
		"testdatabase/" + IdentityFile + "x":  "x",
	})
	dir, err := Find(w.Ports().Tree, root)
	if err != nil || dir != "" {
		t.Fatalf("Find = %q, %v; want the root's own book", dir, err)
	}
	only, root2 := world(t, map[string]string{"testdata/x/" + IdentityFile: identityYAML, ".hidden/" + IdentityFile: identityYAML,
		"vendor/x/" + IdentityFile: identityYAML, "node_modules/x/" + IdentityFile: identityYAML})
	if _, err := Find(only.Ports().Tree, root2); !errors.Is(err, ErrNoBook) {
		t.Fatalf("err = %v; want ErrNoBook for books below passed-over folders alone", err)
	}
}

// TestASearchThatStartsInAPlacedPackageFindsItsBook: the folders passed over
// are those below the start.
// Risk: a package's own checkout under node_modules holds no book.
func TestASearchThatStartsInAPlacedPackageFindsItsBook(t *testing.T) {
	t.Parallel()
	w, _ := world(t, map[string]string{"README.md": "x"})
	inner := w.Seed("repo/node_modules/x", map[string]string{IdentityFile: identityYAML})
	dir, err := Find(w.Ports().Tree, inner)
	if err != nil || dir != "" {
		t.Fatalf("Find = %q, %v; want the package's own book", dir, err)
	}
}

func TestNoRulebookIsNamedAsSuch(t *testing.T) {
	t.Parallel()
	w, root := world(t, map[string]string{"README.md": "x"})
	if _, err := Find(w.Ports().Tree, root); !errors.Is(err, ErrNoBook) {
		t.Fatalf("err = %v; want ErrNoBook", err)
	}
}

// TestAnOlderFormatIsMovedForwardByItsSteps: over a line of the history,
// which is read one version back through the steps.
func TestAnOlderFormatIsMovedForwardByItsSteps(t *testing.T) {
	t.Parallel()
	line, _, _ := strings.Cut(fixtureFilesOf(t, "base")[HistoryFile], "\n")
	at := func(format string) []byte { return []byte(strings.Replace(line, `"format":3`, `"format":`+format, 1)) }
	steps := map[int]step{2: func(doc *ordered.Map) (*ordered.Map, []string) {
		doc.Set("format", int64(3), doc.KeyLine("format"))
		return doc, nil
	}}
	w, _ := world(t, nil)
	p := w.Ports()
	doc, bad, err := parse(p.Schema, HistoryFile, at("2"), historySchema, steps)
	if err != nil || len(bad) != 0 || doc.Str("who") != "alex" {
		t.Fatalf("parse = %v, %v", bad, err)
	}
	if n, _ := doc.Get("format"); n != int64(3) {
		t.Errorf("format = %v after the step", n)
	}
	_, bad, err = parse(p.Schema, HistoryFile, at("2"), historySchema, map[int]step{})
	if err != nil || len(bad) != 1 || bad[0].Line != 1 || !strings.Contains(bad[0].Msg, "not ready: format 2 is not read by this build, which reads format 3") || strings.Contains(bad[0].Msg, "migrate") {
		t.Fatalf("with no step: %v, %v", bad, err)
	}
	_, bad, err = parse(p.Schema, HistoryFile, at("1"), historySchema, steps)
	if err != nil || len(bad) != 1 || !strings.Contains(bad[0].Msg, "older than the previous major (2)") {
		t.Fatalf("format 1: %v, %v", bad, err)
	}
}

func TestTheSchemaNamesAreOfTheCurrentFormat(t *testing.T) {
	t.Parallel()
	prefix := fmt.Sprintf("v%d/", model.FormatVersion)
	for _, n := range schemaNames() {
		if !strings.HasPrefix(n, prefix) {
			t.Errorf("%s is not under %s: the schemas are one folder a format version", n, prefix)
		}
	}
}

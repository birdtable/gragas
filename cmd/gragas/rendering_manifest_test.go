package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func sum(s string) string { return coreapi.RenderingDigest([]byte(s)) }

func rendered(path, content string) model.Rendering {
	return model.Rendering{
		Path: path, Language: "en", SourceHash: sum("row " + path),
		WrittenHash: sum(content),
		Rules:       []model.RenderingRule{{Rule: "go.errors.2", Standing: "planned"}, {Rule: "go.errors.1", Standing: "enforced"}},
		Omitted:     []string{"type", "owner"},
		Attribution: []model.Attribution{{Kind: "rules", Licence: "CC-BY-4.0", Text: "the fixture"}},
	}
}

func TestTheRenderingManifestIsTheSameBytesEveryTime(t *testing.T) {
	t.Parallel()
	one, two := rendered("rules/a.md", "a"), rendered("rules/b.md", "b")
	first, err := coreapi.EncodeRenderingManifest(nil, model.RenderingManifest{
		Profile: "docusaurus", Accepted: []model.Acceptance{accepted("type", "owner")}, Renderings: []model.Rendering{one, two}})
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(one.Rules)
	slices.Reverse(one.Omitted)
	again, err := coreapi.EncodeRenderingManifest(nil, model.RenderingManifest{
		Profile: "docusaurus", Accepted: []model.Acceptance{accepted("owner", "type")}, Renderings: []model.Rendering{two, one}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, again) {
		t.Errorf("two writes differ:\n%s\n%s", first, again)
	}
	previous := &model.RenderingManifest{Profile: "docusaurus"}
	_, err = coreapi.EncodeRenderingManifest(previous, model.RenderingManifest{Profile: "markdown"})
	if err == nil || !strings.Contains(err.Error(), `"markdown" into a folder of its own`) {
		t.Errorf("a second profile in one folder: %v", err)
	}
}

// exported is a folder with a manifest that lists files, and the files
// written.
func exported(t *testing.T, files map[string]string) (port.Ports, model.Root, string) {
	t.Helper()
	dir := testenv.TempDir(t)
	m := model.RenderingManifest{Profile: "docusaurus"}
	for name, content := range files {
		m.Renderings = append(m.Renderings, rendered(name, content))
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(content))
	}
	b, err := coreapi.EncodeRenderingManifest(nil, m)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(dir, coreapi.RenderingManifestFile), b)
	p := testWorld(t, nil, config.Config{})
	return p, opened(t, p, dir), dir
}

func TestAReReadTellsEachListedFilesState(t *testing.T) {
	t.Parallel()
	p, root, dir := exported(t, map[string]string{"current.md": "c", "stale.md": "s", "edited.md": "e", "both.md": "b", "missing.md": "m"})
	for _, name := range []string{"edited.md", "both.md"} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte("x"))
	}
	if err := os.Remove(filepath.Join(dir, "missing.md")); err != nil {
		t.Fatal(err)
	}
	// A file the manifest does not list, which cannot be read as a file.
	if err := os.Mkdir(filepath.Join(dir, "unlisted.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	check, err := coreapi.ContractValidate(p, filepath.ToSlash(filepath.Join(dir, coreapi.RenderingManifestFile)), "")
	if err != nil || check.Kind != "rendering-manifest" || check.Usage != "" || len(check.Findings) > 0 {
		t.Fatalf("contract validate: %+v, %v", check, err)
	}
	m, err := coreapi.ReadRenderingManifest(p, root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.CheckRenderings(p, root, *m, func(path string) string {
		if path == "stale.md" || path == "both.md" {
			return sum("changed row")
		}
		return sum("row " + path)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.RenderingFile{
		{Path: "both.md", State: model.RenderingEdited}, {Path: "current.md", State: model.RenderingCurrent},
		{Path: "edited.md", State: model.RenderingEdited}, {Path: "missing.md", State: model.RenderingMissing},
		{Path: "stale.md", State: model.RenderingStale},
	}
	if !slices.Equal(got, want) {
		t.Errorf("states = %+v", got)
	}
}

func TestARenderingManifestWithAnUnknownFieldIsRefused(t *testing.T) {
	t.Parallel()
	p, root, dir := exported(t, map[string]string{"a.md": "a"})
	name := filepath.Join(dir, coreapi.RenderingManifestFile)
	written, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, name, bytes.Replace(written, []byte(`"profile"`), []byte(`"made_at":"today","profile"`), 1))
	if _, err := coreapi.ReadRenderingManifest(p, root); err == nil || !strings.Contains(err.Error(), "made_at") {
		t.Errorf("an unknown field: %v", err)
	}
}

func TestARenderingPathThatLeavesTheFolderIsRefused(t *testing.T) {
	t.Parallel()
	p, root, dir := exported(t, map[string]string{"a.md": "a"})
	name := filepath.Join(dir, coreapi.RenderingManifestFile)
	written, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../a.md", "/a.md", "x/../../a.md"} {
		filestest.WriteFile(t, name, bytes.Replace(written, []byte(`"a.md"`), []byte(`"`+path+`"`), 1))
		if _, err := coreapi.ReadRenderingManifest(p, root); err == nil {
			t.Errorf("%s: read", path)
		}
	}
	outside := testenv.TempDir(t)
	filestest.WriteFile(t, filepath.Join(outside, "o.md"), []byte("o"))
	testenv.Link(t, outside, filepath.Join(dir, "out"))
	m := model.RenderingManifest{Renderings: []model.Rendering{rendered("out/o.md", "o")}}
	_, err = coreapi.CheckRenderings(p, root, m, func(string) string { return "" })
	if !errors.Is(err, port.ErrOutside) {
		t.Errorf("a link out of the folder: %v", err)
	}
}

// The anchors are read back in the page's order, which is not theirs by name,
// and a page whose anchors are not known says nothing of them.
func TestTheManifestKeepsAPagesAnchorsInItsOrder(t *testing.T) {
	t.Parallel()
	page, include := rendered("rules/a.md", "a"), rendered("rules/b.md", "b")
	page.Anchors = []string{"z", "a", "z-1"}
	dir := testenv.TempDir(t)
	b, err := coreapi.EncodeRenderingManifest(nil, model.RenderingManifest{
		Profile: "docusaurus", Renderings: []model.Rendering{page, include}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(b), `"anchors"`); got != 1 {
		t.Errorf("the manifest says anchors %d times, want 1:\n%s", got, b)
	}
	filestest.WriteFile(t, filepath.Join(dir, coreapi.RenderingManifestFile), b)
	p := testWorld(t, nil, config.Config{})
	got, err := coreapi.ReadRenderingManifest(p, opened(t, p, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Renderings[0].Anchors, page.Anchors) || got.Renderings[1].Anchors != nil {
		t.Errorf("read back %v and %v", got.Renderings[0].Anchors, got.Renderings[1].Anchors)
	}
}

func accepted(fields ...string) model.Acceptance {
	zero := "sha256:" + strings.Repeat("0", 64)
	return model.Acceptance{Fields: fields, Set: zero, Who: "A Person <person@example.test>", When: "2026-01-02T03:04:05Z"}
}

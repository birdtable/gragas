package publish

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestAPagesAnchorsAreThoseTheHostMakes(t *testing.T) {
	t.Parallel()
	page := "---\ntitle: \"T\"\n---\n\n# A &lt; b\n\n## Errors\n\n> ### Errors\n\n## `x_y` \\*z\\*\n\n## ???\n\n### <code>a&#123;b&#125;</code>\n\n```\n# not one\n```\n"
	want := []string{"a--b", "errors", "errors-1", "x_y-z", "ab"}
	if got := anchorsOf([]byte(page)); !slices.Equal(got, want) {
		t.Errorf("anchors = %q, want %q", got, want)
	}
}

func TestAMovedAnchorIsAFinding(t *testing.T) {
	t.Parallel()
	listed := func(path string, anchors ...string) model.Rendering {
		return model.Rendering{Path: path, Anchors: anchors}
	}
	pages := []model.DocsPage{{Path: "a.md", Rendering: listed("a.md", "one", "three")}, {Path: "new.md"}}
	last := model.RenderingManifest{Renderings: []model.Rendering{
		listed("a.md", "one", "two"), listed("gone.md", "x", "y"), listed("unknown.md"), listed("new.md")}}
	got := MovedAnchors(last, pages)
	want := []Finding{
		{Entity: "a.md", File: "a.md", Msg: "the anchor #two of the last export is gone; the page's anchors are now: #one, #three"},
		{Entity: "gone.md", File: "gone.md", Msg: "the page of the last export is gone, and its anchors with it"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %+v, want %+v", got, want)
	}
	// a manifest written before anchors were listed says nothing of them
	if got := MovedAnchors(model.RenderingManifest{Renderings: []model.Rendering{listed("a.md")}}, pages); len(got) != 0 {
		t.Errorf("an old manifest without anchors gave %+v", got)
	}
}

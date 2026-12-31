package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestExplainNamesTheLineOfARulebook: in a project of two rulebooks a line of
// level for one of them quiets its own rules, explain says so and by which
// line, a shared rule stays as loud as the other has it, and a rulebook the
// project does not follow is refused. Risk: a line for one rulebook quiets a
// rule of another.
func TestExplainNamesTheLineOfARulebook(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	shared, own := string(book.Rules[0].ID), "second:"+string(book.Rules[1].ID)
	w, root, f := twoRulebooks(t)
	f.Parts = []string{"base"}
	files := severalSetUp(t, w, root, f)
	pin := files[".gragas/pin.json"]
	levelled := func(line string) coreapi.ProjectAsk {
		files[".gragas/pin.json"] = strings.Replace(pin, "{", `{"level":[`+line+`],`, 1)
		w.Seed(string(root), files)
		return severalAsk(w)
	}
	explain := func(a coreapi.ProjectAsk, asked string) ([]string, error) {
		got, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), ".gragas/pin.json", []string{asked}, a)
		return got.Levels, err
	}
	a := levelled(`{"for":"book:second","is":"report","reason":"Not yet."}`)
	for asked, want := range map[string]string{
		own:    own + " is at report by the line of level for book:second (.gragas/pin.json line 1): Not yet.",
		shared: "",
	} {
		got, err := explain(a, asked)
		if err != nil {
			t.Fatalf("explain %s: %v", asked, err)
		}
		if joined := strings.Join(got, "\n"); joined != want {
			t.Errorf("explain %s says of its level %q, want %q", asked, joined, want)
		}
	}
	_, err := explain(levelled(`{"for":"book:third","is":"warn"}`), own)
	if err == nil || !strings.Contains(err.Error(), "names the rulebook third, which the project does not follow: it follows ") || !strings.Contains(err.Error(), "second") {
		t.Errorf("a rulebook the project does not follow: %v", err)
	}
	files["app/.gragas/pin.json"] = `{"format":1,"level":[{"for":"book:third","is":"warn"}]}`
	files["app/go.mod"] = "module app\n"
	a = levelled(`{"for":"all","is":"warn"}`)
	// a package is looked for where the ask names a manifest, and the index of
	// this world holds no file
	a.Files.Manifest, a.OpenHistory = ".gragas/manifest.json", nil
	_, err = coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	if err == nil || !strings.Contains(err.Error(), "app/.gragas/pin.json") || !strings.Contains(err.Error(), "does not follow") {
		t.Errorf("a package's line for such a rulebook: %v", err)
	}
	files["app/.gragas/pin.json"] = `{"format":1,"level":[{"for":"book:second","is":"error"}]}`
	a = levelled(`{"for":"all","is":"report"}`)
	a.Files.Manifest, a.OpenHistory = ".gragas/manifest.json", nil
	got, err := explain(a, own)
	want := own + " is at error in app by the line of level for book:second (app/.gragas/pin.json line 1)"
	if err != nil || !slices.Contains(got, want) {
		t.Errorf("explain %s with a package's line says %q (%v), want %q", own, got, err, want)
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfTablesExemptedByAPathTagIsLiftedOnlyThere: an exemption whose
// scope names a tag with a path matcher lifts the rule in a folder the glob
// matches and in no other.
// Risk: the tag's globs are lost in the load, and the rule is judged where its
// author lifted it, or lifted everywhere.
func TestARuleOfTablesExemptedByAPathTagIsLiftedOnlyThere(t *testing.T) {
	t.Parallel()
	cfg, dir, _, _ := tablesProject(t)
	for name, row := range map[string]string{
		"dimensions.jsonl":   `{"dimension_id":"path","description":"Path","when_missing":"nothing"}`,
		"tags.jsonl":         `{"tag_id":"path.generated","dimension_id":"path","description":"Generated"}`,
		"tag_matchers.jsonl": `{"tag_id":"path.generated","matcher_kind":"path","pattern":"gen/**"}`,
		"scopes.jsonl":       `{"scope_id":"s-generated","description":"generated code"}`,
		"scope_tags.jsonl":   `{"scope_id":"s-generated","tag_id":"path.generated","is_excluded":false}`,
	} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := f.WriteString(row + "\n")
		if err := f.Close(); werr != nil || err != nil {
			t.Fatal(werr, err)
		}
	}
	writeIn(t, dir, "exemptions.jsonl", `{"rule_id":"base.general.1","scope_id":"s-generated","reason":"generated"}`+"\n")
	w := testWorld(t, term.New(term.Options{Out: &bytes.Buffer{}}), cfg)
	host := w.Tree.(*hostfs.Tree)
	t.Cleanup(func() { _ = host.Close() })
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	b, err := coreapi.AssembleBundle(t.Context(), w, coreapi.BundleAsk{Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-22"}, Released: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Book.Rules) != 1 {
		t.Fatalf("%d rules, want the one tablesProject makes", len(b.Book.Rules))
	}
	match := func(glob, at string) bool {
		// The matcher of the product is core/api's; every glob here ends in **.
		under, all := strings.CutSuffix(glob, "**")
		return all && strings.HasPrefix(at, under)
	}
	scope := project.Scope{Parts: []string{"base"}}
	for at, want := range map[string]project.Verdict{"gen/api": project.Exempt, "src/api": project.InScope} {
		if got := scope.Applies(b.Book.Rules[0]).File(at+"/a.go", match); got != want {
			t.Errorf("in %q the verdict is %d, want %d; the rule's exemptions are %+v", at, got, want, b.Book.Rules[0].Exemptions)
		}
	}
}

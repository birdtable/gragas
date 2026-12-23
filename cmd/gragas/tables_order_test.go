package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// TestABundleOfTablesDoesNotHangOnTheirRowOrder: the lists the tables give no
// place to, a rule's relations, scope and exemptions, come in the order the
// queries ask for, and tags in their positions', so the bundle assembled is the same from one run to the next
// and after a merge that moved rows. A tag's path matchers are numbered as
// their file lists them, so that file is left as it is.
// Risk: a generated file changes with no change to the rulebook.
func TestABundleOfTablesDoesNotHangOnTheirRowOrder(t *testing.T) {
	t.Parallel()
	cfg, dir, run, _ := tablesProject(t)
	for _, said := range []string{"Name errors.", "Wrap errors."} {
		if code, out := run("rule", "new", "--concern", "base.general", "--statement", said, "--strength", "must", "--apply"); code != 0 {
			t.Fatalf("rule new: exit %d\n%s", code, out)
		}
	}
	add := func(name string, rows ...string) {
		t.Helper()
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := f.WriteString(strings.Join(rows, "\n") + "\n")
		if err := f.Close(); werr != nil || err != nil {
			t.Fatal(werr, err)
		}
	}
	add("rule_relations.jsonl",
		`{"rule_id":"base.general.1","related_rule_id":"base.general.3","relation":"relates"}`,
		`{"rule_id":"base.general.1","related_rule_id":"base.general.2","relation":"relates"}`)
	add("tags.jsonl",
		`{"tag_id":"kind.tool","dimension_id":"kind","description":"Tool"}`,
		`{"tag_id":"kind.library","dimension_id":"kind","description":"Library"}`,
		`{"tag_id":"path.s1","dimension_id":"path","description":"Paths"}`,
		`{"tag_id":"abc","dimension_id":"layer","description":"No position"}`,
		`{"tag_id":"mid","dimension_id":"layer","description":"Third","position":3}`,
		`{"tag_id":"zed","dimension_id":"layer","description":"Second","position":2}`)
	add("dimensions.jsonl", `{"dimension_id":"path","description":"Path","when_missing":"nothing"}`)
	add("tag_matchers.jsonl",
		`{"tag_id":"path.s1","matcher_kind":"path","pattern":"b/**"}`,
		`{"tag_id":"path.s1","matcher_kind":"path","pattern":"a/**"}`)
	day := func(id, position string) string {
		return `{"decision_id":"` + id + `","title":"t","text":"x","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"w","decided_on":"2026-01-02"` + position + `}`
	}
	add("decisions.jsonl", day("aaa", ""), day("mmm", `,"position":2`), day("zzz", `,"position":1`))
	add("scopes.jsonl", `{"scope_id":"s-kinds","description":"kinds"}`, `{"scope_id":"s-paths","description":"paths"}`)
	add("scope_tags.jsonl",
		`{"scope_id":"s-kinds","tag_id":"kind.tool","is_excluded":false}`,
		`{"scope_id":"s-kinds","tag_id":"kind.library","is_excluded":false}`,
		`{"scope_id":"s-paths","tag_id":"path.s1","is_excluded":false}`)
	add("rule_scopes.jsonl", `{"rule_id":"base.general.1","scope_id":"s-kinds"}`)
	add("exemptions.jsonl",
		`{"rule_id":"base.general.2","scope_id":"s-paths","reason":"generated"}`,
		`{"rule_id":"base.general.2","scope_id":"s-kinds","reason":"not built here"}`)

	written := func() model.Bundle {
		t.Helper()
		w := testWorld(t, term.New(term.Options{Out: &bytes.Buffer{}}), cfg)
		host := w.Tree.(*hostfs.Tree)
		t.Cleanup(func() { _ = host.Close() })
		w.Tree = inFolder{Tree: w.Tree, dir: dir}
		w.Store = hoststore.New(contract.TableFiles(), nil)
		root, err := w.Tree.Open(".")
		if err != nil {
			t.Fatal(err)
		}
		b, err := coreapi.AssembleBundle(t.Context(), w, coreapi.BundleAsk{Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-22"}, Released: true})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := written()
	for _, want := range []string{"base.general.3", "kind", "a/**", "not built here"} {
		if !strings.Contains(fmt.Sprintf("%+v %+v", first.Book, first.Book.Vocabulary), want) {
			t.Fatalf("the bundle does not hold %q, so its order is not tried\n%+v", want, first.Book)
		}
	}
	var layers []string
	for _, l := range first.Book.Structure.Layers {
		layers = append(layers, l.Slug)
	}
	if len(layers) != 4 || !slices.Equal(layers[1:], []string{"zed", "mid", "abc"}) {
		t.Errorf("the layers are %q, want the one init made, then zed, mid and abc: by position, one without it last", layers)
	}
	var decided []string
	for _, d := range first.Book.Decisions {
		decided = append(decided, d.Slug)
	}
	if !slices.Equal(decided, []string{"zzz", "mmm", "aaa"}) {
		t.Errorf("the decisions of one day are %q, want zzz, mmm and aaa: by position, one without it last", decided)
	}
	if again := written(); !reflect.DeepEqual(first, again) {
		t.Errorf("two loads of one rulebook give two bundles\n%+v\n%+v", first, again)
	}
	for _, name := range []string{"rule_relations.jsonl", "tags.jsonl", "decisions.jsonl", "scope_tags.jsonl", "exemptions.jsonl"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		slices.Reverse(lines)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if moved := written(); !reflect.DeepEqual(first, moved) {
		t.Errorf("the rows' order changed what is written\n%+v\n%+v", first, moved)
	}
}

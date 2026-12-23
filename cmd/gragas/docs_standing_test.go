package main

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// Each rule's row in the docs export of the tables a project pins says the
// standing and marks `gragas status` says of it there.
// Risk: the pages derive a standing of their own.
func TestTheDocsPagesSayTheStandingStatusSays(t *testing.T) {
	t.Parallel()
	cfg, dir, run, commit := tablesProject(t)
	for _, strength := range []string{"may", "must", "must"} {
		if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Name it.", "--strength", strength, "--apply"); code != 0 {
			t.Fatalf("rule new: exit %d\n%s", code, said)
		}
	}
	// Three rules in force, the fourth left proposed; the third is reviewed.
	writeIn(t, dir, "rules.jsonl", strings.Replace(readIn(t, dir, "rules.jsonl"), `"status":"proposed"`, `"status":"active"`, 3))
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"review","description":"A person reviews the change.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "example_pairs.jsonl", `{"rule_id":"base.general.3","number":1,"target":"source"}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.3","n":1,"tool_id":"review","target":"source","entry":"Is it named?","severity":"warning","rung":6,"run_point":"review","pair":1}`+"\n")
	files := bookFiles(t, dir)
	// the book moves to the folder the pin names
	err := fs.WalkDir(os.DirFS(dir), ".", func(at string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (at == "book" || at != "." && strings.HasPrefix(at, ".")):
			return fs.SkipDir
		case d.IsDir() || path.Ext(at) != ".json" && path.Ext(at) != ".jsonl":
			return nil
		}
		to := filepath.Join(dir, "book", filepath.FromSlash(at))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		return os.Rename(filepath.Join(dir, filepath.FromSlash(at)), to)
	})
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, ".gragas/pin.json", `{"format":1,"rulebook":"my-rules","source":"book","tags":["part:base"]}`+"\n")
	commit()
	_, code, said := loadsOf(t, cfg, dir, "status", "--json")
	var status model.ProjectStatus
	if err := json.Unmarshal([]byte(said), &status); code != 0 || err != nil {
		t.Fatalf("status: exit %d, %v\n%s", code, err, said)
	}
	want := map[model.RuleID][]string{}
	for _, group := range status.Groups {
		for _, rule := range group.Rules {
			want[rule.ID] = []string{string(group.Standing)}
			for _, mark := range rule.Marks {
				want[rule.ID] = append(want[rule.ID], string(mark))
			}
		}
	}
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil, coreapi.StoreFill()...), files, model.PageStanding{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closing(t, rb))
	profile, bad, err := coreapi.LoadDocsProfile(t.Context(), testWorld(t, nil, config.Config{}), rb, "docusaurus", "", "")
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	pages, bad, err := coreapi.DocsPages(t.Context(), rb, profile, nil)
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	i := slices.IndexFunc(pages, func(p model.DocsPage) bool { return p.Path == "rows.json" })
	var rows map[model.RuleID]struct{ Standing []string }
	if i < 0 || json.Unmarshal(pages[i].Data, &rows) != nil {
		t.Fatal("the export holds no rows")
	}
	got := map[model.RuleID][]string{}
	for id, row := range rows {
		got[id] = row.Standing
	}
	if !maps.EqualFunc(got, want, slices.Equal) || !slices.Equal(want["base.general.3"], []string{"reviewed"}) {
		t.Errorf("the pages say %v, status says %v", got, want)
	}
}

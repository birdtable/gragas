package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestAHarnessPlanSaysCIsLineWhereTheRowsChange: a harness taken in or out
// whose row comes or goes says CI's line over the rows that are then there. One
// whose row stays says none, and neither does one over a lock that lacks the row
// of a plugin of its release.
//
// Risk: a job left at a digest that approves nothing any more. Planted: the line
// said over a lock that lacks a row, and never.
func TestAHarnessPlanSaysCIsLineWhereTheRowsChange(t *testing.T) {
	t.Parallel()
	row := func(name string) model.LockPlugin {
		return model.LockPlugin{Name: name, Version: "1.0.0", Digest: "sha256:" + strings.Repeat("a", 64)}
	}
	alpha, beta := row("alpha"), row("beta")
	ships := func(names ...string) heldList {
		out := heldList{state: listHad, files: []string{"rulebook.json"}}
		for _, name := range names {
			out.files = append(out.files, "plugins/"+name+"/1.0.0/plugin.json")
		}
		return out
	}
	for name, c := range map[string]struct {
		files heldList
		was   []model.LockPlugin
		in    []model.LockPlugin
		out   []string
		over  []model.LockPlugin
	}{
		"taken in, its row added":              {files: ships("alpha"), was: []model.LockPlugin{alpha}, in: []model.LockPlugin{alpha, beta}, over: []model.LockPlugin{alpha, beta}},
		"taken in, its row there":              {files: ships("alpha", "beta"), was: []model.LockPlugin{alpha, beta}, in: []model.LockPlugin{alpha, beta}},
		"taken out, not shipped":               {files: ships("alpha"), was: []model.LockPlugin{alpha, beta}, out: []string{"beta"}, over: []model.LockPlugin{alpha}},
		"taken out, shipped":                   {files: ships("alpha", "beta"), was: []model.LockPlugin{alpha, beta}, out: []string{"beta"}},
		"taken in, another plugin has no row":  {files: ships("alpha"), in: []model.LockPlugin{beta}},
		"taken out, another plugin has no row": {files: ships("alpha", "gamma"), was: []model.LockPlugin{alpha, beta}, out: []string{"beta"}},
		"a list that could not be had":         {was: []model.LockPlugin{alpha}, in: []model.LockPlugin{alpha, beta}},
		"a release with no rulebook.json":      {files: heldList{state: listNone}, was: []model.LockPlugin{alpha}, in: []model.LockPlugin{alpha, beta}, over: []model.LockPlugin{alpha, beta}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lock := model.LockRecord{Rulebooks: []model.LockRulebook{{Plugins: c.in}}}
			if c.out != nil {
				lock.Head().Plugins = c.was
				lock.Head().Plugins, _ = rowsLeft(lock, c.out, c.files)
			}
			got, err := harnessOnCI(c.was, lock, c.files, asIs)
			if err != nil {
				t.Fatal(err)
			}
			if c.over == nil {
				if got != nil {
					t.Errorf("said %+v, want none", got)
				}
				return
			}
			sum, err := pluginbundle.RowsDigest(c.over)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !strings.Contains(strings.Join(got[0].Lines, " "), "--digest "+string(sum)+" --apply") {
				t.Errorf("said %+v, want the line with %s", got, sum)
			}
		})
	}
}

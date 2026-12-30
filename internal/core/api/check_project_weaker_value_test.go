package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// valueRecord is the record of one weaker value of go.errors.9 in the root.
const valueRecord = `{"file":"` + ownAt + `","folder":"","format":1,"kind":"weaker-value","rule":"go.errors.9","theirs":"\"warn\""}` + "\n"

// TestAWeakerValueIsRecordedByWhatItIs: a config that is code has no line, so
// its weaker value is recorded by the value and the folder. Another value and
// a folder that joins are new; no value and one that holds a login are never
// recorded; and the setting's own finding beside a recorded line is only listed
// while the comparison saw every file and missed no rule.
// Risk: a later loosening passes as the recorded one, or a recorded one still
// fails by its second finding.
func TestAWeakerValueIsRecordedByWhatItIs(t *testing.T) {
	t.Parallel()
	yes := true
	warn := func(folders ...string) plugin.CompareLine {
		return plugin.CompareLine{File: ownAt, Rule: "go.errors.9", Verdict: plugin.VerdictWeaker, Theirs: canon.String("warn"), Looser: &yes, Folders: folders}
	}
	off, none, login := warn(), warn(), warn()
	off.Theirs, none.Theirs = canon.String("off"), nil
	login.Theirs = canon.String("https://me:s3cret@example.test/x")
	ofLogin := strings.Replace(valueRecord, `\"warn\"`, `\"https://me:s3cret@example.test/x\"`, 1)
	for name, c := range map[string]struct {
		line   plugin.CompareLine
		record string
		own    string
		unseen []plugin.Unread
		fails  bool
	}{
		"no record":                       {line: warn(), fails: true},
		"recorded":                        {line: warn(), record: valueRecord},
		"loosened further":                {line: off, record: valueRecord, fails: true},
		"a new folder":                    {line: warn("", "web"), record: valueRecord, fails: true},
		"no value":                        {line: none, record: valueRecord, fails: true},
		"a login":                         {line: login, record: ofLogin, fails: true},
		"the setting beside a recorded":   {line: warn(), record: valueRecord, own: "b off\n"},
		"the same, a file not seen whole": {line: warn(), record: valueRecord, own: "b off\n", unseen: []plugin.Unread{{File: ownAt, Why: "a part from a package"}}, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own := c.own
			if own == "" {
				own = "b on {\"max\":2}\n"
			}
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			strong := func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"key": "a"`, `"key": "b"`, 1)
			}
			got, _, err := placedProject{own: own, files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{c.line}, Unseen: c.unseen}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: readsScratch, bundle: strong}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var failing []string
			for _, f := range got.Findings {
				if f.Rule == "go.errors.9" && !f.Advisory {
					failing = append(failing, f.Msg)
				}
			}
			if (len(failing) > 0) != c.fails {
				t.Errorf("failing: %q, want some: %v; all: %+v", failing, c.fails, got.Findings)
			}
		})
	}
}

package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAMissingRuleIsListedOnlyWhereRecordedLinesExplainIt: a plugin names a
// line that turns an entry off both as weaker and as a rule missing. With the
// line recorded the two, and the entry found off, are listed and fail nothing.
// Wherever the record may not explain all of it the missing rule fails, and
// upgrade is named only where typing it would end that.
// Risk: a project stays red after the command it was told to type, or a rule
// nobody judged is listed as fine.
func TestAMissingRuleIsListedOnlyWhereRecordedLinesExplainIt(t *testing.T) {
	t.Parallel()
	const off, upgrade = "a is off", "type gragas upgrade"
	row := func(text string) string {
		return `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"` + text + `","theirs":"\"off\"","tool":"standin"}` + "\n"
	}
	weaker := func(at int, folders ...string) plugin.CompareLine {
		return plugin.CompareLine{File: ownAt, Line: at, EndLine: at, Rule: "go.errors.9", Verdict: plugin.VerdictWeaker,
			Looser: new(true), Theirs: canon.String("off"), Folders: append([]string{}, folders...)}
	}
	// boundAt binds the rule to one more entry of the tool, at target
	boundAt := func(target, key string) func(string) string {
		return func(book string) string {
			const end = `"run_point": "commit"}]},`
			return strings.Replace(boundStandin(t)(book), end, `"run_point": "commit"}, {"tool": "standin", "target": "`+target+`", "key": "`+key+`", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
		}
	}
	// renumbered is the book where the rule was go.errors.8 before
	renumbered := func(book string) string {
		return strings.Replace(boundStandin(t)(book), `"id": "go.errors.9",`, `"id": "go.errors.9", "aliases": ["go.errors.8"],`, 1)
	}
	secondKey := func(key string) func(string) string { return boundAt("source", key) }
	recorded := standinRow + row("a off")
	for name, c := range map[string]struct {
		record  string
		own     string // "a off" for ""
		have    string // the placed file, "" for the one that is right
		bundle  func(string) string
		lines   []plugin.CompareLine // the line of "a off" for nil
		missing []string             // the folders the rule is missing in, the root for nil
		unread  []plugin.Unread
		unseen  []plugin.Unread
		listed  bool
		upgrade bool          // the weaker line's finding names upgrade
		waits   bool          // the check ends not ready, over an entry nobody judged
		refuses plugin.Target // the target whose entries the plugin does not give
	}{
		"recorded":                                 {record: recorded, listed: true},
		"recorded, two entries of which a off":     {record: recorded, bundle: secondKey("b"), listed: true},
		"recorded in the folder it is missing":     {record: strings.Replace(recorded, `{"everywhere":true,"file":"`+ownAt+`",`, `{"file":"`+ownAt+`","folder":"x",`, 1), lines: []plugin.CompareLine{weaker(1, "x")}, missing: []string{"x"}, listed: true},
		"recorded under the rule's old id":         {record: strings.ReplaceAll(recorded, "go.errors.9", "go.errors.8"), bundle: renumbered, listed: true},
		"no record":                                {upgrade: true},
		"no weaker line of the rule":               {record: recorded, lines: []plugin.CompareLine{}},
		"one of two weaker lines recorded":         {record: recorded, own: "a off\nb off\n", lines: []plugin.CompareLine{weaker(1), weaker(2)}},
		"missing in a folder no line holds in":     {record: recorded, lines: []plugin.CompareLine{weaker(1, "x")}, missing: []string{"x", "y"}},
		"the placed file not as built":             {record: recorded, have: presetKeys},
		"a file not read":                          {record: recorded, unread: []plugin.Unread{{File: ownAt, Why: "it does not parse"}}},
		"a file seen in part":                      {record: recorded, unseen: []plugin.Unread{{File: ownAt, Why: "a part from a package"}}},
		"one entry at two targets, off at both":    {record: recorded, bundle: boundAt("config", "a"), listed: true},
		"one entry at two targets, one not judged": {record: recorded, bundle: boundAt("config", "a"), refuses: "config", waits: true},
		"a second entry off with no line":          {record: recorded, own: "a off\nb off\n", bundle: secondKey("b")},
		"a second entry nobody could judge":        {record: recorded, bundle: secondKey("c"), waits: true},
		"no record, a second entry not judged":     {bundle: secondKey("c")},
		"not judged, though a line names it":       {record: recorded + row("c off"), own: "a off\nc off\n", bundle: secondKey("c"), lines: []plugin.CompareLine{weaker(1), weaker(2)}},
		"two entries, neither found off":           {record: standinRow + row("a on"), own: "a on\n", bundle: secondKey("b")},
		"no record, a second entry off":            {own: "a off\nb off\n", bundle: secondKey("b")},
		"no record, a folder no line holds in":     {lines: []plugin.CompareLine{weaker(1, "x")}, missing: []string{"x", "y"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own, lines, missing, bundle := c.own, c.lines, c.missing, c.bundle
			if own == "" {
				own = "a off\n"
			}
			if lines == nil {
				lines = []plugin.CompareLine{weaker(1)}
			}
			if missing == nil {
				missing = []string{""}
			}
			if bundle == nil {
				bundle = boundStandin(t)
			}
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			got, _, err := placedProject{own: own, have: c.have, files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
				p.Facts.Targets = append(p.Facts.Targets, plugin.TargetConfig)
				answer := p.OnEntries
				p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					if c.refuses != "" && in.Target == c.refuses {
						return plugin.EntriesResponse{}, &plugin.CallError{Code: plugin.CodeUnsupported, Message: "no entries of that target"}
					}
					return answer(in)
				}
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: lines, Missing: []plugin.Missing{{Rule: "go.errors.9", Folders: missing}}, Unread: c.unread, Unseen: c.unseen}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: readsScratch, bundle: bundle}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			find := func(says string) *model.GateFinding {
				at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, says) })
				if at < 0 {
					return nil
				}
				return &got.Findings[at]
			}
			gone := find("leaves standin without")
			if gone == nil {
				t.Fatalf("no finding of the missing rule: %+v rows %+v", got.Findings, got.NotChecked)
			}
			if c.waits && got.Word() != model.NotReady {
				t.Errorf("check ends %q, want not ready: %+v", got.Word(), got.NotChecked)
			}
			if gone.Advisory != c.listed {
				t.Errorf("the missing rule: listed only %v, want %v: %+v rows %+v", gone.Advisory, c.listed, got.Findings, got.NotChecked)
			}
			if c.listed {
				if f := find(off); f == nil || !f.Advisory {
					t.Errorf("the entry off: %+v, want it listed only: %+v", f, got.Findings)
				}
			}
			if f := find("is weaker than release"); f != nil && strings.Contains(f.Fix, upgrade) != c.upgrade {
				t.Errorf("the weaker line's way out %q: naming upgrade %v, want %v", f.Fix, !c.upgrade, c.upgrade)
			}
		})
	}
}

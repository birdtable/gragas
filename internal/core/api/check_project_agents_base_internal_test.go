package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// Risk: an agent file edited together with its record in the lock is listed as
// out of date, and check ends done; or an honest upgrade or opt-out fails.
func TestAChangedRecordOfAnAgentFileIsAnEditedRendering(t *testing.T) {
	t.Parallel()
	const at, kept, other = ".helper/a.md", ".helper/b.md", ".second/a.md"
	record := func(path, text, plug string) model.WrittenFile {
		return model.WrittenFile{Path: path, Digest: model.Digest(digest.Prefixed([]byte(text))), Plugin: plug}
	}
	a := func(text string) model.WrittenFile { return record(at, text, "helper") }
	b := record(kept, "b\n", "helper")
	lock := func(release string, written ...model.WrittenFile) *model.LockRecord {
		return &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: release}}, Written: written}
	}
	both := []model.AgentFile{{Path: at, Text: "new\n"}, {Path: kept, Text: "b\n"}}
	const edited, stale, missing = model.GateRenderingEdited, model.GateRenderingStale, model.GateRenderingMissing
	type want struct {
		kind model.GateKind
		says string
	}
	for name, c := range map[string]struct {
		was, now *model.LockRecord
		tree     map[string]string
		fresh    []model.AgentFile
		want     []want
	}{
		"the file and its record edited": {lock("r", a("was\n"), b), lock("r", a("mine\n"), b), map[string]string{at: "mine\n", kept: "b\n"}, both, []want{{edited, "record of it changed"}}},
		"the record added":               {lock("r", b), lock("r", a("mine\n"), b), map[string]string{at: "mine\n", kept: "b\n"}, both, []want{{edited, "record of it changed"}}},
		"an edit inside an upgrade":      {lock("r", a("was\n"), b), lock("s", a("mine\n"), b), map[string]string{at: "mine\n", kept: "b\n"}, both, []want{{edited, "record of it changed"}}},
		"an edit beside a second harness": {
			lock("r", a("was\n"), b), lock("r", a("mine\n"), b, record(other, "new\n", "second")),
			map[string]string{at: "mine\n", kept: "b\n", other: "new\n"}, both,
			[]want{{edited, "record of it changed"}},
		},
		"an upgrade with its export":   {lock("r", a("was\n"), b), lock("s", a("new\n"), b), map[string]string{at: "new\n", kept: "b\n"}, both, nil},
		"the record removed":           {lock("r", a("was\n"), b), lock("r", b), map[string]string{at: "mine\n", kept: "b\n"}, both, []want{{edited, "is still there"}}},
		"removed, the file as written": {lock("r", a("new\n"), b), lock("r", b), map[string]string{at: "new\n", kept: "b\n"}, both, []want{{edited, "is still there"}}},
		"removed with a rendered file": {lock("r", a("was\n"), b), lock("r", b), map[string]string{kept: "b\n"}, both, []want{{missing, "record was removed"}}},
		"an honest refresh":            {lock("r", a("was\n"), b), lock("r", b), map[string]string{kept: "b\n"}, both[1:], nil},
		"the harness removed, the file left": {
			lock("r", a("was\n")), lock("r"), map[string]string{at: "mine\n"}, nil,
			[]want{{edited, "is still there"}},
		},
		"the record moved from s to the long s": {
			lock("r", record(".helper/s.md", "was\n", "helper"), b), lock("r", record(".helper/\u017f.md", "mine\n", "helper"), b),
			map[string]string{".helper/s.md": "mine\n", ".helper/\u017f.md": "mine\n", kept: "b\n"},
			[]model.AgentFile{{Path: ".helper/s.md", Text: "new\n"}, {Path: kept, Text: "b\n"}},
			[]want{{edited, "is still there"}},
		},
		"the record moved to the name in another case": {
			lock("r", a("was\n"), b), lock("r", record(".helper/A.md", "mine\n", "helper"), b),
			map[string]string{at: "mine\n", ".helper/A.md": "mine\n", kept: "b\n"}, both,
			[]want{{edited, "record of it changed"}},
		},
		"an opt-out":                    {lock("r", a("was\n"), b), lock("r"), map[string]string{}, nil, nil},
		"a renaming in case only":       {lock("r", record(".helper/B.md", "b\n", "helper")), lock("r", b), map[string]string{kept: "b\n"}, both[1:], nil},
		"out of date, the record as is": {lock("r", a("was\n"), b), lock("r", a("was\n"), b), map[string]string{at: "was\n", kept: "b\n"}, both, []want{{stale, "out of date"}}},
		"no merge base":                 {nil, lock("r", a("mine\n"), b), map[string]string{at: "mine\n", kept: "b\n"}, both, []want{{stale, "edited together"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("proj", c.tree)
			tree := w.Ports().Tree
			var since lockSince
			if c.was != nil {
				since = sinceLock(*c.was, *c.now)
			}
			aside := agentAside{since: since, named: map[string]bool{}}
			out := agentSay{}.removedRecords(c.now.Written, aside, func(at string) (bool, string, error) {
				_, there, why, err := readPlaced(tree, root, at)
				return there, why, err
			}, model.ProjectCheck{})
			// as check does, a harness with no record left is not planned
			if slices.ContainsFunc(c.now.Written, func(w model.WrittenFile) bool { return w.Plugin == "helper" }) {
				plan, err := PlanAgentRefresh(tree, root, "helper", plugin.HarnessSpec{Folder: ".helper", Index: "RULES.md"}, c.now.Written, c.fresh)
				if err != nil {
					t.Fatal(err)
				}
				out = agentSay{}.renderings(agentFiles{written: plan.Written, targets: plan.Targets, asked: plan.Asked}, *c.now, aside, out)
			}
			got := out.Findings
			if len(got) != len(c.want) {
				t.Fatalf("found %+v, want %d", got, len(c.want))
			}
			for i, x := range c.want {
				if got[i].Kind != x.kind || !strings.Contains(got[i].Msg, x.says) {
					t.Errorf("found %+v, want %s that says %q", got[i], x.kind, x.says)
				}
			}
		})
	}
}

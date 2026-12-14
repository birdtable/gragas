package root

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// demoteFiles are a format-3 book whose go.errors.2, a may, is active.
func demoteFiles() map[string]string {
	return map[string]string{
		"rulebook.yaml":                 "format: 3\nname: example\nversion: 1.0.0\nkind: base\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\nowners: [team-a]\ngovernance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n",
		"structure.yaml":                "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
		"language/go/rules/errors.yaml": "format: 3\npart: go\nconcern: errors\nrules:\n  - id: go.errors.2\n    statement: Log an error once.\n    strength: may\n    status: active\n    origin: authored\n    review_by: \"2027-06-01\"\n    sources:\n      - ref: effective-go\n        backs: statement\n",
		"sources.yaml":                  "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n",
	}
}

// demoteJournal is the run of gragas with args over files, with the v3
// schemas and a repository whose history the run reads.
func demoteJournal(t *testing.T, files map[string]string, args ...string) *journalProcess {
	t.Helper()
	j := newJournal(t, files, args...)
	j.sc.out.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/rule.schema.json", "v3/block.schema.json", "v3/sources.schema.json", "v3/decisions.schema.json", "v3/history.schema.json", "v3/common.schema.json")
	j.sc.out.SeedRepo(j.root, porttest.Repo{})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	return j
}

// TestADemoteReasonWithSpacesAndQuotesSplitsBackFromItsHistoryLine: the
// reason rides in the command of the one history line, and splitLine gives
// back the exact words of the run, so guard staged replays the same demote.
// Risk: a reason with a quote or a space replayed as other flags, or lost.
func TestADemoteReasonWithSpacesAndQuotesSplitsBackFromItsHistoryLine(t *testing.T) {
	t.Parallel()
	const reason = `It's the team's "call": its only source is private -- see $TEAM; not ours`
	j := demoteJournal(t, demoteFiles(), "rule", "demote", "go.errors.2", "--reason", reason, "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, word %q, said %q; want done", code, j.sc.closing(), sayOf(j)+strings.Join(j.sc.out.Said, "\n"))
	}
	h, _ := j.sc.out.File(j.root, "history.jsonl")
	lines := strings.Split(strings.TrimSpace(h), "\n")
	if len(lines) != 1 {
		t.Fatalf("history.jsonl holds %d lines, want 1:\n%s", len(lines), h)
	}
	var e model.HistoryEntry
	if err := json.Unmarshal([]byte(lines[0]), &e); err != nil {
		t.Fatal(err)
	}
	if e.Kind != "demote" || e.Entity != "rule:go.errors.2" || e.After.Status != model.Proposed {
		t.Errorf("entry = %+v, want a demote of rule:go.errors.2 to proposed", e)
	}
	got, err := splitLine(e.Command)
	if want := []string{"gragas", "rule", "demote", "go.errors.2", "--reason", reason}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("split %q:\n got %q, %v\nwant %q", e.Command, got, err, want)
	}
	if err := replayable(t.Context(), got[1:]); err != nil {
		t.Errorf("the demote line is not replayable: %v", err)
	}
	if rules, _ := j.sc.out.File(j.root, "language/go/rules/errors.yaml"); !strings.Contains(rules, "status: proposed") || !strings.Contains(rules, "id: go.errors.2") {
		t.Errorf("the rule file is %q, want go.errors.2 proposed", rules)
	}
}

// TestADemoteWithoutAReasonOrWithANewlineInItWritesNothing: no reason off a
// terminal ends usage naming --reason; a reason over two lines is refused at
// the flag, as no line could hold it. Risk: a rule taken down with no word of
// why, or a line that splits back as two.
func TestADemoteWithoutAReasonOrWithANewlineInItWritesNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		code int
		says string
	}{
		{"no reason", []string{"rule", "demote", "go.errors.2", "--apply"}, exit.Usage, "--reason"},
		{"a reason over two lines", []string{"rule", "demote", "go.errors.2", "--reason", "one\ntwo", "--apply"}, exit.Usage, "raw newline"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			j := demoteJournal(t, demoteFiles(), tc.args...)
			code := j.run()
			if said := sayOf(j) + strings.Join(j.sc.out.Said, "\n"); code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exit %d, said %q; want %d naming %q", code, said, tc.code, tc.says)
			}
			if h, _ := j.sc.out.File(j.root, "history.jsonl"); h != "" {
				t.Errorf("history.jsonl holds %q, want nothing written", h)
			}
			if rules, _ := j.sc.out.File(j.root, "language/go/rules/errors.yaml"); !strings.Contains(rules, "status: active") {
				t.Errorf("the rule file is %q, want go.errors.2 still active", rules)
			}
		})
	}
}

// TestABranchThatDemotesARuleChecksDone: gragas check over a branch whose one
// commit is a demote's files and its history line replays the line, reason
// and all, gets the same files, and ends done. Risk: a demote that guard
// staged and check hold as a status changed by hand, or a reason that replays
// as another plan.
func TestABranchThatDemotesARuleChecksDone(t *testing.T) {
	t.Parallel()
	base := demoteFiles()
	j := demoteJournal(t, base, "rule", "demote", "go.errors.2", "--reason", `It's the team's "call"`, "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("demote: exit %d, said %q", code, sayOf(j)+strings.Join(j.sc.out.Said, "\n"))
	}
	head := demoteFiles()
	for _, p := range []string{"language/go/rules/errors.yaml", "history.jsonl"} {
		head[p] = j.file(p)
	}
	const baseSha, headSha = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	k := demoteJournal(t, head, "check")
	k.p.Config.BaseRef = "origin/main"
	k.sc.out.SeedRepo(k.root, porttest.Repo{
		Heads: map[string]porttest.Rev{
			"origin/main": {Commit: baseSha, Files: base},
			"HEAD":        {Commit: headSha, Files: head},
		},
		Bases:   map[[2]string]string{{"origin/main", "HEAD"}: baseSha},
		Parents: map[string][]string{baseSha: {}, headSha: {baseSha}},
	})
	if code := k.run(); code != exit.Done {
		t.Errorf("check over the demote: exit %d\n%s", code, k.told()+sayOf(k)+strings.Join(k.sc.out.Said, "\n"))
	}
}

package contract_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

func TestEncodeChangelogWritesTheSameBytesForTheSameChangelog(t *testing.T) {
	t.Parallel()
	c := model.Changelog{Rulebook: "demo", Releases: []model.ChangelogRelease{{
		Version: "1.1.0", Date: "2026-12-06", Bump: "minor", Note: "A note.",
		Entries: []model.ChangelogEntry{{
			Release: "1.1.0", Entity: "r1", Change: model.ChangeAdded, Sentence: "A new rule is added.",
			ConsumerAction: "new: run check",
		}},
		Code: []model.ListedChecker{
			{Name: "own", Publisher: "demo-org", Tool: "lint", Digest: "sha256:" + strings.Repeat("c", 64), TestsPresent: true},
			{Name: "parents", Publisher: "parent-org", Tool: "lint", Digest: "sha256:" + strings.Repeat("d", 64), ByReference: true},
		},
	}}}
	a, err := contract.EncodeChangelog(c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := contract.EncodeChangelog(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("the same changelog gave different bytes")
	}
	for _, want := range []string{`"rulebook"`, `"demo"`, `"consumer_action"`, `"bump"`} {
		if !strings.Contains(string(a), want) {
			t.Errorf("the document lacks %s:\n%s", want, a)
		}
	}
}

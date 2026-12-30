package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/scaletest"
)

// The queries an agent and a commit ask are shaped for the memory they take,
// which changes nothing they answer: at 860 rules each gives these rows in this
// order.
func TestTheQueriesOfALargeRulebookAnswerTheSameRows(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(860)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := copyingStore(t)
	rb, err := b.Load(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	same := func(name, want string, got any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		data, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h := fnv.New64a()
		_, _ = h.Write(data)
		if sum := fmt.Sprintf("%016x", h.Sum64()); sum != want {
			t.Errorf("%s: %d bytes that sum to %s, want %s", name, len(data), sum, want)
		}
	}
	for name, want := range map[string]string{
		"agent-index": "5fc671a5d3b1a3fd", "agent-rules": "fa9f02ea831e565a", "review-rules": "4146a73ac94c463d",
	} {
		got, err := coreapi.RunSaved(t.Context(), assets.New(), rb, nil, name)
		same(name, want, got.Rows, err)
	}
	found, err := coreapi.RunSaved(t.Context(), assets.New(), rb, nil, "find", port.Named{Name: "words", Value: "a rule"})
	if len(found.Rows) == 0 {
		t.Error("find: no rule")
	}
	// A score's last digits are the processor's: Go fuses a multiply and an
	// add on arm64 and not on amd64. So each score is summed to nine digits,
	// and the rules, their order and their words as they are.
	for _, row := range found.Rows {
		score, ok := row[2].(float64)
		if !ok {
			t.Fatalf("find: the score %v is no number", row[2])
		}
		row[2] = fmt.Sprintf("%.9g", score)
	}
	same("find", "f45228b6616081a9", found.Rows, err)
	for name, c := range map[string]struct {
		proposed bool
		want     string
	}{"a commit's files": {false, "3ad17b8c19b9caa0"}, "a commit's files, proposed too": {true, "63cb24ccdf0134c8"}} {
		got, err := coreapi.RulesForFiles(t.Context(), assets.New(), rb, b.Committed(43), c.proposed)
		same(name, c.want, got, err)
	}
	for view, want := range map[string]string{"file_rules": "dd125b9885516c17", "proposed_file_rules": "13e617da6a326fd9"} {
		got, err := rb.Select(t.Context(), "SELECT path, rule_id, scope_id FROM "+view+" ORDER BY ALL")
		same(view, want, got.Rows, err)
	}
}

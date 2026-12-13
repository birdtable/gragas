package release_test

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/release"
)

// restartLine is a restart entry numbered number, after previous ("" for
// none), naming restarts as the last entry it replaced.
func restartLine(t testing.TB, number int, previous, restarts string) (line []byte, digest string) {
	t.Helper()
	o := canon.Object{
		"format": canon.Int(3), "number": canon.Int(number), "kind": canon.String(release.RestartKind),
		"entity": canon.String("history:history.jsonl"), "who": canon.String("ada"),
		"when": canon.String("2026-02-01T00:00:00Z"), "plan": canon.String(plan(99)),
		"decision": canon.String("go-public"), "restarts": canon.String(restarts),
		"tree": canon.String(fmt.Sprintf("sha256:%064x", 7)), "ids_lock": canon.String(fmt.Sprintf("sha256:%064x", 8)),
		"engine": canon.String("v1.0.0"), "reason": canon.String("the book goes public"),
	}
	if previous != "" {
		o["previous"] = canon.String(previous)
	}
	b, err := canon.Encode(o, canon.Canonical)
	if err != nil {
		t.Fatal(err)
	}
	d, err := canon.DigestOf(o)
	if err != nil {
		t.Fatal(err)
	}
	return b, d.String()
}

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestThePlanOfOneOfSeveralRulebooksNamesItInItsLine: plan asked of one
// rulebook of a pin of several ends on the line of upgrade with that name, and
// upgrade takes the line.
//
// Risk: the line a person is told to type is refused, or moves another
// rulebook.
func TestThePlanOfOneOfSeveralRulebooksNamesItInItsLine(t *testing.T) {
	t.Parallel()
	froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
	edit(t, filepath.Join(froms[1], "1.0.0"), "rulebook.json", `"name": "example"`, `"name": "second"`)
	next := filepath.Join(froms[1], "1.1.0")
	if err := os.CopyFS(next, os.DirFS(filepath.Join(froms[1], "1.0.0"))); err != nil {
		t.Fatal(err)
	}
	edit(t, next, "rulebook.json", `"version": "1.0.0"`, `"version": "1.1.0"`)
	cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
	gragas := func(args ...string) string {
		t.Helper()
		code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), args...)
		if code != 0 {
			t.Fatalf("gragas %s: exit %d\n%s", strings.Join(args, " "), code, said)
		}
		return said
	}
	said := gragas("plan", "--rulebook", "second", "--to", "1.1.0")
	line := regexp.MustCompile(`gragas (upgrade --rulebook second --to 1\.1\.0 --apply)`).FindStringSubmatch(said)
	if line == nil {
		t.Fatalf("plan names no line of upgrade with the rulebook\n%s", said)
	}
	gragas(strings.Fields(line[1])...)
}

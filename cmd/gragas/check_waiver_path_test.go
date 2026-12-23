package main

import (
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestNoWaiverFindingSaysTheWaiversPath: check, as a person reads it and as
// --json, names an expired waiver, an orphaned one and one whose suppression
// text lacks its id by their ids, and never says the path one covers.
// Planted failure: a finding, or a row beside it, carries the waiver's path.
func TestNoWaiverFindingSaysTheWaiversPath(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	const planted = "zz-planted/waived-plan.go"
	row := func(id, state, expiry, suppression string) string {
		return `{"created":{"when":"2026-01-01","who":"o"},"expiry":"` + expiry + `","id":"` + id + `","kind":"legacy","owner":"o","path":"` + planted +
			`","reason":"Why.","rule":"go.a.1","state":"` + state + `","suppression":"` + suppression + `"}`
	}
	writeFiles(t, dir, map[string]string{".gragas/waivers.json": `{"format":1,"waivers":[` + strings.Join([]string{
		row("w-1", "orphaned", "2099-01-01", "nolint:errcheck // w-1"),
		row("w-2", "active", "2099-01-01", "nolint:errcheck"),
		row("w-3", "expired", "2026-01-01", "nolint:errcheck // w-3"),
	}, ",") + "]}\n"})
	configtest.MustGit(t, dir, nil, "add", "-A")
	configtest.MustGit(t, dir, nil, "commit", "-q", "-m", "three waivers")
	for _, args := range [][]string{{"check"}, {"check", "--json"}} {
		_, said := run(".", args...)
		for _, id := range []string{"w-1", "w-2", "w-3"} {
			if !strings.Contains(said, "waiver "+id) {
				t.Errorf("%v says nothing of %s, so its path had no place to show\n%s", args, id, said)
			}
		}
		if strings.Contains(said, "zz-planted") || strings.Contains(said, "waived-plan") {
			t.Errorf("%v says the path a waiver covers\n%s", args, said)
		}
	}
}

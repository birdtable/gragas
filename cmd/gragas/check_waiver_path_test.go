package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestNoWaiverFindingSaysTheWaiversPath: check, as a person reads it and as
// --json, names a skip past its until and one of no rule by their rules, and
// never says the path one covers.
// Planted failure: a finding, or a row beside it, carries the skip's path.
func TestNoWaiverFindingSaysTheWaiversPath(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	const planted = "zz-planted/waived-plan.go"
	pin, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json"))
	if err != nil {
		t.Fatal(err)
	}
	row := func(rule, until string) string {
		return `{"rule":"` + rule + `","in":["` + planted + `"],"reason":"Why.","owner":"o","until":"` + until + `"}`
	}
	head := strings.TrimSuffix(strings.TrimSpace(string(pin)), "}")
	writeFiles(t, dir, map[string]string{".gragas/pin.json": head + `,"skip":[` + row("go.a.1", "2026-01-01") + "," + row("go.gone.1", "2099-01-01") + "]}\n"})
	configtest.MustGit(t, dir, nil, "add", "-A")
	configtest.MustGit(t, dir, nil, "commit", "-q", "-m", "two skips")
	for _, args := range [][]string{{"check"}, {"check", "--json"}} {
		_, said := run(".", args...)
		for _, rule := range []string{"go.a.1", "go.gone.1"} {
			if !strings.Contains(said, "skip of "+rule) {
				t.Errorf("%v says nothing of the skip of %s, so its path had no place to show\n%s", args, rule, said)
			}
		}
		if strings.Contains(said, "zz-planted") || strings.Contains(said, "waived-plan") {
			t.Errorf("%v says the path a skip covers\n%s", args, said)
		}
	}
}

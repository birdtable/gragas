package main

import (
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestAQueryReadsAPackagesTags: a folder whose pin holds tags is a package of
// them in the project's facts.
// Risk: check judges a folder by its package's tags, and a query does not see
// the folder, or sees the root's tags there.
func TestAQueryReadsAPackagesTags(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"d/.gragas/pin.json": `{"format":1,"tags":["kind:cli","part:go"]}` + "\n",
		"d/main.go":          "package main\n",
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a package by its pin"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	code, said := run("", "query", "SELECT p.path, t.tag_id FROM packages p JOIN package_tags t USING (package_id) WHERE p.path = 'd' AND t.tag_id LIKE 'kind.%'", "--json")
	if code != 0 || !strings.Contains(said, "kind.cli") || strings.Contains(said, "kind.server") {
		t.Fatalf("exit %d\n%s", code, said)
	}
}

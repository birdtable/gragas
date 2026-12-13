package internal

import (
	"slices"
	"strings"
	"testing"
)

// gitAdapter is the one package that answers a release's versions, release and
// withdrawn list from git or a folder, the storage medium (A10).
const gitAdapter = "internal/host/git"

// gitWirers is the packages that may import it: the entries that fill the
// ports with their adapters. The core, the cli and every other adapter read a
// release through port.Medium and never through git.
func gitWirers() []string { return []string{"cmd/gragas", "cmd/gragas-dev"} }

// gitImporters is each shipped file that imports the git adapter and is no
// wiring entry of it.
func gitImporters(all []source) []string {
	var out []string
	for _, s := range all {
		if s.test || s.pkg == gitAdapter || slices.Contains(gitWirers(), s.pkg) {
			continue
		}
		for name, p := range imports(s.file) {
			if strings.HasSuffix(p, "/"+gitAdapter) {
				out = append(out, s.path+" imports "+p+" ("+name+"): a release is read through port.Medium, and only "+strings.Join(gitWirers(), " and ")+" wire the git adapter")
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestOnlyTheEntriesImportTheGitAdapter: a shipped file of the core, the cli or
// another adapter that imports the git adapter is a finding; an entry that
// wires it, the adapter itself and a test are none. Planted failures: a core
// file, a cli file and another adapter's file.
func TestOnlyTheEntriesImportTheGitAdapter(t *testing.T) {
	t.Parallel()
	const imp = "package x\n\nimport _ \"github.com/birdtable/gragas/internal/host/git\"\n"
	rows := []struct {
		claim string
		all   []source
		want  string
	}{
		{"the entry that wires it", []source{parse(t, "cmd/gragas", "main.go", imp)}, ""},
		{"a test of the core", []source{parse(t, "internal/core/release", "x_test.go", imp)}, ""},
		{"a core file", []source{parse(t, "internal/core/release", "fetch.go", imp)}, "internal/core/release/fetch.go imports"},
		{"a cli file", []source{parse(t, "internal/cli/root", "releases.go", imp)}, "internal/cli/root/releases.go imports"},
		{"another adapter", []source{parse(t, "internal/host/fs", "tree.go", imp)}, "internal/host/fs/tree.go imports"},
	}
	for _, r := range rows {
		got := gitImporters(r.all)
		if r.want != "" {
			fires(t, got, r.want)
		} else if len(got) > 0 {
			t.Errorf("%s: %q, want no finding", r.claim, got)
		}
	}
}

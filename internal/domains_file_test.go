package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const domainsModule = "github.com/birdtable/gragas"

// domainsFileProblems reads the text of gate/domains.txt against the module's packages (import paths) and returns
// each way the file is stale: a line that is not `<domain> <path> [parts=N]`, a path that is not `...`, a package
// or a `/...` holding one, a path given twice, and a package that no line holds. The shared go-lib workflow's
// `changes` job refuses a path given twice; the rest it would take quietly, so a moved package loses its split.
func domainsFileProblems(text string, packages []string) []string {
	var problems []string
	var paths []string
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 || len(f) > 3 || (len(f) == 3 && !strings.HasPrefix(f[2], "parts=")) {
			problems = append(problems, "line "+strconv.Itoa(n+1)+" is not `<domain> <path> [parts=N]`: "+line)
			continue
		}
		path := f[1]
		if slices.Contains(paths, path) {
			problems = append(problems, "line "+strconv.Itoa(n+1)+": the path "+path+" is given twice")
		}
		paths = append(paths, path)
		if !domainsPathHolds(path, packages) {
			problems = append(problems, "line "+strconv.Itoa(n+1)+": the path "+path+" names no package of the module")
		}
	}
	for _, pkg := range packages {
		if !slices.ContainsFunc(paths, func(p string) bool { return domainsPathHolds(p, []string{pkg}) }) {
			problems = append(problems, "the package "+pkg+" is in no domain")
		}
	}
	return problems
}

// domainsPathHolds says whether a path of the domains file holds at least one of the packages: `...` holds all,
// `dir/...` the package dir and everything under it, and `dir` that one package.
func domainsPathHolds(path string, packages []string) bool {
	return slices.ContainsFunc(packages, func(pkg string) bool {
		rel := strings.TrimPrefix(strings.TrimPrefix(pkg, domainsModule), "/")
		switch {
		case path == "...":
			return true
		case strings.HasSuffix(path, "/..."):
			dir := strings.TrimSuffix(path, "/...")
			return rel == dir || strings.HasPrefix(rel, dir+"/")
		default:
			return rel == path
		}
	})
}

// TestTheDomainsFileHoldsEveryPackageOnce holds gate/domains.txt, the file the shared go-lib workflow reads from
// the base commit, to the tree: every path names a package (or holds one), no path is given twice, and every
// package of `go list ./...` is held by a line, so a package added, moved or removed is a red at the pre-push
// tier and not a split lost or a package run nowhere in CI. Planted failure: a path that names nothing, a path
// given twice, a package no line holds. Risk: journeys moved off internal/journeys and its 3-way split quietly
// gone until the job times out.
func TestTheDomainsFileHoldsEveryPackageOnce(t *testing.T) {
	t.Parallel()
	root := ".."
	cmd := exec.CommandContext(t.Context(), "go", "list", "-f", "{{.ImportPath}}", "./...") //nolint:gosec // go list of this module, read only
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./...: %v", err)
	}
	packages := strings.Fields(string(out))
	if len(packages) == 0 {
		t.Fatal("go list ./... names no package")
	}
	file, err := os.ReadFile(filepath.Join(root, "gate", "domains.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(file)
	if ps := domainsFileProblems(text, packages); len(ps) > 0 {
		t.Errorf("gate/domains.txt against go list ./...:\n%s", strings.Join(ps, "\n"))
	}
	for name, planted := range map[string]string{
		"a path that names nothing":  text + "core internal/nowhere\n",
		"a path given twice":         text + "core ...\n",
		"a line that is not a line":  text + "core\n",
		"the catch-all line missing": strings.ReplaceAll(text, "core ...\n", ""),
		"a package no line holds":    strings.ReplaceAll(text, "core ...", "core internal/journeys/..."),
		"a moved journeys directory": strings.ReplaceAll(text, "internal/journeys", "internal/journeys2"),
	} {
		if len(domainsFileProblems(planted, packages)) == 0 {
			t.Errorf("%s: gate/domains.txt is judged current", name)
		}
	}
	if ps := domainsFileProblems("# c\n\n"+text+"\n# d\n", packages); len(ps) > 0 {
		t.Errorf("comment lines and blanks are not ignored: %v", ps)
	}
}

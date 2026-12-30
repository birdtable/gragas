package coreapi

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
)

// TestAPushHookOfAnNpmProjectIsHeldToTheCI: the tier table holds Go members,
// so a project of npm alone gets a row, never a finding, that names every
// command of its pre-push hook no CI job gragas can read runs, each with its
// reason. Risk: a check only a push runs, which a skipped hook lets by, reads
// as one that CI holds; or a project whose CI runs them all is told of a gap.
func TestAPushHookOfAnNpmProjectIsHeldToTheCI(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/tiers.json")
	if err != nil {
		t.Fatal(err)
	}
	tiers, err := tierRows(data)
	if err != nil {
		t.Fatal(err)
	}
	const (
		husky = ".husky/pre-push"
		hook  = "lefthook.yml"
		none  = "no job gragas can read runs it as the hook writes it"
	)
	var many strings.Builder
	for i := range 12 {
		fmt.Fprintf(&many, "npm run check%d\n", i)
	}
	ci := func(steps ...string) string {
		return "on: [pull_request]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + strings.Join(steps, "\n      - run: ") + "\n"
	}
	for name, c := range map[string]struct {
		file, text string // the hook, none where file is empty
		flow       string // the one workflow, none where empty
		says       []string
		not        []string // what the row may not say
	}{
		"a job runs all of it":        {file: husky, text: "#!sh\nset -e\n# the push\nnpm run lint\necho ok\nnpm test\n", flow: ci("npm run lint", "npm test")},
		"steps run a joined line":     {file: husky, text: "npm run lint && npm test\n", flow: ci("npm run lint", "npm test")},
		"|| exit 1 is the command":    {file: husky, text: "npm test || exit 1\n", flow: ci("npm test")},
		"a script in .githooks":       {file: ".githooks/pre-push", text: "npm test\n", flow: ci("npm test")},
		"a lefthook command":          {file: hook, text: "pre-push:\n  commands:\n    t: {run: npm test}\n", flow: ci("npm test")},
		"no job runs two of three":    {file: husky, text: "npm run lint\nnpm test\nnpm run types\n", flow: ci("npm test"), says: []string{`"npm run lint", "npm run types": ` + none}, not: []string{`"npm test"`}},
		"another way to write it":     {file: husky, text: "npm test\n", flow: ci("npm run test"), says: []string{`"npm test": ` + none}},
		"its step is conditioned":     {file: husky, text: "npm test\nnpm run lint\n", flow: ci("npm test\n        if: github.actor == 'x'"), says: []string{"its step has if", `"npm run lint": ` + none}},
		"a job runs another workflow": {file: husky, text: "npm test\n", flow: "on: [pull_request]\njobs:\n  ci:\n    uses: acme/ci/.github/workflows/js.yml@v1\n", says: []string{`"npm test": the job ci in .github/workflows/ci.yml runs another workflow`}},
		"no workflow":                 {file: husky, text: "npm test\nnpm run lint\n", says: []string{`"npm test", "npm run lint": there is no workflow in .github/workflows`}},
		"more than ten":               {file: husky, text: many.String(), flow: ci("npm test"), says: []string{`"npm run check9": ` + none, "; and 2 more;"}, not: []string{"check10"}},
		"no hook":                     {flow: ci("npm test"), says: []string{"there is no lefthook file and no pre-push script"}},
		"a lefthook with no pre-push": {file: hook, text: "pre-commit: {commands: {t: {run: npm test}}}\n", flow: ci("npm test"), says: []string{"lefthook.yml has no hook pre-push"}},
		"a lefthook that extends":     {file: hook, text: "extends: [a.yml]\npre-push: {commands: {t: {run: npm test}}}\n", flow: ci("npm test"), says: []string{"lefthook.yml has extends"}},
		"a lefthook in toml":          {file: "lefthook.toml", text: "[pre-push]\n", flow: ci("npm test"), says: []string{"lefthook.toml is no file gragas reads wiring in"}},
		"lefthook script files":       {file: hook, text: "pre-push:\n  scripts:\n    a.sh: {runner: bash}\n  commands:\n    t: {run: npm test}\n", flow: ci("npm test"), says: []string{"lefthook.yml runs script files at pre-push"}, not: []string{`"npm test"`}},
		"a lefthook job's script":     {file: hook, text: "pre-push:\n  jobs:\n    - script: a.sh\n", flow: ci("npm test"), says: []string{"lefthook.yml runs script files at pre-push"}},
		"a glob on what CI runs":      {file: hook, text: "pre-push:\n  commands:\n    t: {run: npm test, glob: '*.js'}\n", flow: ci("npm test")},
		"another folder, by root":     {file: hook, text: "pre-push:\n  commands:\n    t: {run: npm test, root: web/, glob: '*.js'}\n", flow: ci("npm test"), says: []string{`"npm test": lefthook runs it in another folder`}},
		"a group in another folder":   {file: hook, text: "pre-push:\n  jobs:\n    - root: web/\n      group: {jobs: [{run: npm test}]}\n", flow: ci("npm test"), says: []string{`"npm test": lefthook runs it in another folder`}},
		"the root and a folder":       {file: hook, text: "pre-push:\n  commands:\n    a: {run: npm test}\n    b: {run: npm test, root: web/}\n", flow: ci("npm test"), says: []string{`"npm test": lefthook runs it in another folder`}},
		"a hook with no command":      {file: husky, text: "#!sh\necho pushed\n", flow: ci("npm test"), says: []string{"the pre-push hook holds no command gragas can read"}},
		"another folder, by cd":       {file: husky, text: "cd web\nnpm test\n", flow: ci("npm test"), says: []string{`"npm test": a line before it holds cd`}, not: []string{`"cd web"`}},
		"cd on the line itself":       {file: husky, text: "cd web && npm test\n", flow: ci("npm test"), says: []string{`"cd web && npm test": ` + none}},
		"a command that cannot fail":  {file: husky, text: "npm audit || true\nnpm test\n", flow: ci("npm test"), says: []string{`"npm audit || true": it holds a ||`}, not: []string{`"npm test"`}},
		"a line that opens a form":    {file: husky, text: "npm run lint\nif [ -n \"$CI\" ]; then\n  npm test\nfi\n", flow: ci("npm run lint"), says: []string{".husky/pre-push is read only up to its line"}, not: []string{`"npm run lint"`, `"fi"`}},
		"a hook that is no shell":     {file: husky, text: "#!node\nrun()\n", flow: ci("npm test"), says: []string{".husky/pre-push is not read: it is no shell script"}},
		"a hook with CRLF":            {file: husky, text: "npm test\r\n", flow: ci("npm test"), says: []string{"save it with LF line ends"}},
	} {
		repo := fstest.MapFS{"package.json": {Data: []byte("{}")}}
		if c.file != "" {
			repo[c.file] = &fstest.MapFile{Data: []byte(c.text)}
		}
		if c.flow != "" {
			repo[".github/workflows/ci.yml"] = &fstest.MapFile{Data: []byte(c.flow)}
		}
		if got := pushRows(t, repo, tiers, nil); len(c.says) == 0 && len(got) != 0 || len(c.says) != 0 && !oneThatSays(got, c.says, c.not) {
			t.Errorf("%s: rows %q, want one with %q and without %q", name, got, c.says, c.not)
		}
	}
	husks := fstest.MapFS{husky: {Data: []byte("npm test\n")}}
	if got := pushRows(t, husks, tiers, nil); len(got) != 0 {
		t.Errorf("a tree with no package.json: rows %q, want none", got)
	}
	husks["package.json"], husks["go.mod"] = &fstest.MapFile{Data: []byte("{}")}, &fstest.MapFile{Data: []byte("module x\n")}
	if got := pushRows(t, husks, tiers, nil); len(got) != 0 {
		t.Errorf("a tree the table is in play in: rows %q, want none", got)
	}
}

// pushRows is the rows on the pre-push hook of repo. Such a tree has no finding
// unless the table is in play in it.
func pushRows(t *testing.T, repo fstest.MapFS, tiers audit.Tiers, names *format.Names) []string {
	t.Helper()
	res := audit.CheckTiers(audit.TierInput{
		Repo: repo, Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}}, Tiers: tiers,
		CI: ciRuns(ShippedWords().read, repo, names, nil), PushHook: pushHook(repo, names),
	})
	if _, goes := repo["go.mod"]; !goes && len(res.Findings) != 0 {
		t.Errorf("findings = %+v, want none", res.Findings)
	}
	var out []string
	for _, n := range res.NotChecked {
		if strings.HasPrefix(n.Why, "whether a CI job runs what the pre-push hook runs") {
			out = append(out, n.Why)
		}
	}
	return out
}

// oneThatSays is whether got is one row that holds each of says and none of not.
func oneThatSays(got, says, not []string) bool {
	if len(got) != 1 || !strings.HasSuffix(got[0], "; a check that .gragas/checks.json wires to a CI job is judged there") {
		return false
	}
	for _, s := range says {
		if !strings.Contains(got[0], s) {
			return false
		}
	}
	for _, s := range not {
		if strings.Contains(got[0], s) {
			return false
		}
	}
	return true
}

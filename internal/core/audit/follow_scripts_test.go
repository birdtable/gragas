package audit_test

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// ownScripts is what the own-scripts rule says of a project of files: the
// number of findings and whether it is not judged.
func ownScripts(files map[string]string) (red int, open bool) {
	found, rows := ownScriptsSaid(files)
	return len(found), len(rows) > 0
}

// ownScriptsSaid is the findings and rows themselves.
func ownScriptsSaid(files map[string]string) ([]audit.Finding, []audit.NotChecked) {
	read := func(name string) (string, error) {
		if text, ok := files[name]; ok {
			return text, nil
		}
		return "", fs.ErrNotExist
	}
	tracked := slices.Collect(maps.Keys(files))
	gates, lost := audit.GateTexts(tracked, read, interpreters())
	makes := func(name string) (string, []string, []string, string) {
		recipe, ok := files["Makefile"]
		if !ok || name != "check" {
			return "", nil, nil, "there is no make target " + name
		}
		return "Makefile", nil, strings.Split(strings.TrimSpace(strings.TrimPrefix(recipe, "check:\n")), "\n"), ""
	}
	followed := audit.Follow(audit.FollowInput{Gates: gates, Read: read, Interpreters: interpreters(), Target: audit.GateTargets(audit.TierInput{}, makes)})
	followed.Lost = append(followed.Lost, lost...)
	return audit.CheckOwnScripts(audit.RepoRules{audit.KeyOwnScripts: "a.b.1"}, []string{"eslint", "biome"}, tracked, read, gates, followed)
}

const sh = "#!sh\necho ok\n"

// pushed is a project with a shell and a JavaScript script and a push hook.
func pushed(hook string, more ...string) map[string]string {
	files := map[string]string{"tools/leak.sh": sh, "tools/count.mjs": "1\n", "hooks/pre-push": "#!sh\nset -eu\n" + hook + "\n"}
	for i := 0; i+1 < len(more); i += 2 {
		files[more[i]] = more[i+1]
	}
	return files
}

func TestThePushHookIsAskedForALintAndATestOfTheScripts(t *testing.T) {
	t.Parallel()
	const all = "shellcheck tools/leak.sh\nnode --check tools/count.mjs\nnode --test"
	for name, c := range map[string]struct {
		files map[string]string
		red   int
		open  bool
	}{
		"all three": {pushed(all), 0, false},
		"npx":       {pushed("npx shellcheck tools/*.sh\nnpx eslint tools\nnpx vitest run"), 0, false},
		// under set -e a failed left side of && does not stop the shell
		"left of &&":                {pushed("shellcheck tools/*.sh && npx eslint tools\nnpx vitest run"), 0, true},
		"&& as the last command":    {pushed("npx vitest run\nshellcheck tools/*.sh && npx eslint tools"), 0, false},
		"make":                      {pushed("exec make check", "Makefile", "check:\n\t"+strings.ReplaceAll(all, "\n", "\n\t")+"\n"), 0, false},
		"npm run":                   {pushed("npm run gate", "package.json", `{"scripts":{"gate":"shellcheck tools/leak.sh && eslint . && node --test"}}`), 0, false},
		"nothing":                   {pushed("echo ok"), 3, false},
		"no test":                   {pushed("shellcheck tools/leak.sh\neslint ."), 1, false},
		"go test runs no js":        {pushed("shellcheck tools/leak.sh\neslint .\ngo test ./a"), 1, false},
		"versions":                  {pushed("shellcheck --version\neslint --version\nnode --test"), 2, false},
		"names only":                {pushed("command -v shellcheck\ncat tools/leak.sh\neslint .\nnode --test"), 1, false},
		"swallowed":                 {pushed("shellcheck tools/leak.sh || true\neslint .\nnode --test"), 0, true},
		"swallowed and called":      {pushed("shellcheck tools/leak.sh || true\n" + all), 0, false},
		"a target not there":        {pushed("make check"), 0, true},
		"a file not there":          {pushed("./bin/gate"), 0, true},
		"a variable":                {pushed("$CHECK"), 0, true},
		"an interpreter":            {pushed("node tools/count.mjs"), 0, true},
		"find -exec":                {pushed("find . -name '*.sh' -exec shellcheck {} +\neslint .\nnode --test"), 0, true},
		"docker":                    {pushed("docker run x shellcheck a.sh"), 0, true},
		"turbo lint":                {pushed("turbo run test lint"), 0, true},
		"bun":                       {pushed("bun run gate"), 0, true},
		"no script":                 {map[string]string{"a.go": "package a\n"}, 0, false},
		"scripts of tests":          {map[string]string{"test/a.sh": sh, "pairs/b.mjs": "1", "vendor/c.sh": sh}, 0, false},
		"configs and typescript":    {map[string]string{"eslint.config.mjs": "1", "a/vite.config.cjs": "1", "a.ts": "1"}, 0, false},
		"only the hooks":            {map[string]string{"hooks/pre-push": sh, ".githooks/x.sh": sh}, 0, false},
		"a test file":               {map[string]string{"a.sh": sh, "a-test.sh": sh, "hooks/pre-push": "#!sh\nset -e\nshellcheck a.sh\nsh a-test.sh\n"}, 0, false},
		"shell with go test":        {map[string]string{"a.sh": sh, "hooks/pre-push": "#!sh\nset -e\nshellcheck a.sh\ngo test ./a\n"}, 0, false},
		"no hook":                   {map[string]string{"a.sh": sh}, 1, false},
		"commit hook only":          {map[string]string{"a.sh": sh, "hooks/pre-commit": "#!sh\nset -e\nshellcheck a.sh\nnode --test\n"}, 1, false},
		"workflow only":             {map[string]string{"a.sh": sh, ".github/workflows/c.yml": "jobs:\n  t:\n    steps:\n      - run: shellcheck a.sh\n"}, 1, false},
		"lefthook jobs":             {map[string]string{"a.sh": sh, "lefthook.yml": "pre-push:\n  jobs:\n    - run: shellcheck a.sh\n    - run: node --test\n"}, 0, false},
		"pre-commit sets the hooks": {map[string]string{"a.sh": sh, ".pre-commit-config.yaml": "repos: []\n"}, 0, true},
		"husky sets the hooks":      {map[string]string{"a.sh": sh, "package.json": `{"devDependencies":{"husky":"9"}}`}, 0, true},
	} {
		if red, open := ownScripts(c.files); red != c.red || open != c.open {
			t.Errorf("%s: %d findings, not judged %v, want %d and %v", name, red, open, c.red, c.open)
		}
	}
}

func TestACommandWhoseFailingStopsNothingIsSaidWithWhatToWrite(t *testing.T) {
	t.Parallel()
	_, rows := ownScriptsSaid(pushed("shellcheck tools/*.sh && npx eslint tools\nnpx vitest run"))
	if len(rows) != 1 || !strings.Contains(rows[0].Why, "write it on a line of its own") {
		t.Errorf("rows %v", rows)
	}
}

package audit_test

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// judged is what the three test rules say of the gates of files: the keys
// found, and the keys not judged.
func judged(files map[string]string) (red, open []string) {
	read := func(name string) (string, error) {
		if text, ok := files[name]; ok {
			return text, nil
		}
		return "", fs.ErrNotExist
	}
	var tracked []string
	for p := range files {
		tracked = append(tracked, p)
	}
	gates, lost := audit.GateTexts(tracked, read, interpreters())
	followed := audit.Follow(audit.FollowInput{Gates: gates, Read: read, Interpreters: interpreters(), Target: func(tool, name string) (audit.Target, string) {
		return audit.Target{}, "there is no " + tool + " target " + name
	}})
	followed.Lost = append(followed.Lost, lost...)
	rules := audit.RepoRules{audit.KeyCached: "a.b.1", audit.KeySelected: "a.b.2", audit.KeyGolden: "a.b.3"}
	found, rows := audit.CheckTestSteps(rules, followed)
	for _, f := range found {
		red = append(red, f.Key)
	}
	for _, r := range rows {
		open = append(open, r.Tool)
	}
	slices.Sort(red)
	return slices.Compact(red), open
}

func TestAGateStepThatWritesGoldenFilesIsFound(t *testing.T) {
	t.Parallel()
	for line, red := range map[string]bool{
		"go test -count=1 ./...": false,
		"vitest run":             false,
		"playwright test --update-snapshots=none":  false,
		"playwright test --update-snapshots=false": false,
		"mocha -u tdd":                           false,
		"git diff --exit-code -u":                false,
		"pip install -U pytest":                  false,
		"echo go test -update":                   false,
		"UPDATE_GOLDEN=0 go test -count=1 ./...": false,
		"UPDATE_OTHER=1 go test -count=1 ./...":  false,
		"mocha --update":                         true,
		"go test ./... -update":                  true,
		"go test ./... --update-golden":          true,
		"UPDATE_GOLDEN=1 go test ./...":          true,
		"UPDATE_SNAPSHOTS=1 npx vitest run":      true,
		"vitest run -u":                          true,
		"playwright test --update-snapshots":     true,
		"npx jest --ci=false --updateSnapshot":   true,
		"pnpm exec jest -u":                      true,
	} {
		found, _ := judged(map[string]string{".github/workflows/ci.yml": "jobs:\n  t:\n    steps:\n      - run: " + line + "\n"})
		if got := slices.Contains(found, audit.KeyGolden); got != red {
			t.Errorf("%q: golden found %v, want %v", line, got, red)
		}
	}
}

func TestAGateStepThatTakesACachedAnswerIsFound(t *testing.T) {
	t.Parallel()
	for line, red := range map[string]bool{
		"go test -count=1 ./...":                false,
		"go test -count 3 ./...":                false,
		"go test -fuzz=FuzzX ./p":               false,
		"go test -run=^$ -bench=. ./p":          false,
		"GOFLAGS=-count=1 go test ./...":        false,
		"vitest run":                            false,
		"turbo run test --force":                false,
		"turbo run test --force=true":           false,
		"TURBO_FORCE=true turbo run test":       false,
		"nx run-many -t test --skip-nx-cache":   false,
		"nx e2e app --skipNxCache":              false,
		"NX_SKIP_NX_CACHE=true nx run app:test": false,
		"go test ./...":                         true,
		"go test -count=0 ./...":                true,
		"turbo run test":                        true,
		"turbo run test --force=false":          true,
		"TURBO_FORCE=false turbo run test":      true,
		"nx run-many --target=build,test":       true,
		"nx e2e app":                            true,
		"nx run app:test":                       true,
		"nx run-many -t test":                   true,
	} {
		found, _ := judged(map[string]string{"hooks/pre-push": "#!sh\n" + line + "\n"})
		if got := slices.Contains(found, audit.KeyCached); got != red {
			t.Errorf("%q: cached found %v, want %v", line, got, red)
		}
	}
}

func TestAGateStepThatLeavesTestsOutIsFound(t *testing.T) {
	t.Parallel()
	for hook, red := range map[string]bool{
		"go test -count=1 ./...":                                  false,
		"go test -count=1 ./...\ngo test -count=1 -run TestX ./p": false,
		"go test -count=1 -run=^$ -fuzz=FuzzX ./p":                false,
		"go test -count=1 -run TestX ./p":                         true,
		"GOFLAGS=-skip=TestX go test -count=1 ./...":              true,
		"export GOFLAGS=-run=TestX\ngo test -count=1 ./...":       true,
		"GOFLAGS=-mod=readonly go test -count=1 ./...":            false,
		"go test -count=1 -skip TestX ./...":                      true,
		"go test -count=1 ./p\ngo test -count=1 -run TestX ./q":   true,
		"vitest run --changed":                                    true,
		"jest --onlyChanged":                                      true,
		"jest -o":                                                 true,
		"jest --findRelatedTests a.ts":                            true,
		"playwright test --only-changed":                          true,
		"nx affected -t test":                                     true,
		"turbo run build --filter=e2e\ngo test -count=1 ./...":    false,
		"nx build e2e\ngo test -count=1 ./...":                    false,
	} {
		found, _ := judged(map[string]string{"hooks/pre-push": "#!sh\nset -e\n" + hook + "\n"})
		if got := slices.Contains(found, audit.KeySelected); got != red {
			t.Errorf("%q: selected found %v, want %v", hook, got, red)
		}
	}
}

func TestWhatTheTestRulesDoNotSeeIsNotJudged(t *testing.T) {
	t.Parallel()
	all := []string{"gragas cached-tests", "gragas selected-tests", "gragas golden-written"}
	for name, files := range map[string]map[string]string{
		"no gate":                       {"a.go": "package a\n"},
		"no test run":                   {"hooks/pre-push": "#!sh\ngolangci-lint run\n"},
		"a file not there":              {"hooks/pre-push": "#!sh\n./missing-tool\n"},
		"compiled, not run":             {"hooks/pre-push": "#!sh\ngo test -c ./p\n"},
		"a run and a step not followed": {"hooks/pre-push": "#!sh\nset -e\ngo test -count=1 ./...\n./missing-tool\n"},
		"reusable workflow":             {".github/workflows/ci.yml": "jobs:\n  t:\n    uses: o/r/.github/workflows/x.yml@v1\n"},
	} {
		if red, open := judged(files); len(red) != 0 || !slices.Equal(open, all) {
			t.Errorf("%s: found %q, not judged %q", name, red, open)
		}
	}
}

func TestACommitHookMayTakeACachedAnswer(t *testing.T) {
	t.Parallel()
	good := map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    t: {run: go test ./...}\npre-push:\n  commands:\n    t: {run: go test -count=1 ./...}\n"}
	if red, open := judged(good); len(red) != 0 || len(open) != 0 {
		t.Errorf("found %q, not judged %q", red, open)
	}
	bad := map[string]string{"lefthook.yml": "pre-commit:\n  commands:\n    t: {run: echo}\npre-push:\n  commands:\n    t: {run: go test ./...}\n"}
	if red, _ := judged(bad); !slices.Equal(red, []string{audit.KeyCached}) {
		t.Errorf("found %q", red)
	}
	env := map[string]string{".github/workflows/ci.yml": "env:\n  TURBO_FORCE: true\njobs:\n  t:\n    steps:\n      - run: turbo run test\n"}
	if red, open := judged(env); len(red) != 0 || len(open) != 0 {
		t.Errorf("workflow env: found %q, not judged %q", red, open)
	}
}

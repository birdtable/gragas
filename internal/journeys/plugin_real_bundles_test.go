package journeys

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// TestTheInstallLegsPluginIsAddedAndApprovedAtItsDigest: the install leg
// (.github/scripts/install-leg.sh) adds the golangci-lint folder of the
// version tools.yaml pins, approves it by the pinned digest, and ends on a
// green check over a small project with a .golangci.yml of its own. The
// config check judges is that file: with govet, the rule's entry, off in it,
// check ends with findings. No linter is installed: check starts none
// (TestCheckStartsNoLinter). Risk: a change to that folder that nothing names
// until a release's run.
func TestTheInstallLegsPluginIsAddedAndApprovedAtItsDigest(t *testing.T) {
	t.Parallel()
	tools := read(t, moduleRoot(), "tools.yaml")
	pins := regexp.MustCompile(`(?m)^  golangci-lint@([0-9.]+): \{.* digest: "(sha256:[0-9a-f]{64})"\}`).FindAllStringSubmatch(tools, -1)
	if len(pins) != 1 {
		t.Fatalf("tools.yaml pins %d golangci-lint plugins, want 1", len(pins))
	}
	version, digest := pins[0][1], pins[0][2]
	env := ruleEnv(t)
	// The plugin is added where check reads it, in the project, as the leg's
	// cd does. The leg's settings name its linter under tool-paths; here a
	// stand-in, which check does not start.
	project := installLegsProject(t, env)
	linter := fake.Program(t, filestest.Private(t), auditLinter, fake.Exit(0))
	filestest.WriteFile(t, env["GRAGAS_CONFIG"], []byte(read(t, filepath.Dir(env["GRAGAS_CONFIG"]), filepath.Base(env["GRAGAS_CONFIG"]))+
		"tool-paths:\n  "+strconv.Quote(rootName(t, project))+":\n    "+auditLinter+"@"+auditVersion+": "+strconv.Quote(linter)+"\n"))
	for _, args := range [][]string{
		{"plugin", "add", filepath.Join(moduleRoot(), "plugins", "golangci-lint", version), "--apply"},
		{"plugin", "approve", "golangci-lint@" + version, "--digest", digest, "--apply"},
	} {
		if r := run(t, project, env, args...); r.code != 0 {
			t.Fatalf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}

	if r := run(t, project, env, "check"); r.code != 0 {
		t.Fatalf("check, govet on in the project's .golangci.yml: exit %d, want 0\n%s%s", r.code, r.stdout, r.stderr)
	}
	put(t, project, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n"})
	if r := run(t, project, env, "check"); r.code != 1 || !strings.Contains(r.stdout+r.stderr, "govet") {
		t.Fatalf("check, govet off in the project's .golangci.yml: exit %d, want 1 (findings), naming govet\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// installLegsProject is the project the install leg checks, in a new
// repository: a pin to a book beside it of one rule bound to govet, a
// .golangci.yml and a module of one file.
func installLegsProject(t *testing.T, env map[string]string) string {
	t.Helper()
	dir := filestest.Private(t)
	put(t, dir, map[string]string{
		".gragas/pin.json": `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n",
		"book/rulebook.yaml": `format: 3
name: example
version: 1.0.0
kind: base
licences:
  rules: CC-BY-4.0
language: en
owners: [team-a]
governance:
  contribution: open
  decision_required: false
  trial_releases: 1
  review_days: 30
`,
		"book/structure.yaml": `format: 3
layers:
  - slug: language
    name: Language
    parts:
      - slug: go
        name: Go
        concerns:
          - slug: errors
            name: Errors
kinds: []
`,
		"book/sources.yaml": `format: 3
sources:
  - slug: effective-go
    kind: guide
    title: Effective Go
    locator: https://go.dev/doc/effective_go
    attribution: The Go authors
    verified: "2026-11-01"
`,
		"book/language/go/rules/errors.yaml": `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Run go vet.
    strength: must
    status: active
    origin: authored
    sources:
      - {ref: effective-go, backs: rule}
    bindings:
      - {tool: golangci-lint, target: config, key: govet, severity: error, rung: 0, run_point: push}
`,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: standard\n",
		"go.mod":        "module example.test/project\n\ngo 1.25\n",
		"project.go":    "package project\n\n// Answer is the answer.\nconst Answer = 42\n",
	})
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	return dir
}

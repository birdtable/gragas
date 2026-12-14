package gate_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/gate"
)

const pathRules = `format: 3
part: go
concern: style
rules:
  - id: go.style.1
    statement: Names are short.
    strength: must
    status: active
    scope:
      paths: ["**/*.go", "go.mod", "docs/**", "**"]
  - id: go.style.2
    statement: Comments say why.
    strength: should
    status: active
    scope:
      paths: ["*.go", "*/x.go", "**.md"]
  - id: go.style.3
    statement: No scope.
    strength: may
    status: active
`

// TestAPathMatcherThatStartsWithAStarButNotTwoStarsAndASlashIsRefused: a
// scope.paths entry such as *.go holds a root file alone, so the gate names it
// with its rule and line and says what to write; **/*.go, a literal root file,
// docs/** and ** are held as they are. Planted: *.go in the rulebook (the
// first run, red, before the check read scope.paths).
func TestAPathMatcherThatStartsWithAStarButNotTwoStarsAndASlashIsRefused(t *testing.T) {
	t.Parallel()
	rules, err := gate.ReadRules(book(map[string]string{"base/go/rules/style.yaml": pathRules}))
	if err != nil {
		t.Fatal(err)
	}
	got := gate.PathMatchers(rules)
	if len(got) != 3 {
		t.Fatalf("findings = %q, want the three of go.style.2", got)
	}
	for i, want := range []string{`go.style.2: scope.paths "*.go" starts with * but not **/`, `scope.paths "*/x.go"`, `scope.paths "**.md"`} {
		if !strings.Contains(got[i], want) || !strings.Contains(got[i], "base/go/rules/style.yaml:") {
			t.Errorf("finding %d = %q, want %q with the file and line", i, got[i], want)
		}
	}
}

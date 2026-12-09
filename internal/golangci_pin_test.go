package internal

import (
	"regexp"
	"strings"
	"testing"
)

// The golangci-lint version is written twice: tools.yaml's row, which task tools
// fetches, and tools/golangci-lint.mod, which the shared static job's
// `go tool -modfile` reads, so a bump of one that leaves the other behind would
// lint in CI with a different golangci-lint than the gate does. This test holds
// the two equal, and the module file to the tool it names.

var (
	golangciRowVersion = regexp.MustCompile(`(?m)^  - id: golangci-lint\n(?:    .*\n)*?    version: (\S+)\n`)
	golangciModRequire = regexp.MustCompile(`(?m)^[ \t]*github\.com/golangci/golangci-lint/v2 v(\S+)`)
	golangciModTool    = regexp.MustCompile(`(?m)^tool github\.com/golangci/golangci-lint/v2/cmd/golangci-lint$`)
)

// golangciPinProblems is what is wrong with the two pins, given tools.yaml's text and
// tools/golangci-lint.mod's.
func golangciPinProblems(toolsYAML, mod string) []string {
	var out []string
	row := golangciRowVersion.FindStringSubmatch(toolsYAML)
	req := golangciModRequire.FindStringSubmatch(mod)
	if row == nil {
		out = append(out, "tools.yaml has no golangci-lint row with a version")
	}
	if req == nil {
		out = append(out, "tools/golangci-lint.mod has no require of github.com/golangci/golangci-lint/v2")
	}
	if !golangciModTool.MatchString(mod) {
		out = append(out, "tools/golangci-lint.mod does not list github.com/golangci/golangci-lint/v2/cmd/golangci-lint as its tool")
	}
	if row != nil && req != nil && row[1] != req[1] {
		out = append(out, "tools.yaml pins golangci-lint "+row[1]+" and tools/golangci-lint.mod requires "+req[1]+": the two differ")
	}
	return out
}

func TestTheGolangciLintVersionIsWrittenOnceInEachPlaceAndEqual(t *testing.T) {
	t.Parallel()
	yaml, mod := read(t, "tools.yaml"), read(t, "tools/golangci-lint.mod")
	if p := golangciPinProblems(yaml, mod); len(p) > 0 {
		t.Fatalf("golangci-lint's pins:\n%s", strings.Join(p, "\n"))
	}
	for claim, c := range map[string]struct{ yaml, mod, says string }{
		"the row moves":    {regexp.MustCompile(`(?m)^(    version: )2\.15\.0$`).ReplaceAllString(yaml, "${1}2.15.1"), mod, "the two differ"},
		"the module moves": {yaml, golangciModRequire.ReplaceAllString(mod, "\tgithub.com/golangci/golangci-lint/v2 v2.14.0"), "the two differ"},
		"no tool":          {yaml, golangciModTool.ReplaceAllString(mod, ""), "as its tool"},
		"no require":       {yaml, golangciModRequire.ReplaceAllString(mod, ""), "has no require"},
	} {
		if c.yaml == yaml && c.mod == mod {
			t.Fatalf("%s: the plant changed nothing", claim)
		}
		if got := strings.Join(golangciPinProblems(c.yaml, c.mod), "\n"); !strings.Contains(got, c.says) {
			t.Errorf("%s: want a problem saying %q, got:\n%s", claim, c.says, got)
		}
	}
}

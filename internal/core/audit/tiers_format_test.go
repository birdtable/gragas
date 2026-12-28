package audit

import (
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// formatInput is a repository whose pre-commit tier runs the one command.
func formatInput(cmd string) TierInput {
	return TierInput{
		Repo:    fstest.MapFS{"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  pre-commit:\n    cmds:\n      - " + strconv.Quote(cmd) + "\n")}},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers: Tiers{
			Tiers: []Tier{{Name: "pre-commit", Members: []Member{{ID: "format", Rule: "t.3", Any: []string{"gofmt", "golangci-lint fmt"}, Unformatted: &Unformatted{
				Fix: `write golangci-lint fmt --diff, or test what gofmt -l prints, as out="$(gofmt -l .)" && test -z "$out"`,
				Formatters: []Formatter{
					{Program: "gofmt", Diffs: []string{"d"}, Writes: []string{"w"}, Lists: "l", Since: "Go 1.26", NeedsPath: true},
					{Program: "golangci-lint", Command: "fmt", Diffs: []string{"diff", "d", "diff-colored"}},
				},
			}}}}},
			Rules: TierRules{Tier: "t.1", Runs: "t.2"},
		},
	}
}

// formatIn reads a tier whose one command is cmd and says what became of the
// format member: held, a finding, or not checked.
func formatIn(t *testing.T, cmd string) string {
	t.Helper()
	res := CheckTiers(formatInput(cmd))
	for _, f := range res.Findings {
		if f.Rule == "t.3" {
			if !strings.Contains(f.Missing, "golangci-lint fmt --diff") || !strings.Contains(f.Missing, `out="$(gofmt -l .)" && test -z "$out"`) {
				t.Errorf("%q: the finding names neither form that works: %s", cmd, f.Missing)
			}
			return "finding"
		}
	}
	for _, n := range res.NotChecked {
		if strings.Contains(n.Why, "format member") {
			return "not checked"
		}
	}
	return "held"
}

// Only a command that ends red on an unformatted file holds the format member.
// One that cannot is a finding, and one that is not read is said, never held.
func TestOnlyACommandThatEndsRedHoldsTheFormatMember(t *testing.T) {
	t.Parallel()
	for cmd, want := range map[string]string{
		"golangci-lint fmt --diff ./...":            "held",
		".tools/bin/golangci-lint{{exeExt}} fmt -d": "held",
		"go tool golangci-lint fmt --diff-colored":  "held",
		"gofmt -d .":                                         "not checked",
		"go run cmd/gofmt -l -d .":                           "not checked",
		`test -z "$(gofmt -l .)"`:                            "held",
		`[ -z "$(go run cmd/gofmt -l .)" ]`:                  "held",
		`test -z "$(gofmt -l .)" || exit 1`:                  "held",
		`test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }`: "held",
		"out=$(gofmt -l .)\ntest -z \"$out\"":                "held",
		"out=\"$(gofmt -l .)\" || exit 1\n[ -z \"${out}\" ]": "held",
		"gofmt -l .":                                 "finding",
		"gofmt .":                                    "finding",
		"gofmt -w .":                                 "finding",
		"gofmt -l -w .":                              "finding",
		"golangci-lint fmt ./...":                    "finding",
		"gofmt -l . | tee fmt.log":                   "not checked",
		"golangci-lint fmt --diff || true":           "finding",
		"gofmt -d . || echo unformatted":             "finding",
		`test -z "$(gofmt -l .)" || true`:            "finding",
		"set +e\ngofmt -d .\necho done":              "not checked",
		`if [ -n "$(gofmt -l .)" ]; then exit 1; fi`: "not checked",
		"! gofmt -l . | grep .":                      "not checked",
		"gofmt -l . | xargs -r false":                "not checked",
		"gofmt {{.FLAGS}} .":                         "not checked",
		"out=$(gofmt -l .)\necho \"$out\"":           "not checked",
		"echo gofmt":                                 "not checked",
		"gofmt -l .\ngolangci-lint fmt --diff":       "held",
		"out=$(gofmt -l .)\nwhile read -r f; do bad=1; done <<E\nE\n": "not checked",
		"gofmt -l . | tee": "finding",
		"gofmt -l . >unformatted.txt\ntest ! -s unformatted.txt":    "not checked",
		"gofmt -l . | cat >fmt.log":                                 "not checked",
		"test -z \"$(gofmt -l . >fmt.log)\"":                        "not checked",
		"out=$(gofmt -l . >fmt.log)\ntest -z \"$out\"":              "not checked",
		"test -z \"$(gofmt -l . 2>&1)\"":                            "held",
		"out=$(gofmt -l .)\ntest -z \"${out}\"":                     "held",
		"out=$(gofmt -l .)\nout=\"\"\ntest -z \"$out\"":             "not checked",
		"out=$(gofmt -l .)\nread -r out\ntest -z \"$out\"":          "not checked",
		"out=$(gofmt -l .)\nunset out\ntest -z \"$out\"":            "not checked",
		"out=$(gofmt -l .)\nexport out=\ntest -z \"$out\"":          "not checked",
		"f() { local out; }\nout=$(gofmt -l .)\ntest -z \"$out\"":   "not checked",
		"out=$(gofmt -l .)\neval \"$RESET\"\ntest -z \"$out\"":      "not checked",
		"out=$(gofmt -l .)\ntest -z \"${out:+}\"":                   "not checked",
		"out=$(gofmt -l .)\ntest -z \"${out%%*}\"":                  "not checked",
		"test -z \"$(gofmt -l)\"":                                   "not checked",
		"gofmt -d":                                                  "not checked",
		"gofmt -l <made-up.go":                                      "not checked",
		"golangci-lint fmt --diff --help":                           "not checked",
		"gofmt -h -l .":                                             "not checked",
		"trap \"exit 0\" EXIT\ngolangci-lint fmt --diff":            "not checked",
		"golangci-lint() { true; }\ngolangci-lint fmt --diff":       "not checked",
		"golangci-lint fmt --diff || { exit 0; exit 1; }":           "not checked",
		"golangci-lint fmt --diff || { echo unformatted; exit 1; }": "held",
		"golangci-lint fmt --diff=true":                             "not checked",
		"golangci-lint fmt --diff=false":                            "not checked",
		"gofmt -d=true .":                                           "not checked",
		"gofmt -l=true .":                                           "not checked",
		"gofmt -d -w .":                                             "finding",
		"gofmt -d . || true":                                        "finding",
	} {
		if got := formatIn(t, cmd); got != want {
			t.Errorf("%q: %s, want %s", cmd, got, want)
		}
	}
}

// The lines that quote a command quote none of what is not to be shown.
func TestTheFormatLinesShowNoCommandThatMayNotBeShown(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{
		"X_TOKEN=made-up gofmt -l . | xargs -r false",
		"gofmt -d . || echo --password=made-up",
		"golangci-lint fmt --diff || echo adopter-made-up",
		"gofmt -d made-up",
	} {
		in := formatInput(cmd)
		in.Say = func(string) string { return "" }
		res := CheckTiers(in)
		var said []string
		for _, f := range res.Findings {
			if f.Rule == "t.3" {
				said = append(said, f.Missing)
			}
		}
		for _, n := range res.NotChecked {
			if strings.Contains(n.Why, "format member") {
				said = append(said, n.Why)
			}
		}
		if all := strings.Join(said, "\n"); strings.Contains(all, "made-up") {
			t.Errorf("%q: the command is shown: %s", cmd, all)
		}
	}
}

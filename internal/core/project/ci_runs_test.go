package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestACIStepThatRunsInMoreCasesHoldsItsLine: a step's if that only adds cases
// is no condition; every other if, and any if of a job, is one.
// Risk: a skipped step reads as a check that ran.
func TestACIStepThatRunsInMoreCasesHoldsItsLine(t *testing.T) {
	t.Parallel()
	const head = "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n"
	step := func(cond string) string {
		return head + "    steps:\n      - if: " + cond + "\n        run: gragas check\n"
	}
	for name, c := range map[string]struct {
		text string
		held bool
	}{
		"not cancelled":         {step("${{ !cancelled() }}"), true},
		"not cancelled, quoted": {step("'!cancelled()'"), true},
		"always":                {step("always()"), true},
		"always, braced":        {step("${{ always() }}"), true},
		"and something":         {step("${{ !cancelled() && github.ref == 'x' }}"), false},
		"success or":            {step("success() || true"), false},
		"never":                 {step("false"), false},
		"of the job":            {head + "    if: ${{ !cancelled() }}\n    steps:\n      - run: gragas check\n", false},
		"always on the job":     {head + "    if: always()\n    steps:\n      - run: gragas check\n", false},
		"of a job it needs":     {head + "    needs: b\n    steps:\n      - run: gragas check\n  b:\n    if: always()\n    runs-on: ubuntu-latest\n    steps:\n      - run: make\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := project.ReadCIRun("ci.yml", []byte(c.text), "gragas check", "."); got.Held != c.held {
				t.Errorf("%+v, want held %t", got, c.held)
			}
		})
	}
}

// TestACIStepHoldsItsLineOnlyInTheProjectsFolder: a project below the root has
// to be checked there, and one at the root at the root.
// Risk: a check of another folder reads as the project's.
func TestACIStepHoldsItsLineOnlyInTheProjectsFolder(t *testing.T) {
	t.Parallel()
	const head = "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n"
	step := func(dir string) string {
		return head + "    steps:\n      - run: gragas check\n        working-directory: " + dir + "\n"
	}
	bare := head + "    steps:\n      - run: gragas check\n"
	defaults := head + "    defaults:\n      run:\n        working-directory: svc/a\n    steps:\n      - run: gragas check\n"
	for name, c := range map[string]struct {
		text, folder string
		held         bool
	}{
		"its folder":                {step("svc/a"), "svc/a", true},
		"its folder, dotted":        {step("./svc/a/"), "svc/a", true},
		"its folder by default":     {defaults, "svc/a", true},
		"another folder":            {step("svc/b"), "svc/a", false},
		"an expression":             {step("${{ matrix.dir }}"), "svc/a", false},
		"no folder named":           {bare, "svc/a", false},
		"the root named":            {step("."), ".", true},
		"the root unnamed":          {bare, ".", true},
		"below a root project":      {step("svc/a"), ".", false},
		"a number":                  {step("2024"), ".", false},
		"a list":                    {step("[svc]"), ".", false},
		"a cd before the line":      {head + "    steps:\n      - run: |\n          cd sub\n          gragas check\n", ".", false},
		"the step's over a default": {defaults + "        working-directory: svc/b\n", "svc/a", false},
		"the step's, default other": {strings.Replace(defaults, "svc/a", "svc/b", 1) + "        working-directory: svc/a\n", "svc/a", true},
		"an empty name":             {step(`""`), ".", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := project.ReadCIRun("ci.yml", []byte(c.text), "gragas check", c.folder); got.Held != c.held {
				t.Errorf("%+v, want held %t", got, c.held)
			}
		})
	}
}

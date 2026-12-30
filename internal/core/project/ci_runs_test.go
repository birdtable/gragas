package project_test

import (
	"strings"
	"testing"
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
		"a rulebook folder":     {head + "    steps:\n      - run: gragas check --try-rulebook x\n", false},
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
			if got := ciWords(t).ReadCIRun("ci.yml", []byte(c.text), "gragas check", "."); got.Held != c.held {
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
			if got := ciWords(t).ReadCIRun("ci.yml", []byte(c.text), "gragas check", c.folder); got.Held != c.held {
				t.Errorf("%+v, want held %t", got, c.held)
			}
		})
	}
}

// TestACheckWithoutTheCIOptionIsFoundWithItsLine: a call of gragas check that
// leaves --ci out is named by its line, whatever starts its job and whatever
// comes before the call; one with the option, and a text that only names it,
// is none; one gragas cannot judge is said to be that.
//
// Risk: a CI job that passes with no rule checked is not seen, or a project
// whose CI is right is told it is not.
func TestACheckWithoutTheCIOptionIsFoundWithItsLine(t *testing.T) {
	t.Parallel()
	const head = "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n"
	run := func(text string) string { return head + "      - run: " + text + "\n" }
	for name, c := range map[string]struct {
		text     string
		plain    int
		unjudged bool
	}{
		"plain":                        {run("gragas check"), 6, false},
		"with the option":              {run("gragas check --ci"), 0, false},
		"with it and another":          {run("gragas check --json --ci"), 0, false},
		"with another alone":           {run("gragas check --json"), 6, false},
		"the second line of a block":   {run("|\n          gragas check --ci\n          gragas check"), 8, false},
		"spread over two lines":        {run("|\n          gragas check \\\n            --ci"), 0, false},
		"after another command":        {run("make && gragas check || true"), 6, false},
		"in a condition":               {run("|\n          if ! gragas check; then exit 1; fi"), 7, false},
		"by its path":                  {run("'\"$RUNNER_TEMP/bin/gragas\" check'"), 6, false},
		"by a variable":                {run("$GRAGAS_BIN check"), 6, false},
		"through a package manager":    {run("npx gragas check"), 6, false},
		"of a package it names":        {run("npx -p gragas gragas check"), 6, false},
		"of one, with the option":      {run("npx -p gragas gragas check --ci"), 0, false},
		"in an image of its name":      {run("docker run --rm gragas gragas check"), 6, false},
		"in a workspace of its name":   {run("pnpm --filter gragas exec gragas check"), 6, false},
		"with the option off":          {run("gragas check --ci=false"), 6, false},
		"with the option filled in":    {run("gragas check --ci=${{ inputs.ci }}"), 0, true},
		"with the option as true":      {run("gragas check --ci=true"), 0, false},
		"with one that begins like it": {run("gragas check --cite"), 6, false},
		"after an option of gragas":    {run("gragas --config a.yaml check"), 6, false},
		"another command of gragas":    {run("gragas fetch --apply"), 0, false},
		"another word after check":     {run("gragas check-all"), 0, false},
		"a comment":                    {run("|\n          # gragas check\n          make"), 0, false},
		"only printed":                 {run("echo gragas check"), 0, false},
		"handed to a shell as text":    {run("bash -c 'gragas check'"), 0, true},
		"handed so with the option":    {run("bash -c 'gragas check --ci'"), 0, false},
		"handed so with it off":        {run("bash -c 'gragas check --ci=false'"), 0, true},
		"handed so by a variable":      {run("bash -c \"$GRAGAS_BIN check\""), 0, true},
		"filled into a condition":      {run("'[ -n \"$(gragas check)\" ]'"), 0, true},
		"in a command that is filled":  {run("out=$(gragas check)"), 0, true},
		"with options from a variable": {run("gragas check $FLAGS"), 0, true},
		"handed to an action":          {head + "      - uses: a/b@v1\n        with:\n          command: gragas check\n", 0, true},
		"in the workflow's variables":  {"env:\n  CMD: gragas check\n" + run("$CMD"), 0, true},
		"in the job's variables":       {strings.Replace(run("$CMD"), "    steps:", "    env:\n      CMD: gragas check\n    steps:", 1), 0, true},
		"in the step's variables":      {run("$CMD") + "        env:\n          CMD: gragas check\n", 0, true},
		"there with the option":        {run("$CMD") + "        env:\n          CMD: gragas check --ci\n", 0, false},
		"in a matrix":                  {strings.Replace(run("${{ matrix.cmd }}"), "    steps:", "    strategy:\n      matrix:\n        cmd: [\"gragas check\"]\n    steps:", 1), 0, true},
		"in the container's variables": {strings.Replace(run("$CMD"), "    steps:", "    container:\n      image: a\n      env:\n        CMD: gragas check\n    steps:", 1), 0, true},
		"handed to a called workflow":  {run("gragas check --ci") + "  b:\n    uses: a/b/.github/workflows/c.yml@v1\n    with:\n      command: gragas check\n", 0, true},
		"in names alone":               {"name: gragas check\n" + strings.Replace(run("gragas check --ci"), "    steps:", "    name: gragas check\n    steps:", 1) + "        name: gragas check\n", 0, false},
		"in a job that can be skipped": {"on: workflow_dispatch\njobs:\n  a:\n    if: false\n    steps:\n      - run: gragas check\n", 6, false},
		"no mapping":                   {"- a\n", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ciWords(t).ReadCIRun("ci.yml", []byte(c.text), "gragas check --ci", ".")
			if got.Plain != c.plain || (got.Unjudged != "") != c.unjudged {
				t.Errorf("plain at %d, unjudged %q; want %d and unjudged %t\n%s", got.Plain, got.Unjudged, c.plain, c.unjudged, c.text)
			}
		})
	}
}

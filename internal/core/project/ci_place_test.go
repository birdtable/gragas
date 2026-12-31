package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

const (
	startFile = "node_modules/@example/rulebook/checks/start.x"
	newTable  = "sha256:22aa"
	tableLine = "runner " + startFile + " --table " + newTable

	safeTop = "on: [push]\npermissions:\n  contents: read\njobs:\n"
	safeJob = `  a:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
        with:
          persist-credentials: false
      - run: runner install
      - run: gragas check
      - run: ` + tableLine + "\n"
	safeFlow = safeTop + safeJob
)

// placesOf are the places of the line in text, for a project in folder.
func placesOf(t *testing.T, text, folder string) []project.CIPlace {
	t.Helper()
	places, unread := ciWords(t).ReadCIPlaces([]byte(text), project.CILine{
		Text: tableLine, Start: startFile, Table: newTable, Check: "gragas check", Folder: folder,
	})
	if unread != "" {
		t.Fatalf("not read: %s\n%s", unread, text)
	}
	return places
}

// changed is text with from, which it holds once, replaced by to.
func changed(t *testing.T, text, from, to string) string {
	t.Helper()
	if n := strings.Count(text, from); n != 1 {
		t.Fatalf("the workflow holds %q %d times, want once", from, n)
	}
	return strings.Replace(text, from, to, 1)
}

// unsafePlaces runs one row for each change of the safe workflow: its one place
// is unsafe, for a reason that holds why.
func unsafePlaces(t *testing.T, rows map[string]struct{ from, to, why string }) {
	t.Helper()
	for name, c := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placesOf(t, changed(t, safeFlow, c.from, c.to), ".")
			if len(got) != 1 || got[0].Held() || !strings.Contains(got[0].Unsafe, c.why) || got[0].Unsafe == "" {
				t.Errorf("%+v, want one unsafe place that says %q", got, c.why)
			}
		})
	}
}

// TestTheTablesLineStandsDirectlyAfterCheck: the release's own code starts only
// after a check of the same job that passed, with nothing between the two.
// Risk: a release no one held to the lock runs in CI.
func TestTheTablesLineStandsDirectlyAfterCheck(t *testing.T) {
	t.Parallel()
	const check, line = "      - run: gragas check\n", "      - run: " + tableLine + "\n"
	if got := placesOf(t, safeFlow, "."); len(got) != 1 || !got[0].Held() || got[0].Job != "a" || got[0].Line != 13 {
		t.Fatalf("%+v, want the one place held, in the job a at line 13", got)
	}
	unsafePlaces(t, map[string]struct{ from, to, why string }{
		"before check":                  {check + line, line + check, "is not one that runs"},
		"no check":                      {check, "", "is not one that runs"},
		"the job's first step":          {"      - uses: actions/checkout@v5\n        with:\n          persist-credentials: false\n      - run: runner install\n" + check, "", "no step comes before it"},
		"check in another job":          {check, "  b:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make\n", "is not one that runs"},
		"a step between":                {line, "      - run: runner install\n" + line, "is not one that runs"},
		"an action between":             {line, "      - uses: example/setup@v1\n" + line, "is not one that runs"},
		"always":                        {line, line + "        if: always()\n", "it has if"},
		"not cancelled":                 {line, line + "        if: ${{ !cancelled() }}\n", "it has if"},
		"the line may fail":             {line, line + "        continue-on-error: true\n", "it has continue-on-error"},
		"check has an if":               {check, check + "        if: github.ref == 'x'\n", "it has if"},
		"check has always":              {check, check + "        if: always()\n", "it has if"},
		"check may fail":                {check, check + "        continue-on-error: true\n", "it has continue-on-error"},
		"more after check":              {check, "      - run: |\n          gragas check\n          runner install\n", "something after it"},
		"more on check's line":          {check, "      - run: gragas check && runner install\n", "something after it"},
		"check swallowed":               {check, "      - run: gragas check || true\n", "something after it"},
		"check with set +e before":      {check, "      - run: |\n          set +e\n          gragas check\n          true\n", "something after it"},
		"check under a trap":            {check, "      - run: |\n          trap 'exit 0' EXIT\n          gragas check\n", "trap"},
		"check never reached":           {check, "      - run: |\n          exit 0\n          gragas check\n", "exit"},
		"check turned round":            {check, "      - run: \"! gragas check\"\n", "is not one that runs"},
		"a program left running":        {check, "      - run: |\n          runner serve &\n          gragas check\n", "in the background"},
		"one left running on its line":  {check, "      - run: runner serve & gragas check\n", "is not one that runs"},
		"one left running by &>":        {check, "      - run: |\n          runner serve &>log\n          gragas check\n", "in the background"},
		"one behind another command":    {check, "      - run: |\n          runner version && runner serve &\n          gragas check\n", "in the background"},
		"one left running in a $( )":    {check, "      - run: |\n          out=$(runner serve >log 2>&1 &)\n          gragas check\n", "in the background"},
		"one in a $( ) in quotes":       {check, "      - run: |\n          echo \"${X:-$(runner serve & echo x)}\"\n          gragas check\n", "in the background"},
		"one left running in backticks": {check, "      - run: |\n          out=`runner serve &`\n          gragas check\n", "in the background"},
		"check left running":            {check, "      - run: gragas check &\n", "something after it"},
		"an expression in quotes":       {check, "      - run: |\n          echo '${{ github.ref_name }}'\n          gragas check\n", "holds a ${{ }}"},
		"check only printed":            {check, "      - run: echo gragas check\n", "is not one that runs"},
		"check in another folder":       {check, check + "        working-directory: sub\n", "project's folder"},
		"the line in another folder":    {line, line + "        working-directory: sub\n", "project's folder"},
		"another shell for check":       {check, check + "        shell: pwsh\n", "neither bash nor sh"},
		"a shell that hides failing":    {check, check + "        shell: bash {0}\n", "neither bash nor sh"},
		"another PATH for check":        {check, check + "        env:\n          PATH: ./bin\n", "sets PATH"},
		"another PATH for the job":      {"    runs-on: ubuntu-latest\n", "    runs-on: ubuntu-latest\n    env:\n      BASH_ENV: ./x\n", "sets BASH_ENV"},
		"a step before writes the PATH": {"      - run: runner install\n", "      - run: echo ./bin >> \"$GITHUB_PATH\"\n", "GITHUB_PATH"},
		"more after the line":           {line, "      - run: |\n          " + tableLine + "\n          make\n", "something else than the line"},
		"more before the line":          {line, "      - run: |\n          runner install\n          " + tableLine + "\n", "something else than the line"},
		"the line swallowed":            {line, "      - run: " + tableLine + " || true\n", "something else than the line"},
		"no table":                      {" --table " + newTable, "", "something else than the line"},
		"another tree":                  {"          persist-credentials: false\n", "          persist-credentials: false\n          repository: example/other\n", "its checkout has repository"},
	})
}

// TestTheCheckBeforeTheTablesLineMayNameWhatItEndsOn: a CI job's check with
// --run-point and --fail-on is still the check that comes before the line. The
// same options after another command, or after a check without --ci, are not
// known to add to what fails.
//
// Risk: a project that makes its check stricter is told that its line is
// unsafe, or an option that takes from the check passes as one that adds.
func TestTheCheckBeforeTheTablesLineMayNameWhatItEndsOn(t *testing.T) {
	t.Parallel()
	const was = "      - run: gragas check\n"
	for name, c := range map[string]struct {
		run, check string
		held       bool
	}{
		"both":                 {"gragas check --ci --run-point push --fail-on=counts --fail-on archived", "gragas check --ci", true},
		"a tab at the end":     {"\"gragas check --ci --fail-on counts\\t\"", "gragas check --ci", true},
		"no such kind":         {"gragas check --ci --fail-on lint", "gragas check --ci", false},
		"no kind":              {"gragas check --ci --fail-on", "gragas check --ci", false},
		"a comma list":         {"gragas check --ci --fail-on counts,archived", "gragas check --ci", false},
		"a filled-in kind":     {"gragas check --ci --fail-on $KIND", "gragas check --ci", false},
		"another option":       {"gragas check --ci --fail-on counts --list", "gragas check --ci", false},
		"another folder":       {"gragas check --ci --fail-on counts ../other", "gragas check --ci", false},
		"another rulebook":     {"gragas check --ci --try-rulebook ../book", "gragas check --ci", false},
		"a line after it":      {"|\n          gragas check --ci --fail-on counts\n          runner install", "gragas check --ci", false},
		"swallowed":            {"gragas check --ci --fail-on counts || true", "gragas check --ci", false},
		"a check without --ci": {"gragas check --fail-on counts", "gragas check", false},
		"another command":      {"npm run authz --fail-on counts", "npm run authz", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := changed(t, safeFlow, was, "      - run: "+c.run+"\n")
			got, unread := ciWords(t).ReadCIPlaces([]byte(text), project.CILine{Text: tableLine, Start: startFile, Table: newTable, Check: c.check, Folder: "."})
			if unread != "" || len(got) != 1 || got[0].Held() != c.held {
				t.Errorf("%+v, unread %q; want one place, held %t", got, unread, c.held)
			}
		})
	}
}

// TestTheTablesLineStandsInTheProjectsFolder: both steps run where the project
// is. Risk: check holds one copy of the release and the line starts another.
func TestTheTablesLineStandsInTheProjectsFolder(t *testing.T) {
	t.Parallel()
	const in = "        working-directory: svc/a\n"
	const check, line = "      - run: gragas check\n", "      - run: " + tableLine + "\n"
	for name, c := range map[string]struct {
		text string
		held bool
	}{
		"both":       {changed(t, safeFlow, check+line, check+in+line+in), true},
		"by default": {changed(t, safeFlow, "    steps:\n", "    defaults:\n      run:\n"+in+"    steps:\n"), true},
		"check only": {changed(t, safeFlow, check, check+in), false},
		"line only":  {changed(t, safeFlow, line, line+in), false},
		"neither":    {safeFlow, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := placesOf(t, c.text, "svc/a"); len(got) != 1 || got[0].Held() != c.held || (got[0].Unsafe == "") != c.held {
				t.Errorf("%+v, want one place, held %t", got, c.held)
			}
		})
	}
}

// TestNoStepComesAfterTheTablesLine: the line is its job's last step.
// Risk: a later step runs what the release's code wrote, with rights of its own.
func TestNoStepComesAfterTheTablesLine(t *testing.T) {
	t.Parallel()
	const line = "      - run: " + tableLine + "\n"
	unsafePlaces(t, map[string]struct{ from, to, why string }{
		"a command":       {line, line + "      - run: make\n", "a step comes after it"},
		"an action":       {line, line + "      - uses: example/upload@v1\n", "a step comes after it"},
		"one that failed": {line, line + "      - run: make\n        if: failure()\n", "a step comes after it"},
	})
}

// TestTheTablesJobHasNothingToTake: the job of the line reads the tree and
// holds no secret, no login, no other right and no saved cache.
// Risk: the release's code takes a token, or leaves a file for a later run.
func TestTheTablesJobHasNothingToTake(t *testing.T) {
	t.Parallel()
	const (
		check, line = "      - run: gragas check\n", "      - run: " + tableLine + "\n"
		runsOn      = "    runs-on: ubuntu-latest\n"
		rights      = "permissions:\n  contents: read\n"
		install     = "      - run: runner install\n"
		keep        = "        with:\n          persist-credentials: false\n"
		secret      = "can read a secret"
		setup       = "      - uses: example/setup@v1\n        with:\n"
	)
	env := func(at, value string) string { return at + "env:\n" + at + "  T: " + value + "\n" }
	unsafePlaces(t, map[string]struct{ from, to, why string }{
		"a secret of the step":        {line, line + env("        ", "${{ secrets.T }}"), secret},
		"a secret of the step before": {install, install + env("        ", "${{ secrets.T }}"), secret},
		"a secret of the job":         {runsOn, runsOn + env("    ", "${{ secrets.T }}"), secret},
		"a secret of the workflow":    {rights, rights + env("", "${{ secrets.T }}"), secret},
		"a secret by index":           {runsOn, runsOn + env("    ", "${{ secrets['T'] }}"), secret},
		"all secrets":                 {runsOn, runsOn + env("    ", "${{ toJSON(secrets) }}"), secret},
		"a secret behind a text":      {runsOn, runsOn + env("    ", "\"${{ format('}}', secrets.T) }}\""), secret},
		"a secret in a run":           {install, "      - run: login ${{ SECRETS.T }}\n", secret},
		"the token in an env":         {runsOn, runsOn + env("    ", "${{ github.token }}"), secret},
		"the token in a with":         {install, "      - uses: example/setup@v1\n        with:\n          t: ${{ github.token }}\n", secret},
		"the token by index":          {runsOn, runsOn + env("    ", "${{ github['token'] }}"), secret},
		"the whole github context":    {runsOn, runsOn + env("    ", "${{ toJSON(github) }}"), secret},
		"every part of it":            {runsOn, runsOn + env("    ", "${{ join(github.*) }}"), secret},
		"no permissions":              {rights, "", "names no permissions"},
		"every permission":            {rights, "permissions: read-all\n", "no list of rights"},
		"a write of the contents":     {rights, "permissions:\n  contents: write\n", "the right contents"},
		"another right":               {rights, rights + "  id-token: write\n", "the right id-token"},
		"another right to read":       {rights, rights + "  packages: read\n", "the right packages"},
		"a wider right of the job":    {runsOn, runsOn + "    permissions:\n      contents: write\n", "the right contents"},
		"a login kept unsaid":         {keep, "", "keeps the job's login"},
		"a login kept":                {"persist-credentials: false", "persist-credentials: true", "keeps the job's login"},
		"a login of a second one":     {install, "      - uses: Actions/Checkout@v5\n", "keeps the job's login"},
		"a cache":                     {install, "      - uses: actions/cache@v4\n        with:\n          path: x\n", "a saved cache"},
		"a cache restored":            {install, "      - uses: actions/cache/restore@v4\n", "a saved cache"},
		"another cache":               {install, "      - uses: example/some-cache@v2\n", "a saved cache"},
		"a cache by an input":         {install, "      - uses: example/setup@v1\n        with:\n          Cache: npm\n", "by the input Cache"},
		"a cache by a longer input":   {install, "      - uses: example/setup@v1\n        with:\n          tool-cache: true\n", "by the input tool-cache"},
		"a cache after one off":       {install, setup + "          cache: false\n          tool-cache: true\n", "by the input tool-cache"},
		"a cache before one off":      {install, setup + "          tool-cache: true\n          cache: false\n", "by the input tool-cache"},
		"a cache not skipped":         {install, setup + "          skip-cache: false\n", "write skip-cache: true"},
		"a cache not disabled":        {install, setup + "          cache: false\n          Disable-Tool-Cache: ${{ inputs.x }}\n", "write Disable-Tool-Cache: true"},
		"a login off and then kept":   {"persist-credentials: false", "persist-credentials: false\n          Persist-Credentials: true", "keeps the job's login"},
		"pull_request_target":         {"on: [push]", "on: [push, pull_request_target]", "started by pull_request_target"},
		"pull_request_target alone":   {"on: [push]", "on: pull_request_target", "started by pull_request_target"},
		"workflow_run":                {"on: [push]", "on:\n  push:\n  workflow_run:\n    workflows: [x]", "started by workflow_run"},
		"outputs":                     {runsOn, runsOn + "    outputs:\n      x: y\n", "its job has outputs"},
	})
	for name, c := range map[string]struct{ from, to string }{
		"the job's own rights":   {runsOn, runsOn + "    permissions:\n      contents: read\n"},
		"a right turned off":     {rights, rights + "  packages: none\n"},
		"no right":               {rights, "permissions: {}\n"},
		"a login off as a text":  {"persist-credentials: false", "persist-credentials: 'false'"},
		"a cache turned off":     {install, "      - uses: example/setup@v1\n        with:\n          cache: false\n"},
		"a cache skipped":        {install, setup + "          skip-cache: true\n"},
		"caches off both ways":   {install, setup + "          cache: false\n          no-cache: 'true'\n          disable-tool-cache: true\n"},
		"the change's sha":       {runsOn, runsOn + env("    ", "${{ github.sha }}")},
		"the word in plain text": {install, "      - run: echo no secrets here\n"},
		"a $( ) before check":    {check, "      - run: |\n          v=$(runner version 2>&1 && echo x)\n          gragas check\n"},
		"a line before check":    {check, "      - run: |\n          runner version\n          gragas check\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := placesOf(t, changed(t, safeFlow, c.from, c.to), "."); len(got) != 1 || !got[0].Held() {
				t.Errorf("%+v, want one place, held", got)
			}
		})
	}
}

// TestEveryPlaceOfTheTablesLineIsRead: each step that starts the file is a
// place of its own, with an old digest too. Risk: a safe job hides one that is not.
func TestEveryPlaceOfTheTablesLineIsRead(t *testing.T) {
	t.Parallel()
	const old = "sha256:11bb"
	unsafeJob := "  b:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + strings.Replace(tableLine, newTable, old, 1) + "\n"
	for name, text := range map[string]string{
		"the safe one first": safeTop + safeJob + unsafeJob,
		"the safe one last":  safeTop + unsafeJob + safeJob,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placesOf(t, text, ".")
			if len(got) != 2 {
				t.Fatalf("%+v, want two places", got)
			}
			for _, p := range got {
				safe := p.Job == "a"
				if p.Held() != safe || (p.Unsafe == "") != safe || (p.Old == old) == safe {
					t.Errorf("%+v, want held %t", p, safe)
				}
			}
		})
	}
	t.Run("twice in one job", func(t *testing.T) {
		t.Parallel()
		got := placesOf(t, safeFlow+"      - run: "+tableLine+"\n", ".")
		if len(got) != 2 || got[0].Unsafe == "" || got[1].Unsafe == "" {
			t.Errorf("%+v, want two unsafe places", got)
		}
	})
}

// TestASafePlaceThatHoldsNothingIsSaidApart: an old digest, or a job whose
// failing does not count, is no danger, and no held line either.
// Risk: the line reads as held where it no longer runs, or as unsafe where it is only old.
func TestASafePlaceThatHoldsNothingIsSaidApart(t *testing.T) {
	t.Parallel()
	const runsOn = "    runs-on: ubuntu-latest\n"
	for name, c := range map[string]struct{ from, to, old, loose string }{
		"an old digest":          {newTable, "sha256:11bb", "sha256:11bb", ""},
		"a job with an if":       {runsOn, runsOn + "    if: github.ref == 'x'\n", "", "the job has if"},
		"a job that may fail":    {runsOn, runsOn + "    continue-on-error: true\n", "", "the job has continue-on-error"},
		"started by no change":   {"on: [push]", "on:\n  schedule:\n    - cron: 1 2 * * *", "", "no push"},
		"started by some paths":  {"on: [push]", "on:\n  push:\n    paths: [x]", "", "no push"},
		"a job it needs is gone": {runsOn, runsOn + "    needs: b\n", "", "it needs the job b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placesOf(t, changed(t, safeFlow, c.from, c.to), ".")
			if len(got) != 1 || got[0].Held() || got[0].Unsafe != "" || got[0].Old != c.old || !strings.Contains(got[0].Loose, c.loose) || (c.loose == "") != (got[0].Loose == "") {
				t.Errorf("%+v, want one safe place that is not held, old %q, %q", got, c.old, c.loose)
			}
		})
	}
}

// TestAWorkflowWithNoPlaceOfTheLine: another release's line is no place of this
// one, and a file that cannot be read says so.
// Risk: a line that starts another package counts, or a broken file as clean.
func TestAWorkflowWithNoPlaceOfTheLine(t *testing.T) {
	t.Parallel()
	other := changed(t, safeFlow, "@example/rulebook", "@example/other")
	if got := placesOf(t, other, "."); len(got) != 0 {
		t.Errorf("another package: %+v, want no place", got)
	}
	line := project.CILine{Text: tableLine, Start: startFile, Table: newTable, Check: "gragas check", Folder: "."}
	if got, unread := ciWords(t).ReadCIPlaces([]byte("- a\n"), line); unread == "" || got != nil {
		t.Errorf("a list: %+v, %q, want it said to be unread", got, unread)
	}
	if got, unread := ciWords(t).ReadCIPlaces([]byte(safeFlow), project.CILine{}); unread == "" || got != nil {
		t.Errorf("no line: %+v, %q, want it said", got, unread)
	}
}

// TestAnActionHandedTheFileIsAnUnsafePlace: an action that is given the line's
// file by its with can start it, and nothing says what it does besides. A step's
// name starts nothing. Risk: the file runs through an action, beside a safe step.
func TestAnActionHandedTheFileIsAnUnsafePlace(t *testing.T) {
	t.Parallel()
	const install = "      - run: runner install\n"
	const action = "      - uses: example/run@v1\n        with:\n          "
	for name, c := range map[string]struct {
		step   string
		unsafe int
	}{
		"the whole line":   {action + "run: " + tableLine + "\n", 1},
		"the file alone":   {action + "file: ./" + startFile + "\n", 1},
		"in a longer text": {action + "run: |\n            make\n            " + tableLine + "\n", 1},
		"another file":     {action + "file: x\n", 0},
		"a step's name":    {"      - name: " + tableLine + "\n        run: runner install\n", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := placesOf(t, changed(t, safeFlow, install, c.step), ".")
			if len(got) != c.unsafe+1 || !got[len(got)-1].Held() {
				t.Fatalf("%+v, want the safe place last and %d before it", got, c.unsafe)
			}
			if c.unsafe == 1 && (!strings.Contains(got[0].Unsafe, "hands the file to an action") || got[0].Line != 12) {
				t.Errorf("%+v, want it unsafe at line 12, the step's with", got[0])
			}
		})
	}
}

// TestAQuotedGlobInAQuotedRunIsTheSameStep: YAML takes its own quotes off a
// run: before the shell reads it, so a step written as a quoted string is the
// line with the glob in either quote.
func TestAQuotedGlobInAQuotedRunIsTheSameStep(t *testing.T) {
	t.Parallel()
	const command = `node_modules/.bin/stylelint "**/*.css"`
	for _, run := range []string{
		`'node_modules/.bin/stylelint "**/*.css"'`,
		`"node_modules/.bin/stylelint \"**/*.css\""`,
		`"node_modules/.bin/stylelint '**/*.css'"`,
	} {
		places, unread := ciWords(t).ReadCIPlaces([]byte(changed(t, safeFlow, tableLine, run)), project.CILine{
			Text: command, Start: "node_modules/.bin/stylelint", Check: "gragas check", Folder: ".",
		})
		if unread != "" || len(places) != 1 || !places[0].Stands || !places[0].Held() {
			t.Errorf("%s: %+v, not read: %q", run, places, unread)
		}
	}
}

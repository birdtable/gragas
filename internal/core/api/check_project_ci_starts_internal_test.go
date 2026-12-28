package coreapi

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

const (
	otherJob   = "  b:\n    runs-on: ubuntu-latest\n    steps:\n"
	scriptStep = "      - run: sh x.sh\n"
	heldScript = `{"scripts": {"held": "` + tabledLine + `"}}`
)

// besideSafe is a project whose CI holds the line safely, and more beside it.
func besideSafe(more string, files map[string]string) map[string]string {
	out := map[string]string{tabledFlow: safeCI + more}
	maps.Copy(out, files)
	return out
}

// TestEveryScriptThatStartsTheFileIsAnUnsafePlace: a script that starts the
// file is found beside a safe step, in any job and by any call gragas follows,
// and no waiver clears it. Risk: the release's code runs unheld from a script
// while the check reads green by the step beside it.
func TestEveryScriptThatStartsTheFileIsAnUnsafePlace(t *testing.T) {
	t.Parallel()
	script := map[string]string{"x.sh": "set -e\n" + tabledLine + "\n"}
	for name, c := range map[string]struct {
		more  string
		files map[string]string
		at    string
	}{
		"in another job":         {otherJob + scriptStep, script, "x.sh"},
		"in a job with an if":    {strings.Replace(otherJob, "    steps:", "    if: github.ref_name == 'main'\n    steps:", 1) + scriptStep, script, "x.sh"},
		"in a step with an if":   {otherJob + scriptStep + "        if: always()\n", script, "x.sh"},
		"its failing let go":     {otherJob + "      - run: sh x.sh || true\n", script, "x.sh"},
		"with an old digest":     {otherJob + scriptStep, map[string]string{"x.sh": oldLine + "\n"}, "x.sh"},
		"by a script of its own": {otherJob + scriptStep, map[string]string{"x.sh": "sh y.sh\n", "y.sh": tabledLine + "\n"}, "y.sh"},
		"started by itself":      {otherJob + "      - run: ./x.sh\n", map[string]string{"x.sh": "#!tools/sh\n" + tabledLine + "\n"}, "x.sh"},
		"an npm script":          {otherJob + "      - run: npm run held\n", map[string]string{"package.json": heldScript}, "package.json"},
		"a pnpm script":          {otherJob + "      - run: pnpm run held\n", map[string]string{"package.json": heldScript}, "package.json"},
		"a make target":          {otherJob + "      - run: make held\n", map[string]string{"Makefile": "held:\n\t" + tabledLine + "\n"}, "Makefile"},
		"two that call each other": {otherJob + scriptStep,
			map[string]string{"x.sh": "sh y.sh\n", "y.sh": "sh x.sh\n" + tabledLine + "\n"}, "y.sh"},
		"under pull_request_target alone": {"", map[string]string{"x.sh": tabledLine + "\n",
			".github/workflows/z.yml": "on: pull_request_target\njobs:\n" + otherJob + scriptStep}, "x.sh"},
	} {
		for said, change := range map[string]func(*ciTools){"open": nil, "waived": waivedAt(".")} {
			got := checkTabled(t, besideSafe(c.more, c.files), change)
			if !failsWith(got, unsafeSaid, "a script starts it", tabledLine) || got.Findings[0].File != c.at || len(got.Wiring) != 1 {
				t.Errorf("%s, %s: %+v, want one unsafe place in %s beside the safe one", name, said, got, c.at)
			}
		}
	}
}

// TestAStepAndTheScriptItCallsAreTwoPlaces: where both name the file each is
// said once. Risk: one place is read as three, or hides the other.
func TestAStepAndTheScriptItCallsAreTwoPlaces(t *testing.T) {
	t.Parallel()
	got := checkTabled(t, besideSafe(otherJob+"      - run: sh x.sh && "+tabledLine+"\n", map[string]string{"x.sh": tabledLine + "\n"}), nil)
	if len(got.Findings) != 2 || got.Findings[0].File != tabledFlow || got.Findings[1].File != "x.sh" || len(got.NotChecked) != 0 {
		t.Errorf("%+v, want the step and then the script, and no more", got)
	}
}

// TestACallThatMayStartTheFileIsSaid: a file that names the line's file, by a
// call gragas cannot say starts it, is a row and no finding, and stays where the
// missing step is waived. Risk: what was not judged goes quiet.
func TestACallThatMayStartTheFileIsSaid(t *testing.T) {
	t.Parallel()
	missing := strings.Replace(safeCI, lineStep, "", 1)
	for name, c := range map[string]struct {
		step  string
		files map[string]string
		said  string
	}{
		"yarn":                {"run: yarn held", map[string]string{"package.json": heldScript}, "package.json"},
		"task":                {"run: task held", map[string]string{"Taskfile.yml": "version: '3'\ntasks:\n  held:\n    cmds:\n      - " + tabledLine + "\n"}, "Taskfile.yml"},
		"a local action":      {"uses: ./act", map[string]string{"act/action.yml": "runs:\n  using: composite\n  steps:\n" + lineStep}, "act/action.yml"},
		"another interpreter": {"run: other x.oth", map[string]string{"x.oth": "start(\"" + tabledLine + "\")\n"}, "x.oth"},
		"a variable":          {"run: sh \"$SCRIPT\"", nil, "a variable gives the file it starts"},
		"a formatted page":    {"run: fmt --check docs/page.md", map[string]string{"docs/page.md": "Run it so:\n\n    " + tabledLine + "\n"}, "docs/page.md"},
	} {
		more := otherJob + "      - " + c.step + "\n"
		if got := checkTabled(t, besideSafe(more, c.files), nil); len(got.Findings) != 0 || len(got.Wiring) != 1 || !saysOnce(got, c.said) {
			t.Errorf("%s: %+v, want no finding and one row that says %q", name, got, c.said)
		}
		files := besideSafe("", c.files)
		files[tabledFlow] = missing + more
		if got := checkTabled(t, files, waivedAt(".")); len(got.Findings) != 0 || len(got.Exempt) != 0 || !saysOnce(got, c.said) {
			t.Errorf("%s, the missing step waived: %+v, want one row that says %q", name, got, c.said)
		}
	}
}

// saysOnce says that got holds one row of what was not checked, and that it
// says word.
func saysOnce(got model.ProjectCheck, word string) bool {
	return len(got.NotChecked) == 1 && strings.Contains(got.NotChecked[0].Msg, word)
}

// TestACommentStartsNothing: a script or a Makefile that names the file in a
// comment alone is no place of it. Risk: a finding that no change of the CI and
// no waiver could clear.
func TestACommentStartsNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		step  string
		files map[string]string
	}{
		"a script":          {scriptStep, map[string]string{"x.sh": "set -e\n# " + tabledLine + "\n"}},
		"the end of a line": {scriptStep, map[string]string{"x.sh": "echo done # " + tabledLine + "\n"}},
		"a Makefile":        {"      - run: make held\n", map[string]string{"Makefile": "# " + tabledLine + "\nheld:\n\techo done\n"}},
	} {
		if got := checkTabled(t, besideSafe(otherJob+c.step, c.files), nil); len(got.Findings) != 0 || len(got.NotChecked) != 0 || len(got.Wiring) != 1 {
			t.Errorf("%s: %+v, want the safe step alone", name, got)
		}
	}
}

// TestAnEnvThatNamesTheFileIsSaid: a variable that holds the line's file starts
// nothing by itself, and gragas cannot say what reads it: one row for each, and
// no finding. Risk: a program that takes the file from it goes unsaid.
func TestAnEnvThatNamesTheFileIsSaid(t *testing.T) {
	t.Parallel()
	env := func(at string) string { return at + "env:\n" + at + "  HELD: " + tabledLine + "\n" }
	const runsOn = "    runs-on: ubuntu-latest\n"
	other := otherJob + "      - run: make\n"
	for name, flow := range map[string]string{
		"of a step":      safeCI + other + env("        "),
		"of a job":       safeCI + strings.Replace(other, runsOn, runsOn+env("    "), 1),
		"of a container": safeCI + strings.Replace(other, runsOn, runsOn+"    container:\n      image: x\n"+env("      "), 1),
		"of a workflow":  env("") + safeCI,
	} {
		got := checkTabled(t, map[string]string{tabledFlow: flow}, nil)
		if len(got.Findings) != 0 || len(got.Wiring) != 1 || !saysOnce(got, "env.HELD names the file") {
			t.Errorf("%s: %+v, want no finding and one row that names the variable", name, got)
		}
	}
}

// TestAWorkflowTextThatNamesTheFileIsSaid: the file named in a workflow outside
// a step's run and with is a row for each text, and no finding, since gragas
// cannot say what reads it; in a name it is nothing. Risk: a step that takes the
// file from a matrix or an input starts it, and nothing says so.
func TestAWorkflowTextThatNamesTheFileIsSaid(t *testing.T) {
	t.Parallel()
	const (
		runsOn = "    runs-on: ubuntu-latest\n"
		taken  = "      - run: runner ${{ matrix.file }}\n"
	)
	job := func(more, steps string) string {
		return safeCI + strings.Replace(otherJob, runsOn, runsOn+more, 1) + steps
	}
	for name, c := range map[string]struct {
		flow string
		said []string
	}{
		"a matrix": {job("    strategy:\n      matrix:\n        file: ["+tabledLine+", x, "+oldLine+"]\n", taken),
			[]string{"strategy.matrix.file[0] names", "strategy.matrix.file[2] names"}},
		"a matrix that includes it": {job("    strategy:\n      matrix:\n        include:\n          - name: "+tabledLine+"\n", taken),
			[]string{"strategy.matrix.include[0].name names"}},
		"a reusable workflow of the project": {safeCI + "  b:\n    uses: ./.github/workflows/x.yml\n    with:\n      file: " + tabledLine + "\n",
			[]string{"with.file names"}},
		"the default of an input": {strings.Replace(job("", "      - run: runner ${{ inputs.file }}\n"), "on: [push]\n",
			"on:\n  push:\n  workflow_dispatch:\n    inputs:\n      file:\n        default: "+tabledLine+"\n", 1),
			[]string{"on.workflow_dispatch.inputs.file.default names"}},
		"the shell of a step":  {job("", "      - run: make\n        shell: "+tabledLine+" {0}\n"), []string{"shell names"}},
		"the shell of a job":   {job("    defaults:\n      run:\n        shell: "+tabledLine+" {0}\n", "      - run: make\n"), []string{"defaults.run.shell names"}},
		"the env of a service": {job("    services:\n      s:\n        image: x\n        env:\n          HELD: "+tabledLine+"\n", "      - run: make\n"), []string{"services.s.env.HELD names"}},
		"a name":               {"name: " + tabledLine + "\n" + job("    name: "+tabledLine+"\n", "      - name: "+tabledLine+"\n        run: make\n"), nil},
	} {
		got := checkTabled(t, map[string]string{tabledFlow: c.flow}, nil)
		if len(got.Findings) != 0 || len(got.Wiring) != 1 || len(got.NotChecked) != len(c.said) {
			t.Errorf("%s: %+v, want no finding and %d rows", name, got, len(c.said))
			continue
		}
		for i, said := range c.said {
			if !strings.Contains(got.NotChecked[i].Msg, ": "+said+" the file, and gragas does not say what reads it") {
				t.Errorf("%s: row %d is %q, want it to say %q", name, i, got.NotChecked[i].Msg, said)
			}
		}
	}
}

// TestAFolderOfTheMachineIsNoneOfTheTree: a script called from an absolute
// folder is not the project's file of that name. Risk: a finding about a file
// the step never starts.
func TestAFolderOfTheMachineIsNoneOfTheTree(t *testing.T) {
	t.Parallel()
	script := map[string]string{"away/x.sh": tabledLine + "\n"}
	in := func(dir string) string { return otherJob + scriptStep + "        working-directory: " + dir + "\n" }
	if got := checkTabled(t, besideSafe(in("/away"), script), nil); len(got.Findings) != 0 {
		t.Errorf("/away: %+v, want no finding", got.Findings)
	}
	if got := checkTabled(t, besideSafe(in("away"), script), nil); !failsWith(got, unsafeSaid, "a script starts it") {
		t.Errorf("away: %+v, want one unsafe place", got.Findings)
	}
}

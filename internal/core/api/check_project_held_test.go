package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const checksFile = ".gragas/checks.json"

// heldCheck checks a project whose checks file holds one entry for each of
// entries, each "rule|command|file|name", over files. Nothing is seeded to run,
// so a check that ran a command would fail the test.
func heldCheck(t *testing.T, files map[string]string, entries ...string) model.ProjectCheck {
	t.Helper()
	book := goRules(rule("go.errors.1", "active", "task", "lint"), rule("go.errors.2", "active", "vet", "unread"),
		rule("go.errors.3", "retired", "task", "lint"), rule("go.errors.4", "proposed", "task", "lint"))
	return heldOver(t, book, files, entries...)
}

// heldOver is heldCheck over the go rules of book.
func heldOver(t *testing.T, book []model.Rule, files map[string]string, entries ...string) model.ProjectCheck {
	t.Helper()
	rows := make([]string, len(entries))
	for i, e := range entries {
		p := strings.Split(e, "|")
		rows[i] = `{"rule":"` + p[0] + `","command":"` + p[1] + `","wired":{"file":"` + p[2] + `","name":"` + p[3] + `"}}`
	}
	files[checksFile] = jsonLine(`{"format":1,"checks":[` + strings.Join(rows, ",") + `]}`)
	w, l := projectOf(t, book, files, "go")
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func heldStates(p model.ProjectCheck) []string {
	var out []string
	for _, r := range p.ProjectChecks {
		out = append(out, r.Rule+" "+string(r.State))
	}
	return out
}

// Planted failure: a rule whose script and wiring are there is not held, a
// rule a tool holds is counted again, or its finding is lowered.
func TestCheckCountsARuleTheProjectsOwnCheckHolds(t *testing.T) {
	t.Parallel()
	files := map[string]string{".husky/pre-commit": "npm run authz\n", "package.json": `{"scripts":{"authz":"node authz.js"}}`}
	got := heldCheck(t, files, "go.errors.2|npm run authz|.husky/pre-commit|", "go.errors.1|npm run authz|.husky/pre-commit|")
	if held := got.HeldByOwnCheck(); !slices.Equal(held, []string{"go.errors.2"}) {
		t.Errorf("held = %v", held)
	}
	if want := []string{"go.errors.2 wired", "go.errors.1 no-effect"}; !slices.Equal(heldStates(got), want) {
		t.Errorf("states = %v, want %v", heldStates(got), want)
	}
	if len(ofKind(got, model.GateProjectCheckMissing)) != 0 {
		t.Errorf("findings = %+v", got.Findings)
	}
	// the binding the tool reader holds is judged as without the file
	if f := ofKind(got, model.GateToolConfig); len(f) != 1 || !strings.Contains(f[0].Msg, "go.errors.1") {
		t.Errorf("tool findings = %+v", f)
	}
}

// Planted failure: an entry that holds nothing is counted.
func TestCheckFindsAProjectCheckThatIsNotThere(t *testing.T) {
	t.Parallel()
	hook := "npm run authz\n"
	pkg := `{"scripts":{"authz":"node authz.js"}}`
	for _, c := range []struct {
		name, entry, why string
		files            map[string]string
	}{
		{"no file", "go.errors.2|npm run authz|.husky/pre-commit|", "there is no .husky/pre-commit", map[string]string{}},
		{"no entry", "go.errors.2|npm run authz|lefthook.yml|pre-push", "has no hook pre-push", map[string]string{"lefthook.yml": "pre-commit: {}\n", "package.json": pkg}},
		{"no command", "go.errors.2|npm run other|.husky/pre-commit|", "does not run", map[string]string{".husky/pre-commit": hook, "package.json": pkg}},
		{"command in a comment", "go.errors.2|make authz|.husky/pre-push|", "does not run", map[string]string{".husky/pre-push": "# make authz\necho\n"}},
		{"no script", "go.errors.2|npm run authz|.husky/pre-commit|", "authz", map[string]string{".husky/pre-commit": hook, "package.json": `{"scripts":{}}`}},
		{"unknown rule", "go.errors.9|npm run authz|.husky/pre-commit|", "no rule go.errors.9", map[string]string{".husky/pre-commit": hook, "package.json": pkg}},
		{"retired rule", "go.errors.3|npm run authz|.husky/pre-commit|", "retired", map[string]string{".husky/pre-commit": hook, "package.json": pkg}},
	} {
		got := heldCheck(t, c.files, c.entry)
		f := ofKind(got, model.GateProjectCheckMissing)
		if len(f) != 1 || f[0].File != checksFile || !strings.Contains(f[0].Msg, c.why) {
			t.Errorf("%s: findings = %+v, want one saying %q", c.name, got.Findings, c.why)
		}
		if held := got.HeldByOwnCheck(); len(held) != 0 {
			t.Errorf("%s: held = %v", c.name, held)
		}
	}
}

// Planted failure: a rule that is not in play is found against or counted.
func TestCheckListsAProjectCheckOfARuleNotInPlayAsNotChecked(t *testing.T) {
	t.Parallel()
	got := heldCheck(t, map[string]string{}, "go.errors.4|make x|Taskfile.yml|check")
	if len(ofKind(got, model.GateProjectCheckMissing)) != 0 || len(got.HeldByOwnCheck()) != 0 || !slices.Equal(heldStates(got), []string{"go.errors.4 outside"}) {
		t.Fatalf("got %+v", got)
	}
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "go.errors.4") }) {
		t.Errorf("not checked = %+v", got.NotChecked)
	}
}

// TestCheckReadsAProjectChecksFileFromTheRoot: in a project below the root the
// checks file is the project's and the file it names is the repository's.
// Planted failure: the hook or package.json is read from the project's folder.
func TestCheckReadsAProjectChecksFileFromTheRoot(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"app/" + checksFile: jsonLine(`{"format":1,"checks":[{"rule":"go.errors.2","command":"npm run authz","wired":{"file":".husky/pre-commit"}}]}`),
		".husky/pre-commit": "npm run authz\n",
		"package.json":      `{"scripts":{"authz":"node authz.js"}}`,
		"app/package.json":  `{"scripts":{}}`,
	}
	w, l := projectOf(t, goRules(rule("go.errors.2", "active", "vet", "unread")), files, "go")
	l.Folder = "app"
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files = names
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go.errors.2 wired"}; !slices.Equal(heldStates(got), want) {
		t.Errorf("states = %v, want %v: %+v", heldStates(got), want, got.ProjectChecks)
	}
}

// Planted failure: a rule a skip leaves out of the whole project is still
// judged against its tool's configuration, or a skip of one folder hides it.
func TestCheckJudgesNoToolConfigOfASkippedRule(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		skip model.Skip
		want int
	}{
		"the whole project": {model.Skip{Rule: "go.errors.1"}, 0},
		"one folder":        {model.Skip{Rule: "go.errors.1", In: []string{"old"}}, 1},
		"until a later day": {model.Skip{Rule: "go.errors.1", Until: "2099-01-01"}, 0},
		"ended":             {model.Skip{Rule: "go.errors.1", Until: "2000-01-01"}, 1},
	} {
		w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{}, "go")
		l.Pin.Skips = []model.Skip{c.skip}
		got, err := checkIn(t, w, l, asked())
		if err != nil {
			t.Fatal(err)
		}
		if f := ofKind(got, model.GateToolConfig); len(f) != c.want {
			t.Errorf("%s: tool findings = %+v, want %d", name, f, c.want)
		}
	}
}

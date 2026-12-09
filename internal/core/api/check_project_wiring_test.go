package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

const (
	agentSettings = ".claude/settings.json"
	// settingsWired is an agent's settings that hold the hook line, among
	// words the check must never say.
	settingsWired = "{\n  \"hooks\": {\"PreToolUse\": [{\"hooks\": [{\"type\": \"command\",\n" +
		"    \"command\": \"" + coreapi.GuardEditLine + "\"}]}]},\n  \"env\": {\"TOKEN\": \"s3cret-in-settings\"}\n}\n"
	// settingsUnwired holds the same words with no hook line.
	settingsUnwired = "{\n  \"hooks\": {},\n  \"env\": {\"TOKEN\": \"s3cret-in-settings\"}\n}\n"
)

// wiredCheck checks a project whose files are files and whose lock allows
// the agent folders; with no lock when agents is nil.
func wiredCheck(t *testing.T, files map[string]string, agents []string) model.ProjectCheck {
	t.Helper()
	files["Taskfile.yml"] = taskfileWith
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	if agents != nil {
		l.Records.Lock = &model.ProjectLock{Agents: model.LockAgents{Folders: agents}}
	}
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the check wrote %d files", len(w.Writes))
	}
	return got
}

// wiringRows are the rows of got that say a named wiring file was not read.
func wiringRows(got model.ProjectCheck) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "holds the wiring line") {
			out = append(out, n)
		}
	}
	return out
}

// TestCheckReadsTheAgentHookLineInTheFileItsWiringNames: each case has its
// plant and its clean control. With the .claude folder allowed, the agent's
// settings that hold the hook line make it present; settings without it, or
// none at all, make it a wiring-missing finding at the file, whose fix is
// the line to paste where it goes. With no lock, or a folder gragas names no
// settings file of, nothing is read and nothing is said. The run still ends
// done. Risk: a skipped wiring line passes in silence. Planted failure: the
// finding dropped, the line taken as present in a file that lacks it, or a
// file read the wiring does not name.
func TestCheckReadsTheAgentHookLineInTheFileItsWiringNames(t *testing.T) {
	t.Parallel()
	seen := func(present bool) []model.WiringSeen {
		return []model.WiringSeen{{Line: coreapi.GuardEditLine, File: agentSettings, Present: present}}
	}
	for _, c := range []struct {
		name    string
		files   map[string]string
		agents  []string
		wiring  []model.WiringSeen
		missing bool
	}{
		{"wired", map[string]string{agentSettings: settingsWired}, []string{".claude"}, seen(true), false},
		{"the line on the last line, no newline", map[string]string{agentSettings: coreapi.GuardEditLine}, []string{".claude"}, seen(true), false},
		{"settings without the line", map[string]string{agentSettings: settingsUnwired}, []string{".claude"}, seen(false), true},
		{"the line cut short", map[string]string{agentSettings: "gragas guard edit\n"}, []string{".claude"}, seen(false), true},
		{"no settings file", map[string]string{}, []string{".claude"}, seen(false), true},
		{"no lock", map[string]string{agentSettings: settingsUnwired}, nil, nil, false},
		{"no agent folder allowed", map[string]string{agentSettings: settingsUnwired}, []string{}, nil, false},
		{"another agent's folder", map[string]string{".cursor/settings.json": settingsUnwired}, []string{".cursor"}, nil, false},
		{"a folder that climbs out", map[string]string{agentSettings: settingsUnwired}, []string{"../.claude"}, nil, false},
	} {
		got := wiredCheck(t, c.files, c.agents)
		if !reflect.DeepEqual(got.Wiring, c.wiring) {
			t.Errorf("%s: wiring %+v, want %+v", c.name, got.Wiring, c.wiring)
		}
		found := ofKind(got, model.GateWiringMissing)
		switch {
		case !c.missing && len(found) != 0:
			t.Errorf("%s: wiring-missing %+v, want none", c.name, found)
		case c.missing && len(found) != 1:
			t.Errorf("%s: wiring-missing %+v, want one", c.name, found)
		case c.missing:
			f := found[0]
			if f.File != agentSettings || f.Entity != "the agent hook" || !strings.Contains(f.Msg, agentSettings) {
				t.Errorf("%s: the finding %+v does not name the file and the hook", c.name, f)
			}
			if want := "add to the agent's settings, as the hook that reads each edit: " + coreapi.GuardEditLine; f.Fix != want {
				t.Errorf("%s: fix %q, want the line to paste %q", c.name, f.Fix, want)
			}
		}
		if rows := wiringRows(got); len(rows) != 0 {
			t.Errorf("%s: wiring rows %+v, want none", c.name, rows)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
}

// TestCheckSaysNothingOfAWiringFilesWords: the settings file is read for the
// line alone. No finding, row or wiring row carries a word of it but the
// line the wiring prints. Risk: a value kept in the agent's settings (a
// token) is printed into the check's output, its report and its SARIF.
// Planted failure: a line of the file quoted in a message.
func TestCheckSaysNothingOfAWiringFilesWords(t *testing.T) {
	t.Parallel()
	for _, settings := range []string{settingsWired, settingsUnwired} {
		got := wiredCheck(t, map[string]string{agentSettings: settings}, []string{".claude"})
		var said []string
		for _, f := range got.Findings {
			said = append(said, f.Entity, f.Msg, f.Fix)
		}
		for _, n := range got.NotChecked {
			said = append(said, n.Msg)
		}
		for _, s := range got.Wiring {
			said = append(said, s.Line, s.File)
		}
		if all := strings.Join(said, "\n"); strings.Contains(all, "s3cret-in-settings") || strings.Contains(all, "TOKEN") {
			t.Errorf("the check says a word of the settings file: %q", all)
		}
	}
}

// TestAWiringFileThatCannotBeReadIsARow: a settings file that is there and
// cannot be read (a folder at its path) is not judged. A row says so, naming
// no tool, the line is not said to be missing, and the check still ends done.
// Planted failure: a file not read taken as one without the line, or passed
// over in silence.
func TestAWiringFileThatCannotBeReadIsARow(t *testing.T) {
	t.Parallel()
	got := wiredCheck(t, map[string]string{agentSettings + "/inner": "x"}, []string{".claude"})
	rows := wiringRows(got)
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, agentSettings) || !strings.Contains(rows[0].Msg, "the agent hook") {
		t.Errorf("wiring rows %+v, want one naming the file and the hook", rows)
	}
	if f := ofKind(got, model.GateWiringMissing); len(f) != 0 {
		t.Errorf("wiring-missing %+v of a file not read", f)
	}
	if len(got.Wiring) != 0 {
		t.Errorf("wiring %+v of a file not read", got.Wiring)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q, want done", got.Word())
	}
}

// TestAMissingWiringLineEndsTheRunOnlyWhenFailOnNamesIt: a missing line is a
// fidelity fact; --fail-on wiring-missing alone makes it end the run.
func TestAMissingWiringLineEndsTheRunOnlyWhenFailOnNamesIt(t *testing.T) {
	t.Parallel()
	got := wiredCheck(t, map[string]string{}, []string{".claude"})
	if got.FailOn(nil) || got.FailOn([]model.GateKind{model.GateEditedCopy}) {
		t.Error("a missing wiring line ends the run with no --fail-on wiring-missing")
	}
	if !got.FailOn([]model.GateKind{model.GateWiringMissing}) {
		t.Error("--fail-on wiring-missing passes a missing wiring line by")
	}
}

// unnamedRow is the one row that says the hook and CI lines that name no file
// were not checked.
const unnamedRow = "wiring not checked: the pre-commit hook, the pre-push hook, the CI line, as the wiring names no file for them"

// TestTheLinesThatNameNoFileAreOneRowNamingNoTool: the pre-commit, pre-push
// and CI lines name no file, so they are not read for, and one row naming no
// tool says so on every check, with an agent folder allowed or not. The
// agent's hook is never in it: allowed, it is read for; not allowed, the
// project wires no agent. The run still ends done. Risk: lines not read for
// pass as if checked. Planted failure: the row dropped, a row for each line,
// or the agent's hook named in it.
func TestTheLinesThatNameNoFileAreOneRowNamingNoTool(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		agents []string
	}{
		{"no lock", nil},
		{"no agent folder", []string{}},
		{".claude allowed", []string{".claude"}},
	} {
		got := wiredCheck(t, map[string]string{agentSettings: settingsWired}, c.agents)
		var rows []model.NotChecked
		for _, n := range got.NotChecked {
			if strings.HasPrefix(n.Msg, "wiring not checked") {
				rows = append(rows, n)
			}
		}
		if len(rows) != 1 || rows[0].Msg != unnamedRow || rows[0].Tool != "" {
			t.Errorf("%s: rows %+v, want the one %q naming no tool", c.name, rows, unnamedRow)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
}

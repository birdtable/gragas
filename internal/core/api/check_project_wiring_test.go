package coreapi_test

import (
	"errors"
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

// claudeHooked is a lock that allows the .claude folder and names its
// settings as the file its hook line goes in.
func claudeHooked() *model.LockAgents {
	return &model.LockAgents{
		Folders: []string{".claude"},
		Hooks:   []model.LockAgentHook{{Folder: ".claude", File: agentSettings}},
	}
}

// wiredCheck checks a project whose files are files and whose lock's agent
// opt-in is agents; with no lock when agents is nil.
func wiredCheck(t *testing.T, files map[string]string, agents *model.LockAgents) model.ProjectCheck {
	t.Helper()
	files["Taskfile.yml"] = taskfileWith
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	if agents != nil {
		l.Records.Lock = &model.ProjectLock{Agents: *agents}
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
// plant and its clean control. With a folder allowed and the lock naming its
// hook file, a file that holds the hook line makes it present; one without
// it, or none at all, makes it a wiring-missing finding at that file, whose
// fix is the line to paste where it goes. The file is the lock's, not a
// guess: with no lock, no folder allowed, a folder with no row, a row for a
// folder not allowed, or a row whose file is not a clean path inside its
// folder, nothing is read and nothing is said. The run still ends done.
// Risk: a skipped wiring line passes in silence, or a lock points the check
// at a file outside its agent folder. Planted failure: the finding dropped,
// the line taken as present in a file that lacks it, or a file read the
// wiring does not name.
func TestCheckReadsTheAgentHookLineInTheFileItsWiringNames(t *testing.T) {
	t.Parallel()
	allow := func(folder, file string) *model.LockAgents {
		return &model.LockAgents{Folders: []string{folder}, Hooks: []model.LockAgentHook{{Folder: folder, File: file}}}
	}
	for _, c := range []struct {
		name    string
		files   map[string]string
		agents  *model.LockAgents
		file    string // the file read, "" for none
		present bool
	}{
		{"wired", map[string]string{agentSettings: settingsWired}, claudeHooked(), agentSettings, true},
		{"the line on the last line, no newline", map[string]string{agentSettings: coreapi.GuardEditLine}, claudeHooked(), agentSettings, true},
		{"settings without the line", map[string]string{agentSettings: settingsUnwired}, claudeHooked(), agentSettings, false},
		{"the line cut short", map[string]string{agentSettings: "gragas guard edit\n"}, claudeHooked(), agentSettings, false},
		{"no settings file", map[string]string{}, claudeHooked(), agentSettings, false},
		{"another agent's file, by its row", map[string]string{".cursor/hooks.json": settingsWired}, allow(".cursor", ".cursor/hooks.json"), ".cursor/hooks.json", true},
		{"the row's file, not the settings", map[string]string{agentSettings: settingsWired}, allow(".claude", ".claude/hooks.json"), ".claude/hooks.json", false},
		{"no lock", map[string]string{agentSettings: settingsUnwired}, nil, "", false},
		{"no agent folder allowed", map[string]string{agentSettings: settingsUnwired}, &model.LockAgents{}, "", false},
		{".claude with no row", map[string]string{agentSettings: settingsUnwired}, &model.LockAgents{Folders: []string{".claude"}}, "", false},
		{"a row for a folder not allowed", map[string]string{agentSettings: settingsUnwired},
			&model.LockAgents{Folders: []string{".cursor"}, Hooks: claudeHooked().Hooks}, "", false},
		{"a row whose file climbs out and back", map[string]string{"outside.json": settingsUnwired}, allow(".claude", ".claude/../outside.json"), "", false},
		{"a row whose file climbs out", map[string]string{agentSettings: settingsUnwired}, allow(".claude", ".claude/../../.claude/settings.json"), "", false},
	} {
		got := wiredCheck(t, c.files, c.agents)
		var wiring []model.WiringSeen
		if c.file != "" {
			wiring = []model.WiringSeen{{Line: coreapi.GuardEditLine, File: c.file, Present: c.present}}
		}
		if !reflect.DeepEqual(got.Wiring, wiring) {
			t.Errorf("%s: wiring %+v, want %+v", c.name, got.Wiring, wiring)
		}
		missing := c.file != "" && !c.present
		found := ofKind(got, model.GateWiringMissing)
		switch {
		case !missing && len(found) != 0:
			t.Errorf("%s: wiring-missing %+v, want none", c.name, found)
		case missing && len(found) != 1:
			t.Errorf("%s: wiring-missing %+v, want one", c.name, found)
		case missing:
			f := found[0]
			if f.File != c.file || f.Entity != "the agent hook" || !strings.Contains(f.Msg, c.file) {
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
		got := wiredCheck(t, map[string]string{agentSettings: settings}, claudeHooked())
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
	got := wiredCheck(t, map[string]string{agentSettings + "/inner": "x"}, claudeHooked())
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
	got := wiredCheck(t, map[string]string{}, claudeHooked())
	if got.FailOn(nil) || got.FailOn([]model.GateKind{model.GateEditedCopy}) {
		t.Error("a missing wiring line ends the run with no --fail-on wiring-missing")
	}
	if !got.FailOn([]model.GateKind{model.GateWiringMissing}) {
		t.Error("--fail-on wiring-missing passes a missing wiring line by")
	}
}

// unnamedRow is the one row that says the hook and CI lines that name no file
// were not checked; unnamedAgentRow is it when the agent's hook names none
// too.
const (
	unnamedRow      = "wiring not checked: the pre-commit hook, the pre-push hook, the CI line, as the wiring names no file for them"
	unnamedAgentRow = "wiring not checked: the agent hook, the pre-commit hook, the pre-push hook, the CI line, as the wiring names no file for them"
)

// TestTheLinesThatNameNoFileAreOneRowNamingNoTool: the pre-commit, pre-push
// and CI lines name no file, so they are not read for, and one row naming no
// tool says so on every check. The agent's hook is in it only when a folder
// is allowed and the lock names no file for it: with its file named, it is
// read for; with no folder allowed, the project wires no agent. The run
// still ends done. Risk: lines not read for pass as if checked. Planted
// failure: the row dropped, a row for each line, the agent's hook named in
// it when it is read for, or left out when it is not.
func TestTheLinesThatNameNoFileAreOneRowNamingNoTool(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		agents *model.LockAgents
		want   string
	}{
		{"no lock", nil, unnamedRow},
		{"no agent folder", &model.LockAgents{}, unnamedRow},
		{".claude allowed, its file named", claudeHooked(), unnamedRow},
		{".claude allowed, no file named", &model.LockAgents{Folders: []string{".claude"}}, unnamedAgentRow},
		{"a file named that is not inside its folder", &model.LockAgents{Folders: []string{".claude"},
			Hooks: []model.LockAgentHook{{Folder: ".claude", File: "settings.json"}}}, unnamedAgentRow},
	} {
		got := wiredCheck(t, map[string]string{agentSettings: settingsWired}, c.agents)
		var rows []model.NotChecked
		for _, n := range got.NotChecked {
			if strings.HasPrefix(n.Msg, "wiring not checked") {
				rows = append(rows, n)
			}
		}
		if len(rows) != 1 || rows[0].Msg != c.want || rows[0].Tool != "" {
			t.Errorf("%s: rows %+v, want the one %q naming no tool", c.name, rows, c.want)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
}

// TestAWiringThatCannotBeMadeIsOneRow: when the wiring value cannot be made
// (here a line maker that refuses a word), no line is read for, nothing is
// said missing, one row naming no tool says the wiring was not checked and
// why, and the run still ends done. Risk: a wiring that fails to build
// passes as checked, or ends a check that is otherwise sound. Planted
// failure: the error dropped, or returned as the check's.
func TestAWiringThatCannotBeMadeIsOneRow(t *testing.T) {
	t.Parallel()
	files := map[string]string{agentSettings: settingsUnwired, "Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	l.Records.Lock = &model.ProjectLock{Agents: *claudeHooked()}
	a := asked()
	a.Line = func([]string) (string, error) { return "", errors.New("a word no line can carry") }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatalf("the check ends on a wiring it cannot make: %v", err)
	}
	var rows []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "wiring") {
			rows = append(rows, n)
		}
	}
	if len(rows) != 1 || rows[0].Tool != "" || !strings.HasPrefix(rows[0].Msg, "the wiring was not checked: ") ||
		!strings.Contains(rows[0].Msg, "a word no line can carry") {
		t.Errorf("rows %+v, want one naming no tool that says the wiring was not checked and why", rows)
	}
	if f := ofKind(got, model.GateWiringMissing); len(f) != 0 || len(got.Wiring) != 0 {
		t.Errorf("wiring-missing %+v, wiring %+v, of a wiring not made", f, got.Wiring)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q, want done", got.Word())
	}
}

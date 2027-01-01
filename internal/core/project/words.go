package project

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// Words are what gragas looks for in a project's own files, as the Assets port
// holds them (core/api reads the file). The zero Words holds none: what needs
// them is then not judged, never judged to find nothing.
type Words struct {
	// ShellSettings are the variables that change how make, a shell or a
	// package manager runs what it is given.
	ShellSettings []string
	// MakeSettings are those a Makefile's own assignment may not name.
	MakeSettings []string
	// GoPathPlaces are the variables that say where GOPATH is.
	GoPathPlaces []string
	// GoPathLines are a Go project's usual lines that add the folder of its
	// programs to PATH.
	GoPathLines []string
	// OwnWrites are the lines init's own workflow writes to the environment
	// and path files of a CI job.
	OwnWrites []string
	// GoBin is the folder go install puts a program in, as a CI job's shell
	// names it, and ToolsFile the lines of the step that writes a CI job's
	// tools file, with ToolsPlace for its entries.
	GoBin, ToolsFile []string
	// ProgramEnds are what a program's file name may end in besides its name.
	ProgramEnds []string
	// ScriptLinters are the programs that lint a project's JavaScript scripts.
	ScriptLinters []string
	// GoCheckers are the programs a gate may start through go that check the
	// project and start nothing of it.
	GoCheckers []string
	// ScriptInterpreters are the programs that run scripts of a language
	// gragas does not read.
	ScriptInterpreters []string
	// HookFirstLine is the first line of a hook init prints.
	HookFirstLine string
	// Workflow is the whole GitHub workflow init prints, for a project at its
	// repository's root.
	Workflow string
	// UpgradeWorkflow is the whole GitHub workflow init prints beside it, which
	// asks once a week whether a newer release is out.
	UpgradeWorkflow string
	// Refused says why the file was not read.
	Refused string
}

// ToolsPlace is where the entries of a CI job's tools file go in its step.
const ToolsPlace = "{tools}"

// Missing is why nothing that needs the words can be judged, empty where they
// are held.
func (ws Words) Missing() string {
	switch {
	case ws.Refused != "":
		return ws.Refused
	case ws.HookFirstLine == "":
		return "this build of gragas holds no words to read a project's files with"
	}
	return ""
}

func (ws Words) notJudged() string { return "not judged: " + ws.Missing() }

// ParseWords reads the words file. A list that is absent or empty, or holds
// what is no text, is refused.
func ParseWords(data []byte) (Words, error) {
	v, err := ParseTable(data)
	doc, ok := v.(*ordered.Map)
	if err != nil {
		return Words{}, fmt.Errorf("it cannot be read: %w", err)
	}
	if !ok {
		return Words{}, errors.New("it is no mapping")
	}
	var ws Words
	var workflow, shared, asks []string
	for _, f := range []struct {
		key  string
		into *[]string
	}{
		{"shell_settings", &ws.ShellSettings},
		{"make_settings", &ws.MakeSettings},
		{"go_path_places", &ws.GoPathPlaces},
		{"go_path_lines", &ws.GoPathLines},
		{"own_writes", &ws.OwnWrites},
		{"go_bin", &ws.GoBin},
		{"tools_file", &ws.ToolsFile},
		{"program_ends", &ws.ProgramEnds},
		{"script_linters", &ws.ScriptLinters},
		{"go_checkers", &ws.GoCheckers},
		{"script_interpreters", &ws.ScriptInterpreters},
		{"workflow", &workflow},
		{"shared_job", &shared},
		{"upgrade_workflow", &asks},
	} {
		list := doc.List(f.key)
		for _, item := range list {
			s, isText := item.(string)
			if !isText || s == "" {
				return Words{}, fmt.Errorf("%s holds what is no text", f.key)
			}
			*f.into = append(*f.into, s)
		}
		if len(list) == 0 {
			return Words{}, fmt.Errorf("it lists no %s", f.key)
		}
	}
	if !slices.ContainsFunc(ws.ToolsFile, func(line string) bool { return strings.Contains(line, ToolsPlace) }) {
		return Words{}, errors.New("its tools_file has no place for the entries")
	}
	if ws.HookFirstLine = doc.Str("hook_first_line"); ws.HookFirstLine == "" {
		return Words{}, errors.New("it gives no hook_first_line")
	}
	ws.Workflow = strings.Join(workflow, "\n") + "\n"
	if ws.UpgradeWorkflow, err = upgradeWorkflow(asks, shared, workflow); err != nil {
		return Words{}, err
	}
	return ws, nil
}

// upgradeWorkflow is the text of the scheduled workflow: lines, with the lines
// of workflow from the first of shared up to the second in their place.
func upgradeWorkflow(lines, shared, workflow []string) (string, error) {
	const place = "{shared_job}"
	at := slices.Index(lines, place)
	if len(shared) != 2 || at < 0 || slices.Contains(lines[at+1:], place) {
		return "", errors.New("it gives no upgrade_workflow with the job it shares")
	}
	from, to := slices.Index(workflow, shared[0]), slices.Index(workflow, shared[1])
	if from < 0 || to < from {
		return "", errors.New("its workflow does not hold the lines shared_job names")
	}
	return strings.Join(slices.Concat(lines[:at], workflow[from:to], lines[at+1:]), "\n") + "\n", nil
}

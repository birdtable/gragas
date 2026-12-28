package project

import (
	"errors"
	"fmt"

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
	// ProgramEnds are what a program's file name may end in besides its name.
	ProgramEnds []string
	// HookFirstLine is the first line of a hook init prints.
	HookFirstLine string
	// Workflow is the whole GitHub workflow init prints, for a project at its
	// repository's root.
	Workflow string
	// Refused says why the file was not read.
	Refused string
}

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
	v, err := ordered.ParseStrict(data)
	doc, ok := v.(*ordered.Map)
	if err != nil {
		return Words{}, fmt.Errorf("it cannot be read: %w", err)
	}
	if !ok {
		return Words{}, errors.New("it is no mapping")
	}
	var ws Words
	for _, f := range []struct {
		key  string
		into *[]string
	}{
		{"shell_settings", &ws.ShellSettings},
		{"make_settings", &ws.MakeSettings},
		{"go_path_places", &ws.GoPathPlaces},
		{"go_path_lines", &ws.GoPathLines},
		{"own_writes", &ws.OwnWrites},
		{"program_ends", &ws.ProgramEnds},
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
	if ws.HookFirstLine = doc.Str("hook_first_line"); ws.HookFirstLine == "" {
		return Words{}, errors.New("it gives no hook_first_line")
	}
	if ws.Workflow = doc.Str("workflow"); ws.Workflow == "" {
		return Words{}, errors.New("it gives no workflow")
	}
	return ws, nil
}

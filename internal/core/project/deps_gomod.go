package project

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/modfile"
)

// GoModFile is the file ReadGoMod reads, from the project's root.
const GoModFile = "go.mod"

// ReadGoMod reads the requires of a go.mod, as go reads them: one row for
// each module, indirect ones included, in the file's order. A file that is
// not a modfile, or is too large, is one finding and no rows; a replace or an
// exclude is not a dependency and is not read. path names the file in a
// finding.
func ReadGoMod(path string, data []byte) ([]Dependency, []Finding) {
	if len(data) > maxManifest {
		return nil, []Finding{{Path: path, Msg: fmt.Sprintf("too large to read (over %d bytes)", maxManifest)}}
	}
	f, err := modfile.ParseLax(path, data, nil)
	if err != nil {
		return nil, []Finding{{Path: path, Line: modLine(err), Msg: "not a go.mod: " + firstLine(err.Error())}}
	}
	var rows []Dependency
	for _, r := range f.Require {
		rows = append(rows, Dependency{Name: r.Mod.Path, Version: r.Mod.Version, Ecosystem: EcosystemGo})
	}
	return rows, nil
}

// modLine is the line a modfile error names, 0 when it names none.
func modLine(err error) int {
	var list modfile.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		return list[0].Pos.Line
	}
	return 0
}

func firstLine(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	return first
}

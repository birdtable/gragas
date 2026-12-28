package coreapi

import (
	"fmt"
	"io/fs"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// builtLines are the lines lines, the build answer of m's tool, asks a person
// to add to the project's own files, each at the place it names and as wiring
// says any other line: one a row, never twice, and never written. build is what
// {build} stands for. The answer was judged (plugins.JudgeBuild).
func builtLines(m modelplugin.Tool, lines []modelplugin.AddLine, build string, w wired) ([]model.WiringLine, error) {
	var out []model.WiringLine
	seen := map[string]bool{}
	names := map[string]int{}
	for _, l := range lines {
		target, err := modelplugin.Fill(l.Target, map[string]string{modelplugin.HoleBuild: build})
		if err != nil {
			return nil, fmt.Errorf("a line of %s: %w", m.Tool, err)
		}
		// named from the project's folder, its package's folder included
		file := l.File
		if key := file + "\x00" + l.At + "\x00" + string(l.Form) + "\x00" + target; seen[key] {
			continue
		} else {
			seen[key] = true
		}
		if l.Form == modelplugin.LineFormModule {
			names[file]++
			out = append(out, moduleLines(m.Tool, target, names[file], w, file)...)
			continue
		}
		how, text := model.WiringAsValue, modelplugin.Shown(target)
		if l.Form == modelplugin.LineFormList {
			how = model.WiringAsEntry
		}
		line := model.WiringLine{Kind: model.WiringImport, Tool: m.Tool, Text: text}
		out = append(out, atPlace(line, w.in(how, file, modelplugin.Shown(l.At)), ""))
	}
	return out, nil
}

// moduleLines is the two lines of an import in a config that is a program:
// the import of target under a name at the top, and that name spread into the
// list the config exports. The name is gragas's, numbered from the second
// import of one file on. target is held to characters that close no quote.
func moduleLines(tool, target string, n int, w wired, file string) []model.WiringLine {
	name := "gragas"
	if n > 1 {
		name += strconv.Itoa(n)
	}
	top := model.WiringLine{Kind: model.WiringImport, Tool: tool, Text: "import " + name + ` from "` + modelplugin.Shown(target) + `";`}
	spread := model.WiringLine{Kind: model.WiringImport, Tool: tool, Text: "..." + name + ","}
	return []model.WiringLine{
		atPlace(top, w.in(model.WiringAsImport, file, ""), ""),
		atPlace(spread, w.in(model.WiringAsExported, file, ""), ""),
	}
}

// noteLines adds to to's notes each of lines, held to the names list as every
// other line of the wiring is.
func noteLines(lines []model.WiringLine, to *toPlace) {
	said := func(say func(string) string, at int) string {
		l := SaidWiring(say, model.ProjectWiring{Lines: slices.Clone(lines)}).Lines[at]
		text := l.Text
		// a value for a key of a config is one quoted word, so where it ends is seen
		if l.Place.At != "" {
			text = strconv.Quote(text)
		}
		return l.Tool + " needs a line, which gragas never writes: " + text + " goes in " + l.Where
	}
	for i := range lines {
		to.notes = append(to.notes, said(asIs, i))
		to.said = append(to.said, func(say func(string) string) string { return said(say, i) })
	}
}

// An AskedLines is what preset and upgrade ask a person to add to the
// project's own files, in their document.
type AskedLines struct {
	Lines []model.WiringLine `json:"lines"`
}

// askedSaid is lines as the names list lets them be said, nil for none.
func askedSaid(say func(string) string, lines []model.WiringLine) []model.WiringLine {
	if len(lines) == 0 {
		return nil
	}
	return SaidWiring(say, model.ProjectWiring{Lines: slices.Clone(lines)}).Lines
}

// projectFolder is the folder of the project below the root, as the places of
// its lines read it, or none where it cannot be read: each line then names a
// new file.
func projectFolder(repo fs.FS, folder string) fs.FS {
	if folder == "" || folder == "." {
		return repo
	}
	below, err := fs.Sub(repo, folder)
	if err != nil {
		return nil
	}
	return below
}

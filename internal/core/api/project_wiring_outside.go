package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// outsideFolder stands for the folder a person picks, in which each tool gets
// one of its own. It reads as no path.
const outsideFolder = "<folder-outside-the-project>"

// outsideLines are the lines that put a node tool outside the project, where a
// pinned find takes it: the install of its own package alone, at the version
// words pins, and its entry under tool-paths. None for a tool whose grant names
// no package below node_modules, or whose words pin no version of it.
func outsideLines(tool string, programs []modelplugin.Program, words []string, ask ProjectWiringAsk) ([]model.WiringLine, error) {
	filled, why, err := filledWords(words, ask)
	if err != nil || why != "" {
		return nil, err
	}
	for _, p := range programs {
		id, at, manifest := "", "", ""
		switch {
		case p.At != nil:
			id, at, manifest = p.At.ID, p.At.Path, p.At.Path
		case p.Script != nil:
			id, at, manifest = p.Script.ID, "node_modules/.bin/"+p.Script.ID, p.Script.Manifest
		}
		pkg := modelplugin.PackageBelow(manifest)
		if pkg == "" {
			continue
		}
		folder := outsideFolder + "/" + tool
		for _, w := range filled {
			version, ok := strings.CutPrefix(w, pkg+"@")
			if !ok || version == "" || strings.Trim(version[:1], "0123456789") != "" {
				continue
			}
			install := model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: "npm install --prefix " + folder + " " + w}
			install.Place = model.WiringPlace{How: model.WiringAsCommand}
			install.Where = "a shell, run once: " + pkg + " alone goes outside the project for gragas, and its plugins and shared configs stay in the project"
			named := model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: id + "@" + version + ": " + folder + "/" + at}
			named.Place = model.WiringPlace{How: model.WiringAsEntry}
			named.Where = "the settings file, under tool-paths and then " + string(ask.Root) + ", or " + toolsEntry(ask.ToolsFile)
			return []model.WiringLine{install, named}, nil
		}
	}
	return nil, nil
}

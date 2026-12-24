package coreapi

import (
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// importLines are the lines that import m's preset files into the project's
// config: the first file's as wiring.import says it, each further file's as its
// own import does.
func importLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk, w wired) ([]model.WiringLine, error) {
	var imports []modelplugin.PresetImport
	if m.Wiring != nil && m.Wiring.Import != nil {
		imports = append(imports, modelplugin.PresetImport(*m.Wiring.Import))
	}
	if m.Preset != nil {
		for _, x := range m.Preset.More {
			if x.Import != nil {
				imports = append(imports, *x.Import)
			}
		}
	}
	var out []model.WiringLine
	names := 0
	for _, im := range imports {
		text, err := modelplugin.Fill(im.Target, map[string]string{modelplugin.HoleBuild: buildName(m.Locate, ask.Package)})
		if err != nil {
			return nil, fmt.Errorf("the extends line of %s: %w", tool, err)
		}
		if im.Form == modelplugin.WiringFormModule {
			names++
			out = append(out, moduleLines(tool, text, names, w, m.Config)...)
			continue
		}
		line := model.WiringLine{Kind: model.WiringImport, Tool: tool, Text: modelplugin.Shown(text)}
		out = append(out, atPlace(line, w.config(m.Config, howAt(im.Form), modelplugin.Shown(im.At)), ""))
	}
	return out, nil
}

// moduleLines is the two lines of an import in a config that is a program:
// the import of target under a name at the top, and that name spread into the
// list the config exports. The name is gragas's, numbered from the second
// import on. target is a held package name and a path of the schema's
// characters, so it closes no quote.
func moduleLines(tool, target string, n int, w wired, c *modelplugin.ToolConfig) []model.WiringLine {
	name := "gragas"
	if n > 1 {
		name += strconv.Itoa(n)
	}
	top := model.WiringLine{Kind: model.WiringImport, Tool: tool, Text: "import " + name + ` from "` + modelplugin.Shown(target) + `";`}
	spread := model.WiringLine{Kind: model.WiringImport, Tool: tool, Text: "..." + name + ","}
	return []model.WiringLine{
		atPlace(top, w.config(c, model.WiringAsImport, ""), ""),
		atPlace(spread, w.config(c, model.WiringAsExported, ""), ""),
	}
}

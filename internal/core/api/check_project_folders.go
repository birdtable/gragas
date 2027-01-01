package coreapi

// A tool's configs compared a folder at a time, for a plugin that is handed
// what the tool prints: a print names no config, and a tool takes the nearest
// one, so each folder's files are held for the packages they govern alone.

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// maxFolders is the most folders with a config of one tool that a check
// compares: each costs runs of the tool.
const maxFolders = 48

// unitConfig is a config of a tool that a unit keeps of its own.
type unitConfig struct {
	// dir is the unit's folder, which its name was looked for in: the file may
	// lie in a folder below it.
	dir, name string
	data      []byte
	// unread is a file that is there and could not be read, which is a row.
	unread bool
}

// filesOf are the files of configs that were read, as a plugin takes them.
func filesOf(configs []unitConfig) []plugin.File {
	var out []plugin.File
	for _, f := range configs {
		if !f.unread {
			out = append(out, plugin.File{Path: path.Join(f.dir, f.name), Data: bytesOfFile(f.data)})
		}
	}
	return out
}

// sayNoConfig is the row of a tool that no config was found of, where all says
// that each was looked for: configs alone hold the own lines of a tool that
// cannot extend and has nothing built in, and of one that is compared a folder
// at a time. It ends no run.
func (c *placedCheck) sayNoConfig(tool string, all bool) {
	m := c.from.manifests[tool]
	if all && len(c.from.linters[tool]) > 0 && (!m.Extends || slices.Contains(m.Needs, plugin.FeatureBuiltResults)) {
		c.unchecked("no config of " + tool + " was found")
	}
}

// configFolderOf is one folder that holds a config of a tool.
type configFolderOf struct {
	dir     string
	configs []unitConfig
	// unread is whether one of them could not be read, so that nothing is said
	// of the packages the folder governs.
	unread bool
}

// compared is one answer of a compare: own is the path of the project's file
// that a finding with no file of its own blames, and files are the project's
// files that were compared.
type compared struct {
	own   string
	files []plugin.File
	got   plugin.CompareResponse
}

// answersOf is pl's comparison of tool, as check and upgrade both ask it: what
// a tool prints names no config, so a tool compared by it is asked a folder at
// a time. own is the path of the project's own file, and all is as
// compareFolders says it.
func (c *placedCheck) answersOf(ctx context.Context, tool string, pl port.Plugin, req plugin.CompareRequest, own string, configs []unitConfig) ([]compared, bool, error) {
	if len(configs) > 0 && printedBy(pl) {
		return c.compareFolders(ctx, tool, pl, req, configs)
	}
	if pl != nil && projectConfigs(pl.Manifest()) {
		c.sayUngoverned(tool, pl.Manifest(), configs, req.Packages)
	}
	got, err := c.compareOnce(ctx, tool, pl, req)
	if err != nil {
		return nil, false, err
	}
	return []compared{{own: own, files: req.Own, got: got}}, true, nil
}

// printedBy says whether pl is handed what its tool prints.
func printedBy(pl port.Plugin) bool {
	return pl != nil && slices.Contains(pl.Manifest().Needs, plugin.FeatureBuiltResults)
}

// compareFolders asks pl to compare each folder of configs alone: its files,
// what the tool prints of them, and the packages whose nearest such folder it
// is. The placed files are printed once. A package with none is a row, and what
// a folder could not be compared for is a row of its own. all is whether every
// folder was compared.
func (c *placedCheck) compareFolders(ctx context.Context, tool string, pl port.Plugin, req plugin.CompareRequest, configs []unitConfig) (out []compared, all bool, err error) {
	if req.BuiltResults, err = c.builtPrints(ctx, tool, req.Built); err != nil {
		return nil, false, err
	}
	folders := c.configFolders(tool, pl.Manifest().Locate, configs)
	governed := c.governed(tool, folders, req.Packages)
	all = true
	asked, over := 0, 0
	for _, f := range folders {
		if f.unread {
			all = false
			continue
		}
		if asked == maxFolders {
			over++
			continue
		}
		asked++
		one := req
		one.Own, one.Packages = filesOf(f.configs), governed[f.dir]
		got, err := c.compareFolder(ctx, tool, pl, one)
		switch {
		case notHeld(err) != nil:
			return nil, false, err
		case err != nil:
			all = false
			c.failedBy(tool, "the own lines of "+tool+" in "+folderOrRoot(f.dir)+" were not held to release "+c.l.Pin.Version+"'s: ", err.Error(), err, rowsFolder(f.dir, len(folders), one.Packages))
		default:
			out = append(out, compared{own: one.Own[0].Path, files: one.Own, got: got})
		}
	}
	if over > 0 {
		all = false
		says := fmt.Sprintf("%d folders with a config of %s were", over, tool)
		if over == 1 {
			says = "1 folder with a config of " + tool + " was"
		}
		c.failed(tool, fmt.Sprintf("%s not compared: a check compares %d at most", says, maxFolders))
	}
	return out, all, nil
}

// compareFolder is pl's answer to req, whose files are those of one folder.
func (c *placedCheck) compareFolder(ctx context.Context, tool string, pl port.Plugin, req plugin.CompareRequest) (plugin.CompareResponse, error) {
	var err error
	if req.Results, err = c.ownPrints(ctx, tool, req.Own); err != nil {
		return plugin.CompareResponse{}, err
	}
	return comparedBy(ctx, pl, req)
}

// configFolders are the folders of configs, which come a unit at a time. The
// manifest of the package manager, which locate names, is a config only where it
// holds the tool's name as a key at its top.
func (c *placedCheck) configFolders(tool string, locate *plugin.Locate, configs []unitConfig) []configFolderOf {
	var out []configFolderOf
	for _, f := range configs {
		if !f.unread && locate != nil && locate.Npm != nil && f.name == locate.Npm.Manifest {
			held, err := holdsKey(f.data, tool)
			if err != nil {
				c.failed(tool, "a config of "+tool+" was not compared: "+path.Join(f.dir, f.name)+" is not a JSON object, so whether it holds one is not known")
				f.unread = true
			} else if !held {
				continue
			}
		}
		if len(out) == 0 || out[len(out)-1].dir != f.dir {
			out = append(out, configFolderOf{dir: f.dir})
		}
		last := &out[len(out)-1]
		last.configs, last.unread = append(last.configs, f), last.unread || f.unread
	}
	return out
}

// holdsKey says whether the JSON object data holds key at its top.
func holdsKey(data []byte, key string) (bool, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return false, fmt.Errorf("read the top of a JSON file: %w", err)
	}
	_, held := top[key]
	return held, nil
}

// governed parts packages among folders by the nearest one, at or above each.
// One that has none, and that the rulebook gives the tool something in, is a
// row that names no tool.
func (c *placedCheck) governed(tool string, folders []configFolderOf, packages []plugin.BuildPackage) map[string][]plugin.BuildPackage {
	held := map[string]bool{}
	for _, f := range folders {
		held[f.dir] = true
	}
	out := map[string][]plugin.BuildPackage{}
	for _, p := range packages {
		at := p.Folder
		for at != "" && !held[at] {
			at = parentOf(at)
		}
		if held[at] {
			out[at] = append(out[at], p)
		} else if len(p.Entries) > 0 {
			c.unchecked("no config of " + tool + " was found for " + folderOrRoot(p.Folder))
		}
	}
	return out
}

// parentOf is the folder dir lies in, "" for the root.
func parentOf(dir string) string {
	if up := path.Dir(dir); up != "." {
		return up
	}
	return ""
}

// folderOrRoot is the folder dir as a row says it. What a row must hide or escape
// of it is done to every row of the check at its end.
func folderOrRoot(dir string) string {
	if dir == "" {
		return "the root"
	}
	return dir
}

// judgeAll judges each answer by its own file, and says whether every file was
// read and seen whole. all is whether nothing was left uncompared: only then,
// and only where no folder's lines make it looser, is a rule stricter.
func (c *placedCheck) judgeAll(tool string, built []project.PlaceFile, answers []compared, all bool) bool {
	var joined plugin.CompareResponse
	for _, a := range answers {
		c.judgeCompared(tool, a.own, a.files, a.got)
		joined.Lines = append(joined.Lines, a.got.Lines...)
		joined.Missing = append(joined.Missing, a.got.Missing...)
		joined.Unread = append(joined.Unread, a.got.Unread...)
		joined.Unseen = append(joined.Unseen, a.got.Unseen...)
	}
	if all {
		c.noteStricter(tool, built, joined)
	}
	return all && len(joined.Unread) == 0 && len(joined.Unseen) == 0
}

// compareOnce is pl's answer to req, which holds every file of the project's.
func (c *placedCheck) compareOnce(ctx context.Context, tool string, pl port.Plugin, req plugin.CompareRequest) (plugin.CompareResponse, error) {
	if printedBy(pl) {
		var err error
		if req.Results, err = c.ownPrints(ctx, tool, req.Own); err != nil {
			return plugin.CompareResponse{}, err
		}
		if req.BuiltResults, err = c.builtPrints(ctx, tool, req.Built); err != nil {
			return plugin.CompareResponse{}, err
		}
	}
	return comparedBy(ctx, pl, req)
}

package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// judgeReads holds what a manifest says gragas reads of the project.
func judgeReads(m plugin.Tool) error {
	if err := judgeCounted(m.Counted); err != nil {
		return err
	}
	return judgeConfig(m.Tool, m.Config)
}

// judgeConfig holds config to the names it may open: each of files and beside
// is one name of one folder, never git's or gragas's own, and given once; a
// set's word is given once. tool is the manifest's tool.
func judgeConfig(tool string, c *plugin.ToolConfig) error {
	if c == nil {
		return nil
	}
	var seen []string
	for _, list := range []struct {
		at    string
		names []string
	}{{"/config/files", c.Files}, {"/config/beside", c.Beside}} {
		for i, name := range list.names {
			at := fmt.Sprintf("%s/%d", list.at, i)
			if err := judgeConfigName(at, name, "."+tool+".toml"); err != nil {
				return err
			}
			if slices.ContainsFunc(seen, func(s string) bool { return model.SameName(s, name) }) {
				return &ManifestError{Path: at, Why: plugin.Shown(name) + " is given twice"}
			}
			seen = append(seen, name)
		}
	}
	if r := c.RuleFiles; r != nil {
		if err := judgeConfigName("/config/rule_files/as", r.As, ""); err != nil {
			return err
		}
	}
	if s := c.Sets; s != nil {
		for i, w := range s.Of {
			if slices.ContainsFunc(s.Of[:i], func(o plugin.ConfigWord) bool { return o.Word == w.Word }) {
				return &ManifestError{Path: fmt.Sprintf("/config/sets/of/%d/word", i), Why: plugin.Shown(w.Word) + " is given twice"}
			}
		}
	}
	return nil
}

// judgeConfigName refuses a name that is not one plain name of a folder, or
// that git or gragas reads as its own. A name that begins with .git passes when
// it is own, byte for byte: the file named for the plugin's own tool, which
// gragas reads to compare and git gives no meaning. An empty own passes none.
func judgeConfigName(at, name, own string) error {
	if len(name) > maxPlaceName || !placeName.MatchString(name) {
		return &ManifestError{Path: at, Why: plugin.Shown(name) + " is not one plain name of a file"}
	}
	toolsOwn := name == own && strings.HasPrefix(name, ".git")
	if gitsOwn(name) && !toolsOwn || strings.EqualFold(name, ".gragas") {
		return &ManifestError{Path: at, Why: plugin.Shown(name) + " is a name git or gragas reads as its own"}
	}
	return nil
}

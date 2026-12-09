package coreapi

import (
	"context"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// toolFileChecks counts the tool's own baseline file of each baseline that
// points at one (spec S60), as the baseline's tool's plugin says to count it,
// and adds a finding where the file counts more than the record holds: a
// count may only shrink, so a tool's file is held to its record as the record
// is held to the merge base. The plugin is the one the check picks for the
// tool by the book's tested set, its manifest's baseline the only rule read;
// the file is read from the repository through tree, confined to it, as one
// name of at most project.MaxToolFile bytes, and is never written, and no
// program runs to count it. A file that cannot be counted, for no plugin, a
// plugin whose manifest says not how, a read that fails or a count refused,
// is a row naming no tool, as a growth that cannot be judged is in
// baselineChecks, so the check still ends done.
func toolFileChecks(ctx context.Context, tree port.Tree, l project.Loaded, plugins AuditPlugins, tested *model.Tested, out model.ProjectCheck) model.ProjectCheck {
	hows := map[string]toolCounting{}
	for _, b := range l.Records.Baselines.Baselines {
		if b.ToolFile == "" {
			continue
		}
		how, ok := hows[b.Tool]
		if !ok {
			how = countingOf(ctx, plugins, b.Tool, tested)
			hows[b.Tool] = how
		}
		n, why := countToolFile(tree, l.Root, b.ToolFile, how)
		if plugins.Writer != nil {
			if err := plugins.Writer.Replace(l.Root, b.ToolFile, []byte("{}")); err != nil {
				return out
			}
		}
		switch {
		case why != "":
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the count in " + b.ToolFile + ", the " + b.Tool + " baseline file that baseline " + b.ID + " points at, was not checked: " + why})
		case n > b.Count:
			out.Findings = append(out.Findings, gateFinding(model.GateBaselineGrown, "baseline "+b.ID, b.ToolFile, 0,
				baselineSays(b)+": its tool file "+b.ToolFile+" counts "+strconv.Itoa(n)+", above the record's count of "+strconv.Itoa(b.Count)+"; a count may only shrink",
				"fix the new "+b.Tool+" findings rather than add them to "+b.ToolFile+", so that it counts "+strconv.Itoa(b.Count)+" or fewer"))
		}
	}
	return out
}

// toolCounting is how a tool's baseline file is counted, or why it cannot be.
type toolCounting struct {
	how *plugin.ToolBaseline
	why string
}

// countingOf is the baseline of the manifest of tool's plugin, the one the
// check picks for it by tested; the plugin is closed once its manifest is
// read, and no call is made to it.
func countingOf(ctx context.Context, plugins AuditPlugins, tool string, tested *model.Tested) toolCounting {
	if plugins.Root == "" {
		return toolCounting{why: noPluginFor([]string{tool}, "its baseline file cannot be counted").Error()}
	}
	p, found, err := pluginOf(ctx, plugins.Plugins, plugins.Root, tool, tested)
	switch {
	case err != nil:
		return toolCounting{why: err.Error()}
	case !found:
		return toolCounting{why: noPluginFor([]string{tool}, "its baseline file cannot be counted").Error()}
	}
	how := p.Manifest().Baseline
	if err := p.Close(); err != nil {
		return toolCounting{why: "the plugin of " + tool + " could not be closed: " + err.Error()}
	}
	if how == nil {
		return toolCounting{why: "the plugin of " + tool + " says not how to count its baseline file: its manifest holds no baseline"}
	}
	return toolCounting{how: how}
}

// countToolFile is the count of the file at name in root, as c says, or why
// there is none. The file is read as its one name, so no hard link makes it
// another file's bytes, and never past project.MaxToolFile bytes.
func countToolFile(tree port.Tree, root model.Root, name string, c toolCounting) (int, string) {
	if c.why != "" {
		return 0, c.why
	}
	data, err := tree.ReadSoleWithin(root, name, project.MaxToolFile)
	if err != nil {
		return 0, "it cannot be read: " + err.Error()
	}
	n, err := project.CountToolFile(name, data, *c.how)
	if err != nil {
		return 0, err.Error()
	}
	return n, ""
}

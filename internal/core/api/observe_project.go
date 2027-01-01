package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// toolConfig is what one read of a tool's config gave.
type toolConfig struct {
	// Files are the config files read, each from the repository's root.
	Files   []string
	Entries []plugin.Entry
	// FileOf is the file of each entry by its key, for a tool that keeps each
	// rule in a file of its own.
	FileOf map[string]string
	// FilesOf is every such file of each entry by its key.
	FilesOf map[string][]string
	// Unread is each file or folder passed over, with why.
	Unread []string
	// Unsure is why no entry read is sure to hold, "" for no reason.
	Unsure string
	// Utils is the key by which the config names folders of rules that an entry
	// may refer to, "" where it sets none.
	Utils string
	// Uncompared is why the entries say nothing, "" when they do.
	Uncompared string
	// Unbuilt is, by key, why a setting of the release's side is not judged:
	// no build gave the value the pin's change gives it.
	Unbuilt map[string]string
	// Untracked is the file, as a word of a command line, that git does not
	// track, where that is all Uncompared says.
	Untracked string
	// Held are the placed files the config holds, paths of the root, as the
	// plugin read them.
	Held []string
	// Missing is why the tool has no config at all, "" where it has one: it
	// is read, and sets nothing.
	Missing string
	// Unrun and Refused are audit.NotRun of the error Uncompared says.
	Unrun, Refused bool
	// Uninstalled is audit.NotChecked's of that error.
	Uninstalled bool
}

// toolReader reads the configs of one tool by its approved plugin, whose
// manifest says where they are.
type toolReader struct {
	tree     port.Tree
	l        project.Loaded
	manifest plugin.Tool
	entries  audit.Entries
	// unlisted is why a preset file of the release was not read, by name.
	unlisted map[string]string
}

// observe is the tool's config as it applies in unit, a folder from the
// repository's root: the file the tool is run with, where the release places
// one and names it on the command line; else the nearest of the names the tool
// looks for, from unit up to the root.
func (r toolReader) observe(ctx context.Context, unit string, target plugin.Target) (toolConfig, error) {
	file, missing, why, err := r.configFile(unit)
	if err != nil || why != "" {
		return toolConfig{Uncompared: why}, err
	}
	if missing != "" {
		return toolConfig{Files: []string{file}, Missing: missing}, nil
	}
	data, err := r.tree.Read(r.l.Root, file)
	if err != nil {
		return toolConfig{Files: []string{file}, Uncompared: file + " cannot be read: " + err.Error()}, nil
	}
	if c := r.manifest.Config; c != nil && c.RuleFiles != nil {
		return r.ruleConfig(ctx, file, data)
	}
	got, err := r.ask(ctx, target, file, data)
	got.Files = []string{file}
	return got, err
}

// placedName is the file the tool is run with by words of its command line, ""
// for a tool that takes none so.
func (r toolReader) placedName() string {
	if s := r.manifest.Setting; s != nil && s.Argv != nil {
		return s.Argv.File
	}
	return ""
}

// placedOf is where the file name of tool is placed in the project.
func placedOf(l project.Loaded, tool, name string) string {
	// The pin lies in .gragas below the project's folder.
	return path.Join(path.Dir(path.Dir(l.PinPath)), ".gragas/presets", tool, name)
}

// configFile is the file observe reads in unit. missing is why there is none,
// file then the one looked for; why is why which one is read is not known.
func (r toolReader) configFile(unit string) (file, missing, why string, err error) {
	tool, placed := r.manifest.Tool, ""
	if name := r.placedName(); name != "" {
		placed = placedOf(r.l, tool, name)
		switch _, err := r.tree.Stat(r.l.Root, placed); {
		case err == nil:
			return placed, "", "", nil
		case !errors.Is(err, fs.ErrNotExist):
			return "", "", "", fmt.Errorf("look for %s: %w", placed, err)
		}
	}
	c := r.manifest.Config
	if c == nil && placed == "" || c != nil && len(c.Files) == 0 && len(c.Beside) == 0 {
		return "", "", "the plugin of " + tool + " names no config file", nil
	}
	if c == nil {
		return placed, "there is no " + placed, "", nil
	}
	beside, err := r.nearest(unit, c.Beside)
	if err != nil {
		return "", "", "", err
	}
	if beside != "" {
		return "", "", beside + " is there, which " + tool + " may read in place of " + strings.Join(c.Files, ", "), nil
	}
	if file, err = r.nearest(unit, c.Files); err != nil {
		return "", "", "", err
	}
	repo, err := r.tree.FS(r.l.Root)
	if err != nil {
		return "", "", "", fmt.Errorf("open the repository: %w", err)
	}
	if why = otherCase(repo, unit, configFolder(file, c.Files), tool, slices.Concat(c.Files, c.Beside)); why != "" || file != "" {
		if why != "" {
			file = ""
		}
		return file, "", why, nil
	}
	if len(c.Files) == 0 {
		return "", "", "the plugin of " + tool + " names no config file", nil
	}
	return c.Files[0], "there is no " + strings.Join(c.Files, ", "), "", nil
}

// nearest is the file of names that holds in unit; "" for none.
func (r toolReader) nearest(unit string, names []string) (string, error) {
	tool := r.manifest.Tool
	got, err := project.ConfigSet(r.tree, r.l, []project.ToolFiles{{Tool: tool, Files: names}}, unit)
	if err != nil {
		return "", fmt.Errorf("find the config of %s: %w", tool, err)
	}
	if len(got) == 0 {
		return "", nil
	}
	return got[0].Path, nil
}

// ruleConfig is the rules of the rule files the config at file names.
func (r toolReader) ruleConfig(ctx context.Context, file string, data []byte) (toolConfig, error) {
	repo, err := r.tree.FS(r.l.Root)
	if err != nil {
		return toolConfig{}, fmt.Errorf("open the repository: %w", err)
	}
	read, why, err := audit.ReadRules(ctx, repo, r.entries, audit.RuleConfig{Tool: r.manifest.Tool, File: file, Data: data, Rules: ruleFilesModel(*r.manifest.Config.RuleFiles)})
	if err != nil {
		return toolConfig{}, fmt.Errorf("read the rules %s names: %w", file, err)
	}
	out := toolConfig{Files: []string{file}, Unread: read.Unread, Unsure: read.Unsure, Utils: read.Utils, Uncompared: why, Unrun: read.Unrun, Refused: read.Refused, Uninstalled: read.Uninstalled, FileOf: map[string]string{}, FilesOf: map[string][]string{}}
	for _, f := range read.Found {
		out.Entries = append(out.Entries, f.Entry)
		// ReadRules names a file from the config's folder.
		at := path.Join(path.Dir(file), f.File)
		out.FileOf[f.Entry.Key] = at
		if !slices.Contains(out.FilesOf[f.Entry.Key], at) {
			out.FilesOf[f.Entry.Key] = append(out.FilesOf[f.Entry.Key], at)
		}
		if !slices.Contains(out.Files, at) {
			out.Files = append(out.Files, at)
		}
	}
	return out, nil
}

func ruleFilesModel(c plugin.ConfigRules) model.RuleFiles {
	out := model.RuleFiles{Dirs: c.Dirs, Ext: c.Ext, As: c.As, Unsure: c.Unsure}
	if c.Utils != nil {
		out.Utils = *c.Utils
	}
	return out
}

// ask is the plugin's entries of one config. A plugin that cannot say leaves it
// Uncompared; only a read gragas does not hold ends the command.
func (r toolReader) ask(ctx context.Context, target plugin.Target, name string, data []byte) (toolConfig, error) {
	call, version, why := r.entries(r.manifest.Tool)
	if why != "" {
		return toolConfig{Uncompared: why}, nil
	}
	text := string(data)
	if strings.ToValidUTF8(text, "") != text {
		return toolConfig{Uncompared: name + " is not UTF-8 text"}, nil
	}
	got, err := call(ctx, plugin.PlanRequest{
		ToolVersion: version, Have: []plugin.Result{}, For: plugin.ForConfig, Target: target,
		Config: []plugin.Config{{Path: name, Data: &plugin.Bytes{Text: &text}}},
	})
	switch {
	case errors.Is(err, port.ErrNotHeld):
		return toolConfig{}, fmt.Errorf("read %s: %w", name, err)
	case err != nil:
		unrun, refused := audit.NotRun(err)
		return toolConfig{Uncompared: err.Error(), Untracked: untrackedIn(err), Unrun: unrun, Refused: refused, Uninstalled: errors.Is(err, port.ErrNoPackages)}, nil
	}
	return toolConfig{Entries: got.Entries, Held: got.Held}, nil
}

// boundEntry is what rules stand behind one entry of a tool at a target.
type boundEntry struct {
	Tool   string
	Target model.TargetType
	link.HeldEntry
	// options is what each rule's binding that sets the entry on brings.
	options []ruleOptions
	// membersAdd is the MembersAdd of those bindings.
	membersAdd []string
}

// ruleOptions is the options one binding of a rule brings to an entry.
type ruleOptions struct {
	rule    model.RuleID
	options map[string]any
}

// joinBound is out with rule's binding bd in the entry of its tool, target and
// key.
func joinBound(out []boundEntry, rule model.RuleID, bd model.Binding) []boundEntry {
	at := slices.IndexFunc(out, func(e boundEntry) bool { return e.Tool == bd.Tool && e.Target == bd.Target && e.Key == bd.Key })
	if at < 0 {
		out = append(out, boundEntry{Tool: bd.Tool, Target: bd.Target, Key: bd.Key})
		at = len(out) - 1
	}
	out[at].membersAdd = bd.MembersAdd
	if bd.Severity != model.SeverityOff {
		out[at].On = true
		out[at].options = append(out[at].options, ruleOptions{rule: rule, options: bd.Options})
	}
	if !slices.Contains(out[at].Rules, rule) {
		out[at].Rules = append(out[at].Rules, rule)
	}
	return out
}

// boundIn is the entries that rules of b stand behind: the bindings below the
// review rung that takes holds of the active and trial rules, those of one
// tool, target and key joined, in the book's order.
func boundIn(b model.Book, takes func(model.Rule, model.Binding) bool) []boundEntry {
	var out []boundEntry
	for _, rule := range b.Rules {
		if rule.Status != model.Active && rule.Status != model.Trial {
			continue
		}
		for _, bd := range rule.Bindings {
			if bd.Rung >= model.MaxRung || bd.Tool == "" || bd.Key == "" || bd.Tool == audit.Program && audit.Computed(bd.Key) || !takes(rule, bd) {
				continue
			}
			out = joinBound(out, rule.ID, bd)
		}
	}
	return out
}

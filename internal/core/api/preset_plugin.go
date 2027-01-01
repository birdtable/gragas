package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// presetPlugins are the plugins that write the presets of root, by tool,
// opened: of each tool the one plugin chosenPlugins chooses (the same as the
// rank and the import choose), where its manifest has a preset. A tool whose
// chosen plugin has no preset has none: no other
// plugin of the tool writes it, and the book is not ready. A plugin that is
// refused or fails to open ends the run, for a refusal gives no manifest and
// cannot be told from a tampered plugin of this tool (fail
// closed). The caller closes each.
func presetPlugins(ctx context.Context, p port.Ports, root model.Root, tested *model.Tested) (map[string]port.Plugin, error) {
	chosen, _, _, err := presetChoice(ctx, p, root, tested)
	return chosen, err
}

// presetChoice is presetPlugins with the ref each was opened by, by tool, and
// in bare the ref of each tool's chosen plugin that writes no preset.
func presetChoice(ctx context.Context, p port.Ports, root model.Root, tested *model.Tested) (served map[string]port.Plugin, refOf, bare map[string]model.PluginRef, err error) {
	chosen, refOf, err := choosePlugins(ctx, p.Plugins, root, tested)
	if err != nil {
		return nil, nil, nil, err
	}
	bare = map[string]model.PluginRef{}
	for _, tool := range canon.SortedKeys(chosen) {
		if chosen[tool].Manifest().Build != nil {
			continue
		}
		pl := chosen[tool]
		bare[tool] = refOf[tool]
		delete(chosen, tool)
		delete(refOf, tool)
		if err := pl.Close(); err != nil {
			return nil, nil, nil, errors.Join(fmt.Errorf("the plugin of %s could not be closed: %w", tool, err), closePresetPlugins(chosen))
		}
	}
	return chosen, refOf, bare, nil
}

// closePresetPlugins closes every plugin of by and answers what failed.
func closePresetPlugins(by map[string]port.Plugin) error {
	var errs []error
	for _, tool := range canon.SortedKeys(by) {
		if err := by[tool].Close(); err != nil {
			errs = append(errs, fmt.Errorf("the plugin of %s could not be closed: %w", tool, err))
		}
	}
	return errors.Join(errs...)
}

// generatePresets is the preset files of book as a whole: the one place the
// presets are made, which presetFiles (the files a run writes) and presetsOf
// (what a rule change would write) both take their files from. Every file is
// written by the Preset of the plugin that serves its tool, over the bindings
// that chain, the book's own as its check derives it, does not withhold: a
// tool no plugin serves has none, and presetFiles refuses a book that binds
// one. The files are in the order of the tool and path, and the notes are those
// of the entries the plugins were not given (link.Shippable). A rulebook's own
// run passes served through toldOwn.
func generatePresets(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) (link.Generated, error) {
	files, notes, err := pluginPresetFiles(ctx, p, root, book, chain, served)
	if _, refused := errors.AsType[*presetsRefused](err); err != nil && !refused {
		return link.Generated{}, err
	}
	slices.SortFunc(files, func(a, b link.PresetFile) int {
		return canon.Compare(path.Join(a.Tool, a.File.Path), path.Join(b.Tool, b.File.Path))
	})
	slices.SortFunc(notes, func(a, b project.Said) int { return strings.Compare(a(asIs), b(asIs)) })
	out := link.Generated{Files: files, Notes: eachSaid(notes, asIs)}
	for _, note := range notes {
		out.Said = append(out.Said, note)
	}
	return out, err
}

// targetsOf answers the targets each manifest of served names, and whether the
// tool is one of them.
func targetsOf(served map[string]port.Plugin) func(tool string) ([]model.TargetType, bool) {
	return func(tool string) ([]model.TargetType, bool) {
		pl, ok := served[tool]
		if !ok {
			return nil, false
		}
		return targetTypes(pl.Manifest()), true
	}
}

// targetTypes are the targets m names, as a book's bindings name them.
func targetTypes(m plugin.Tool) []model.TargetType {
	var ts []model.TargetType
	for _, t := range m.Targets {
		ts = append(ts, model.TargetType(t))
	}
	return ts
}

// shippableBy is link.Shippable over the book and its chain for the tools of
// served.
func shippableBy(book model.Book, chain model.Chain, served map[string]port.Plugin) (map[string][]link.Entry, []string) {
	return link.Shippable(book, chain, func(tool string) bool { _, ok := served[tool]; return ok }, targetsOf(served))
}

// shippedBy is each binding the presets of served ship, with the file its
// tool's manifest names, in the order of tool, key and rule: what explain
// says of where an entry went. Only a read of the files says which of several
// holds a key, and explain starts no tool, so a tool of several is "one of"
// them all, in the manifest's order, never the first alone.
func shippedBy(book model.Book, chain model.Chain, served map[string]port.Plugin) []link.Shipped {
	by, _ := shippableBy(book, chain, served)
	var out []link.Shipped
	for _, tool := range canon.SortedKeys(by) {
		files := served[tool].Manifest().Build.Names
		file := strings.Join(files, ", ")
		if len(files) > 1 {
			file = "one of " + file
		}
		released := slices.DeleteFunc(by[tool], func(e link.Entry) bool { return !e.Released() })
		out = append(out, link.ShippedRows(released, file)...)
	}
	return out
}

// pluginPresetFiles is the preset files of each tool of served that the book
// binds, written by the plugin's build over the bindings that ship
// (releaseBuild). The answer is held to the manifest (plugins.JudgeBuild), and
// each file that is loaded is written at presets/<tool>/<path>, copied once
// where the manifest does not extend.
func pluginPresetFiles(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) ([]link.PresetFile, []project.Said, error) {
	shipped, unshipped := shippableBy(book, chain, served)
	notes, err := unplaced(book, shipped, unshipped)
	if err != nil {
		return nil, nil, err
	}
	var out []link.PresetFile
	asked := askBuilds(ctx, p, root, book, served, shipped)
	var refused presetsRefused
	for i, got := range asked.answers {
		tool, m := asked.tools[i], served[asked.tools[i]].Manifest()
		if err := asked.failed[i]; err != nil {
			failed := presetFailed(tool, asked.asked[i], err)
			if !refused.add(tool, asked.asked[i], err, failed) {
				return nil, nil, failed
			}
			continue
		}
		if err := judgeReleaseBuild(m, asked.packages[i], got); err != nil {
			return nil, nil, fmt.Errorf("%s answered a build that is refused: %w", tool, maskedFrom(served[tool], err))
		}
		for _, n := range got.NotDone {
			notes = append(notes, func(say func(string) string) string {
				return say(tool) + " does not do " + plugin.Shown(say(n.What)) + " of " + say(n.Rule) + ": " + plugin.Shown(say(n.Why))
			})
		}
		out = append(out, presetFilesOf(tool, m, got)...)
	}
	if asked.unasked != nil {
		return nil, nil, asked.unasked
	}
	if len(refused.Refused) > 0 {
		return out, notes, &refused
	}
	return out, notes, nil
}

// judgeBuild is plugins.JudgeBuild with the manifest's build.names read as
// patterns.
func judgeBuild(m plugin.Tool, asked []plugin.BuildPackage, got plugin.BuildResponse) error {
	var names []pathglob.Glob
	if m.Build != nil {
		for i, n := range m.Build.Names {
			g, err := pathglob.Parse(n)
			if err != nil {
				return &plugin.AnswerError{Why: fmt.Sprintf("the manifest's build.names[%d] is no pattern", i)}
			}
			names = append(names, g)
		}
	}
	// Join keeps the refusal's own words and its type.
	return errors.Join(plugins.JudgeBuild(m, project.PlaceFile{Tool: m.Tool}.Path(), asked, got, func(path string) bool {
		return slices.ContainsFunc(names, func(g pathglob.Glob) bool { return g.Match(path) })
	}))
}

// judgeReleaseBuild is judgeBuild of a release's build, which is always
// given entries: an answer that loads no file and names nothing it does not do
// would ship the tool with none of them, so it is refused.
func judgeReleaseBuild(m plugin.Tool, asked []plugin.BuildPackage, got plugin.BuildResponse) error {
	if err := judgeBuild(m, asked, got); err != nil {
		return err
	}
	if len(got.NotDone) == 0 && !slices.ContainsFunc(got.Files, func(f plugin.BuiltFile) bool { return f.Role == plugin.RoleBuilt }) {
		return &plugin.AnswerError{Path: "/files", Why: "the answer holds no file the tool loads, and names nothing it does not do"}
	}
	return nil
}

// presetFilesOf is the files of an answer plugins.JudgeBuild passed that the
// tool loads; one that is only shown is no preset file.
func presetFilesOf(tool string, m plugin.Tool, got plugin.BuildResponse) []link.PresetFile {
	var out []link.PresetFile
	for _, f := range got.Files {
		if f.Role != plugin.RoleBuilt {
			continue
		}
		pf := link.PresetFile{File: model.File{Path: f.Path, Data: []byte(f.Text)}, Tool: tool, CopyOnce: !m.Extends}
		if m.Build.Mark {
			pf.Mark = link.Mark()
		}
		out = append(out, pf)
	}
	return out
}

// presetInputs is each of inputs, the ones the manifest names, read from the tool's folder in
// the rulebook's presets; one that is not there is ErrSettingsInputMissing.
func presetInputs(p port.Ports, root model.Root, tool string, inputs []string) ([]plugin.File, error) {
	out := []plugin.File{}
	for _, in := range inputs {
		rel := path.Join(presetsDir, tool, in)
		b, err := p.Tree.Read(root, rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("%s: %s is not there: %w", tool, rel, ErrSettingsInputMissing)
		case err != nil:
			return nil, fmt.Errorf("%s: %s could not be read: %w", tool, rel, err)
		}
		text := string(b)
		out = append(out, plugin.File{Path: in, Data: plugin.Bytes{Text: &text}})
	}
	return out, nil
}

// presetEntry is the entry a plugin is given for e: its key, target, rules, trial
// and severity, or off for an entry bound off, and its value and options as
// canon values.
func presetEntry(tool string, e link.Entry) (pe plugin.PresetEntry, err error) {
	pe = plugin.PresetEntry{Key: e.Binding.Key, Target: plugin.Target(e.Binding.Target), Trial: e.Trial}
	for _, r := range e.Rules {
		pe.Rules = append(pe.Rules, string(r))
	}
	if e.Binding.Severity == model.SeverityOff {
		off := true
		pe.Off = &off
	} else if e.Binding.Severity != "" {
		s := plugin.Severity(e.Binding.Severity)
		pe.Severity = &s
	}
	if e.Binding.Value != nil {
		if pe.Value, err = link.Canon(e.Binding.Value); err != nil {
			return pe, fmt.Errorf("%s: the value of %s is not one a plugin can be given: %w", tool, e.Binding.Key, err)
		}
	}
	if len(e.Binding.Options) > 0 {
		if pe.Options, err = link.Canon(e.Binding.Options); err != nil {
			return pe, fmt.Errorf("%s: the options of %s are not ones a plugin can be given: %w", tool, e.Binding.Key, err)
		}
	}
	return pe, nil
}

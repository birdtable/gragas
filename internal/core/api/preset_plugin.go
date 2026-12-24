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
		if chosen[tool].Manifest().Preset != nil {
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
// of the entries the plugins were not given (link.Shippable).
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
		var ts []model.TargetType
		for _, t := range pl.Manifest().Targets {
			ts = append(ts, model.TargetType(t))
		}
		return ts, true
	}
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
		files := plugins.PresetPaths(served[tool].Manifest())
		file := strings.Join(files, ", ")
		if len(files) > 1 {
			file = "one of " + file
		}
		out = append(out, link.ShippedRows(by[tool], file)...)
	}
	return out
}

// pluginPresetFiles is the preset file of each tool of served that the book
// binds, written by the plugin's Preset over the bindings that ship: the
// entries link.Shippable gives, the mark the manifest asks for, and the
// inputs it names, read from the tool's folder in the rulebook's presets. The
// answer is exactly the files the manifest declares (plugins.JudgePreset), each
// written at presets/<tool>/<path>, copied once where the manifest does not
// extend.
func pluginPresetFiles(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) ([]link.PresetFile, []project.Said, error) {
	shipped, unshipped := shippableBy(book, chain, served)
	notes, err := unplaced(book, shipped, unshipped)
	if err != nil {
		return nil, nil, err
	}
	var out []link.PresetFile
	asked := askPresets(ctx, p, root, served, shipped)
	var refused presetsRefused
	for i, got := range asked.answers {
		tool, m := asked.tools[i], served[asked.tools[i]].Manifest()
		if err := asked.failed[i]; err != nil {
			failed := presetFailed(tool, shipped[tool], err)
			if !refused.add(tool, shipped[tool], err, failed) {
				return nil, nil, failed
			}
			continue
		}
		if err := plugins.JudgePreset(m, got); err != nil {
			return nil, nil, fmt.Errorf("%s answered a preset that is refused: %w", tool, maskedFrom(served[tool], err))
		}
		// copied once where the manifest does not extend, as an adapter's
		// preset is (generate.go, copyOnce: !ad.Extends); the mark, where the
		// plugin was asked for one, holds a copy to these bytes while it is
		// there
		for _, note := range got.Notes {
			notes = append(notes, func(say func(string) string) string { return say(tool) + " says: " + plugin.Shown(say(note)) })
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

// presetFilesOf is the files of an answer plugins.JudgePreset passed, in the
// order the manifest declares them.
func presetFilesOf(tool string, m plugin.Tool, got plugin.PresetResponse) []link.PresetFile {
	var out []link.PresetFile
	for _, p := range plugins.PresetPaths(m) {
		f := got.Files[slices.IndexFunc(got.Files, func(f plugin.PresetFile) bool { return f.Path == p })]
		pf := link.PresetFile{File: model.File{Path: f.Path, Data: []byte(f.Text)}, Tool: tool, CopyOnce: !m.Extends}
		if m.Preset.Mark {
			pf.Mark = link.Mark()
		}
		out = append(out, pf)
	}
	return out
}

// presetRequest is what a plugin's Preset is asked: the tool version at the
// lower bound of the manifest's tool_versions, the mark where the manifest
// asks for one, the inputs it names, and one entry for each binding.
func presetRequest(p port.Ports, root model.Root, tool string, m plugin.Tool, es []link.Entry) (plugin.PresetRequest, error) {
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil {
		return plugin.PresetRequest{}, fmt.Errorf("%s: the manifest's tool_versions is not a range: %w", tool, err)
	}
	version := vr.Lower.Version
	if version == "" {
		return plugin.PresetRequest{}, fmt.Errorf("%s: the manifest's tool_versions %q has no lower bound, so no version is named to write the preset for", tool, m.ToolVersions)
	}
	req := plugin.PresetRequest{ToolVersion: version}
	if m.Preset.Mark {
		mark := link.Mark()
		req.Mark = &mark
	}
	if req.Inputs, err = presetInputs(p, root, tool, m); err != nil {
		return plugin.PresetRequest{}, err
	}
	for _, e := range es {
		if err := unfilled(tool, e); err != nil {
			return plugin.PresetRequest{}, err
		}
		if e.Binding.Severity == model.SeverityOff && !slices.Contains(m.Needs, plugin.FeatureOffEntries) {
			return plugin.PresetRequest{}, fmt.Errorf("%s: %s is bound off, and the plugin %s@%s does not need %s, so it would write the entry on: use a release of it whose manifest needs %s", tool, e.Binding.Key, m.Name, m.Version, plugin.FeatureOffEntries, plugin.FeatureOffEntries)
		}
		pe, err := presetEntry(tool, e)
		if err != nil {
			return plugin.PresetRequest{}, err
		}
		req.Entries = append(req.Entries, pe)
	}
	return req, nil
}

// presetInputs is each input the manifest names, read from the tool's folder in
// the rulebook's presets; one that is not there is ErrSettingsInputMissing.
func presetInputs(p port.Ports, root model.Root, tool string, m plugin.Tool) ([]plugin.File, error) {
	out := []plugin.File{}
	for _, in := range m.Preset.Inputs {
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

// presetsRefused is every plugin that refused an entry of its preset, where no
// plugin failed any other way: the files of the other tools are made with it,
// for check to compare. Every other caller ends on it (fail closed).
type presetsRefused struct {
	Refused []link.PluginRefusal
	errs    []error
}

func (e *presetsRefused) Error() string { return errors.Join(e.errs...).Error() }

// Unwrap is each plugin's own error.
func (e *presetsRefused) Unwrap() []error { return e.errs }

// add keeps err, which failed wraps, where it is a refusal of one of the
// entries asked, named by its path into the request, and says whether it is.
func (e *presetsRefused) add(tool string, asked []link.Entry, err, failed error) bool {
	ce, ok := errors.AsType[*plugin.CallError](err)
	if !ok || ce.Code != plugin.CodeRefused {
		return false
	}
	if _, ok := entryAt(asked, ce.Path); !ok {
		return false
	}
	e.Refused = append(e.Refused, refusalsOf(tool, asked, ce)...)
	e.errs = append(e.errs, failed)
	return true
}

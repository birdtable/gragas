package coreapi

// The files and the preview of a recording: the module it sits beside, the
// case name, the dry run's plan and the change that writes the case and the
// raw output.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// guardModule refuses, before any step runs, a folder whose plugin.wasm is
// not the module of the installed bundle: a recording then always sits beside
// the module that made it. An installed bundle that is
// not there is the host's ErrNotInstalled, as Open says it.
func guardModule(ctx context.Context, p port.Ports, ask PluginRecordAsk, place recordPlace) *model.Refusal {
	root := ask.Ask.Root
	have, err := place.tree.Read(place.root, "plugin.wasm")
	if err != nil {
		return newRefusal(model.Refused, fmt.Sprintf("%s/plugin.wasm could not be read: %v", place.dir, err), recordLine(ask))
	}
	b, err := p.Bundles.Read(ctx, string(root), place.ref)
	if err != nil {
		// Not installed, or not readable: Open tells which, in its own words.
		return nil
	}
	folderSum, installedSum := digest.Prefixed(have), digest.Prefixed(b.Module)
	if folderSum == installedSum {
		return nil
	}
	return newRefusal(model.Refused,
		fmt.Sprintf("the plugin.wasm in %s is %s and the installed %s@%s holds %s: a recording sits beside the module that made it", place.dir, folderSum, place.ref.Name, place.ref.Version, installedSum),
		ask.pasted([]string{"gragas", "plugin", "add", ask.Dir, "--apply"}, "gragas plugin add --help"))
}

// recordLine is the line that records, with --apply.
func recordLine(ask PluginRecordAsk) string {
	argv := []string{"gragas", "plugin", "record", ask.Dir, "--op", ask.Op}
	// a --case that is no whole number is left out: its own refusal's line
	// would repeat the mistake
	if _, err := strconv.Atoi(ask.Case); err == nil {
		argv = append(argv, "--case", ask.Case)
	}
	for _, c := range ask.Config {
		argv = append(argv, "--config", c)
	}
	for _, f := range ask.Fixtures {
		argv = append(argv, "--fixture", f)
	}
	return ask.pasted(append(argv, "--apply"), "gragas plugin record --help")
}

// pasted is argv as the program's line maker writes it, so each value the
// person or the project gave stays one word, or help, a line that holds none
// of them, when there is no maker, no line can carry one, or the folder, a
// config or a fixture is typed as an address that may not be shown.
func (ask PluginRecordAsk) pasted(argv []string, help string) string {
	hidden := slices.Contains(argv, ask.Dir) && model.SecretFault(ask.Dir) != ""
	for _, name := range slices.Concat(ask.Config, ask.Fixtures) {
		hidden = hidden || slices.Contains(argv, name) && fileFault(name) != ""
	}
	if ask.Line != nil && !hidden {
		if line, err := lineOrWords(ask.Line, argv); err == nil {
			return line
		}
	}
	return help
}

// newRefusal is a refusal that is never an error of its own: the words are
// ours and the hint is never empty.
func newRefusal(w model.Word, observed, hint string) *model.Refusal {
	r, err := model.NewRefusal(w, observed, nil, hint)
	if err != nil {
		// A word that refuses and a hint are ours to give: this is the fallback of
		// a mistake in the call, and it still ends the run on a line to type.
		r, err = model.NewRefusal(model.Refused, observed+" ("+err.Error()+")", nil, "gragas plugin record --help")
		if err != nil {
			return &r
		}
	}
	return &r
}

// refuseOr answers an error of the rounds or of the runner as the refusal it
// is: a program the plugin is not granted and a plugin's refusal are refused,
// a tool or level this machine lacks is not ready; any other error is nil and
// the caller's error stands.
func refuseOr(err error, ask PluginRecordAsk, place recordPlace, what string) *model.Refusal {
	switch {
	case errors.Is(err, port.ErrGrant):
		return newRefusal(model.Refused, what+": "+err.Error(), recordLine(ask))
	case errors.Is(err, port.ErrStepNotReady), errors.Is(err, plugins.ErrNotReady):
		return newRefusal(model.NotReady, what+": "+err.Error(), recordLine(ask))
	case errors.Is(err, plugins.ErrRefused):
		return newRefusal(model.Refused, what+": "+err.Error(), recordLine(ask))
	}
	return newRefusal(model.Refused, what+": "+err.Error(), recordLine(ask))
}

// caseName is the name of the case folder: the number, a dash and the op.
func caseName(ask PluginRecordAsk, place recordPlace) (string, error) {
	if ask.Case != "" {
		if _, err := strconv.Atoi(ask.Case); err != nil {
			return "", fmt.Errorf("--case names %q: say a whole number", ask.Case)
		}
		return ask.Case + "-" + ask.Op, nil
	}
	listed, err := place.tree.List(place.root, "testdata/cases", model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("testdata/cases of %s could not be listed: %w", place.dir, err)
	}
	next := 1
	for _, e := range listed {
		rel := strings.TrimPrefix(e.Path, "testdata/cases/")
		name, _, _ := strings.Cut(rel, "/")
		head, _, _ := strings.Cut(name, "-")
		if n, err := strconv.Atoi(head); err == nil && n >= next {
			next = n + 1
		}
	}
	return strconv.Itoa(next) + "-" + ask.Op, nil
}

// recordPreview is the dry run: the steps of the first plan and the files the
// recording would write. A round after the first is asked for once the first's
// results are in, so its steps and files are not named here.
func recordPreview(p port.Ports, ask PluginRecordAsk, place recordPlace, tool string, first plugin.PlanResponse) *Change {
	name, nameErr := caseName(ask, place)
	var cur []model.Target
	var lines []string
	spec := Spec{
		Command: ask.Ask.Command, Applies: ask.Ask.Applies, Engine: ask.Ask.Engine, Run: ask.Ask.Run,
		Scope: []string{"testdata/*/*", "testdata/*/*/*"},
		Plan: func(context.Context) (model.Plan, error) {
			if nameErr != nil {
				return model.Plan{}, nameErr
			}
			cur, lines = nil, nil
			var delta model.Delta
			at := func(rel string) string { return path.Join("testdata", rel) }
			add := func(rel string) {
				cur = append(cur, model.Target{Path: at(rel)})
				delta.Changes = append(delta.Changes, model.Change{Entity: "file:" + at(rel), After: "written"})
			}
			for i, s := range first.Steps {
				switch {
				case s.Run != nil:
					lines = append(lines, fmt.Sprintf("round 0, step %d runs %s %s", i, s.Run.Program, strings.Join(s.Run.Argv, " ")))
					add(fmt.Sprintf("recordings/%s/%s-0-%d.stdout", tool, name, i))
				case s.Read != nil:
					lines = append(lines, fmt.Sprintf("round 0, step %d reads %s", i, s.Read.Glob))
				}
			}
			var writes []string
			for _, c := range cur {
				writes = append(writes, c.Path)
			}
			stale, err := staleRecordings(place.tree, place.root, tool, name, writes)
			if err != nil {
				return model.Plan{}, err
			}
			for _, s := range stale {
				delta.Changes = append(delta.Changes, model.Change{Entity: "file:" + s.Path, Before: string(s.Before)})
				lines = append(lines, "removes "+s.Path+", unless the run writes it again")
			}
			if len(first.Steps) == 0 {
				lines = append(lines, "round 0 asks for no step: the config was enough")
			}
			if !first.Final {
				lines = append(lines, "the rounds after the first are asked for when the first's results are in")
			}
			add("cases/" + name + "/request.json")
			add("cases/" + name + "/response.json")
			lines = append(lines, "the tool is "+tool+": its version was asked, and nothing else was run")
			lines = append(lines, place.notes...)
			return model.Plan{Command: ask.Ask.Command, Delta: delta, Sections: []model.Section{{Title: "Record " + place.ref.Name + "@" + place.ref.Version, Lines: lines}}}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur, nil },
	}
	return NewChange(typedPorts(p, ask.Dir), place.root, spec)
}

// recordChange is the change that writes what rec holds: the raw output of the
// steps under testdata/recordings/<tool version>, named by the case, and the
// case.
func recordChange(p port.Ports, ask PluginRecordAsk, place recordPlace, tool string, rec plugins.Recorded) (*Change, *model.Refusal, error) {
	name, err := caseName(ask, place)
	if err != nil {
		return nil, nil, err
	}
	raw, err := plugins.Raw(rec.Results)
	if err != nil {
		return nil, nil, fmt.Errorf("read the recorded results: %w", err)
	}
	req, err := wire.New(p.FileNames).EncodeRequest(wire.NewRequest(rec.Op, rec.Request))
	if err != nil {
		return nil, nil, fmt.Errorf("the request of the case could not be made: %w", err)
	}
	resp, err := canon.Encode(rec.Response.ToCanon(), canon.Canonical)
	if err != nil {
		return nil, nil, fmt.Errorf("the answer of the case could not be made: %w", err)
	}
	files := []model.File{
		{Path: "testdata/cases/" + name + "/request.json", Data: req},
		{Path: "testdata/cases/" + name + "/response.json", Data: resp},
	}
	for _, f := range raw {
		files = append(files, model.File{Path: recordingPrefix(tool, name) + f.Path, Data: f.Data})
	}
	// The version folder is in scope whole: what of it is removed is weighed
	// when the plan is made.
	scope := []string{"testdata/recordings/" + tool + "/**"}
	var writes []string
	for _, f := range files {
		scope, writes = append(scope, f.Path), append(writes, f.Path)
	}
	var cur []model.Target
	spec := Spec{
		Command: ask.Ask.Command, Applies: ask.Ask.Applies, Engine: ask.Ask.Engine, Run: ask.Ask.Run,
		Scope: scope,
		Plan: func(context.Context) (model.Plan, error) {
			cur = nil
			var delta model.Delta
			var inputs []model.Input
			var lines []string
			for _, f := range files {
				at := f.Path
				before, err := place.tree.Read(place.root, at)
				var b model.Digest
				switch {
				case err == nil:
					b = apply.DigestBytes(before)
				case errors.Is(err, fs.ErrNotExist):
				default:
					return model.Plan{}, fmt.Errorf("%s could not be read: %w", at, err)
				}
				inputs = append(inputs, model.Input{Path: at, Digest: b})
				if b == apply.DigestBytes(f.Data) {
					continue
				}
				cur = append(cur, model.Target{Path: at, Before: b, Data: f.Data})
				delta.Changes = append(delta.Changes, model.Change{Entity: "file:" + at, After: "written"})
				lines = append(lines, at)
			}
			stale, err := staleRecordings(place.tree, place.root, tool, name, writes)
			if err != nil {
				return model.Plan{}, err
			}
			for _, s := range stale {
				inputs = append(inputs, model.Input{Path: s.Path, Digest: s.Before})
				cur = append(cur, s)
				delta.Changes = append(delta.Changes, model.Change{Entity: "file:" + s.Path, Before: string(s.Before)})
				lines = append(lines, "removes "+s.Path)
			}
			if len(lines) == 0 {
				lines = []string{"nothing to write: the files are what the tool printed"}
			}
			lines = append(lines, place.notes...)
			return model.Plan{Command: ask.Ask.Command, Delta: delta, Sections: []model.Section{{Title: "Recorded " + place.ref.Name + "@" + place.ref.Version + " at " + tool, Lines: lines}}, Inputs: inputs}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur, nil },
	}
	return NewChange(typedPorts(p, ask.Dir), place.root, spec), nil, nil
}

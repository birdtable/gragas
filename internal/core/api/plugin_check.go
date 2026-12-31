package coreapi

// The operation behind gragas plugin test: it reads one plugin bundle through
// the port and holds it to the checks of its kind: a tool's to C1 to C23 of the
// plugin design and to C25, the opener's judgement, and a harness plugin's to
// C1, C2, C3, C5, C25 and C26. The checks are core/plugintest's; the contract
// number, the features the engine speaks and the codec that writes each request
// and reads each answer are core/wire's, and the two contexts meet here. The
// module is the host's to
// try (port.Plugins.Try), this operation's alone: it is run in
// the sandbox with no approval, and nothing it answers is run.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// PluginTest reads the bundle in dir, plugins/<name>/<version>, and runs the
// checks of its kind over it: a harness plugin's six, or a tool's. It reads and writes nothing else. An error is a folder that
// cannot be opened or that refOfFolder refuses, or a file that cannot be read; a bundle that fails a check
// is no error, it is the answer. say hides what the names list holds in an
// answer a failure shows, before it is cut; nil says it as it is.
func PluginTest(ctx context.Context, p port.Ports, dir string, say func(string) string) (_ model.PluginTest, err error) {
	out := model.PluginTest{Schema: model.PluginTestSchema, Cases: []string{}, Checks: []model.PluginCheck{}}
	root, name, err := openTyped(p.Tree, "bundle", dir)
	if out.Bundle = name; err != nil {
		return out, err
	}
	// A folder whose two names hold a login is no plugin's, as plugin add and
	// plugin record say, and one typed with a login keeps its shown name.
	if name == dir { // as typed
		out.Bundle = path.Clean(dir)
	}
	ref, err := refOfFolder(path.Clean(string(root)), dir, name)
	if err != nil {
		return out, err
	}
	p.Tree = typedTree{Tree: p.Tree, dir: dir}
	b := plugintest.Bundle{Version: ref.Version, Name: ref.Name}
	if b.Manifest, err = readOptional(p, root, pluginbundle.ManifestFile); err != nil {
		return out, err
	}
	if b.Wasm, err = readOptional(p, root, "plugin.wasm"); err != nil {
		return out, err
	}
	b.HasWasm = b.Wasm != nil
	// plugin add's bound of a manifest, in its words.
	if held := pluginbundle.DefaultBounds().Holds([]model.File{{Path: pluginbundle.ManifestFile, Data: b.Manifest}}); held != nil {
		b.Over = held.Error()
	}
	if b.Cases, b.LooseCases, err = pluginCases(p, root, name); err != nil {
		return out, err
	}
	for _, c := range b.Cases {
		out.Cases = append(out.Cases, c.Name)
	}
	if b.Recordings, b.LooseRecordings, err = pluginRecordings(p, root, name); err != nil {
		return out, err
	}
	if b.HasWasm {
		trials, err := tryModule(ctx, p, &b)
		if err != nil {
			return out, err
		}
		defer func() { err = errors.Join(err, closeTrials(trials)) }()
	}
	codec := wire.New(p.FileNames)
	e := plugintest.Engine{Contract: wire.Contract, Features: wire.Features(), Opener: p.Plugins.Judge, Ends: rangeEnds, Encode: codec.EncodeRequest, Rules: rulesOf(codec, manifestOf(b)), Say: say}
	if plugintest.IsHarness(b.Manifest) {
		out.Kind = model.PluginTestHarness
		e.Harness = func(m plugin.Harness) error { return pluginbundle.JudgeHarnessManifest(ref, m) }
		out.Checks = plugintest.RunHarness(ctx, e, b)
	} else {
		out.Checks = plugintest.Run(ctx, e, b)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// tryModule has the host try the bundle's module (port.Plugins.Try) with its
// manifest as C1 reads it, the zero manifest where C1 reads none, and try it
// again under the compiler (TryCompiled). It fills b with each trial, or with
// why there is none, which is C5's answer, and answers the trials for the
// caller to close. Nothing a trial answers is run here: plugin test runs no
// step. Any other error is the operation's.
func tryModule(ctx context.Context, p port.Ports, b *plugintest.Bundle) ([]port.Trial, error) {
	m := manifestOf(*b)
	t, err := p.Plugins.Try(ctx, m, b.Wasm)
	switch {
	case refusesModule(err):
		b.Refused = err.Error()
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("the module of the bundle could not be tried: %w", err)
	}
	b.Plugin = t
	compiled, err := p.Plugins.TryCompiled(ctx, m, b.Wasm)
	switch {
	case errors.Is(err, port.ErrNoCompiler):
		b.Uncompiled = err.Error()
	case refusesModule(err):
		b.CompilerRefused = err.Error()
	case err != nil:
		return nil, errors.Join(fmt.Errorf("the module of the bundle could not be tried under the compiler: %w", err), t.Close())
	default:
		b.Compiled = compiled
		return []port.Trial{t, compiled}, nil
	}
	return []port.Trial{t}, nil
}

// closeTrials closes each trial.
func closeTrials(trials []port.Trial) error {
	var all []error
	for _, t := range trials {
		all = append(all, t.Close())
	}
	return errors.Join(all...)
}

// manifestOf is the bundle's manifest, the zero manifest where C1 reads none.
func manifestOf(b plugintest.Bundle) plugin.Tool {
	m, _ := plugintest.ManifestOf(b.Manifest)
	return m
}

// rulesOf is the codec's reading of a call's answer, as a typed call of r
// reads it: C9's and C13's rules, past the response schema (C8), a compare
// answer held to what the plugin needs, and a build answer judged by
// judgeBuild, which a project's build goes through.
func rulesOf(c *wire.Codec, m plugin.Tool) func(r plugin.Request, answer []byte, grants []string) error {
	return func(r plugin.Request, answer []byte, grants []string) error {
		var err error
		switch r.Op {
		case plugin.OpPlan:
			var in plugin.PlanRequest
			if err = in.FromCanon(r.Body); err == nil {
				_, err = c.DecodePlan(answer, in.Round, grants)
			}
		case plugin.OpEntries:
			_, err = c.DecodeEntries(answer)
		case plugin.OpFindings:
			_, err = c.DecodeFindings(answer)
		case plugin.OpRank:
			var in plugin.RankRequest
			if err = in.FromCanon(r.Body); err == nil {
				_, err = c.DecodeRank(answer, len(in.Pairs))
			}
		case plugin.OpBuild:
			err = buildCase(c, m, r, answer)
		case plugin.OpCompare:
			var got plugin.CompareResponse
			if got, err = c.DecodeCompare(answer); err == nil {
				err = got.HeldTo(m.Needs)
			}
		case plugin.OpReport:
			_, err = c.DecodeReport(answer)
		case plugin.OpComments:
			_, err = c.DecodeComments(answer)
		default:
			err = fmt.Errorf("the request asks for %s, which is no operation", plugin.Shown(string(r.Op)))
		}
		return err
	}
}

// buildCase holds a build answer to the codec's rules and to judgeBuild. A
// manifest C1 does not read has no name and no build to hold it to, and is
// red at C1 already.
func buildCase(c *wire.Codec, m plugin.Tool, r plugin.Request, answer []byte) error {
	var in plugin.BuildRequest
	if err := in.FromCanon(r.Body); err != nil {
		// the refusal stands in its own words, which C9 prints
		return fmt.Errorf("%w", err)
	}
	mark := ""
	if in.Mark != nil {
		mark = *in.Mark
	}
	got, err := c.DecodeBuild(answer, mark)
	if err != nil {
		// a bare %w: the line is the codec's, and its type is read
		return fmt.Errorf("%w", err)
	}
	if m.Name == "" {
		return nil
	}
	return judgeBuild(m, in.Packages, got)
}

// pluginCases reads testdata/cases: one folder to a case, by name. loose are
// the paths of the files straight in it.
func pluginCases(p port.Ports, root model.Root, dir string) (cases []plugintest.Case, loose []string, err error) {
	listed, err := p.Tree.List(root, "testdata/cases", model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("testdata/cases of %s could not be listed: %w", dir, err)
	}
	have := map[string]bool{}
	var names []string
	for _, e := range listed {
		rel := strings.TrimPrefix(e.Path, "testdata/cases/")
		name, file, ok := strings.Cut(rel, "/")
		if e.Dir {
			continue
		}
		if !ok {
			loose = append(loose, e.Path)
			continue
		}
		if !have[name] {
			names = append(names, name)
		}
		have[name+"/"+file] = true
		have[name] = true
	}
	slices.Sort(names)
	for _, name := range names {
		c := plugintest.Case{Name: name}
		switch {
		case !have[name+"/request.json"]:
			c.Missing = "request.json"
		case !have[name+"/response.json"]:
			c.Missing = "response.json"
		default:
			if c.Request, err = p.Tree.Read(root, "testdata/cases/"+name+"/request.json"); err != nil {
				return nil, nil, fmt.Errorf("%s/request.json could not be read: %w", name, err)
			}
			if c.Response, err = p.Tree.Read(root, "testdata/cases/"+name+"/response.json"); err != nil {
				return nil, nil, fmt.Errorf("%s/response.json could not be read: %w", name, err)
			}
		}
		cases = append(cases, c)
	}
	return cases, loose, nil
}

// pluginRecordings lists testdata/recordings: one folder to a tool version,
// each holding the files of raw tool output. loose are the paths of the files
// straight in it.
func pluginRecordings(p port.Ports, root model.Root, dir string) (out []plugintest.Recording, loose []string, err error) {
	listed, err := p.Tree.List(root, "testdata/recordings", model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("testdata/recordings of %s could not be listed: %w", dir, err)
	}
	for _, e := range listed {
		version, file, ok := strings.Cut(strings.TrimPrefix(e.Path, "testdata/recordings/"), "/")
		if e.Dir {
			continue
		}
		if !ok {
			loose = append(loose, e.Path)
			continue
		}
		i := slices.IndexFunc(out, func(r plugintest.Recording) bool { return r.Version == version })
		if i < 0 {
			out = append(out, plugintest.Recording{Version: version})
			i = len(out) - 1
		}
		out[i].Files = append(out[i].Files, file)
	}
	return out, loose, nil
}

// readOptional is the file at name, or nil when the bundle has none. An empty
// file is a non-nil empty slice, so a file that is there is told from one that
// is not.
func readOptional(p port.Ports, root model.Root, name string) ([]byte, error) {
	data, err := p.Tree.Read(root, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("%s could not be read: %w", name, err)
	case data == nil:
		return []byte{}, nil
	}
	return data, nil
}

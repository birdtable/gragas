package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// A PluginAddAsk is a request to add a plugin's bundle to the rulebook at
// Ask.Root: the ref, where the files came from as the lock records it, every
// file of the bundle by path below its folder, and the sizes a bundle may be.
type PluginAddAsk struct {
	Ask    model.ChangeAsk
	Ref    model.PluginRef
	Source string
	Files  []model.File
	Bounds pluginbundle.Bounds
}

// PluginAdd is the change that adds a bundle to the rulebook: the dry run says
// each file and the lock entry, and --apply writes the files and then the lock
// through the one write path, so a run that stops early is rolled back by the
// journal and leaves no lock naming a half bundle. The plan is
// plugins.PlanAdd, made from what the tree holds when Plan runs; nothing to do
// is a plan with no target. It may write the lock and the folder of the bundle
// asked for, whatever the plan names. What the first reading refuses ends it,
// but for a rulebook with an open run, which is read again after the roll-back.
// Where that brings back a project's pin the plan is refused (addedElsewhere).
func PluginAdd(ctx context.Context, p port.Ports, ask PluginAddAsk) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, ask.Ask.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	if _, err := pluginAddPlan(p, ask); err != nil && !runOpen(ctx, p, ask.Ask.Root, ask.Ask) {
		return nil, nil, err
	}
	var cur plugins.AddPlan
	spec := Spec{
		Command: ask.Ask.Command, Applies: ask.Ask.Applies, Engine: ask.Ask.Engine, Run: ask.Ask.Run,
		Scope: bundleScope(ask.Ref),
		Plan: func(ctx context.Context) (model.Plan, error) {
			if err := stillOwn(ctx, p, ask.Ask, addsHeld()); err != nil {
				return model.Plan{}, err
			}
			m, err := pluginAddPlan(p, ask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = m
			section, err := pluginSection(ask.Ref, mask, func(say func(string) string) ([]string, error) { return addLines(m, ask.Ref, say), nil })
			if err != nil {
				return model.Plan{}, err
			}
			return model.Plan{Command: ask.Ask.Command, Delta: m.Delta, Sections: []model.Section{section}, Inputs: m.Inputs}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.Targets, nil },
	}
	return NewChange(p, ask.Ask.Root, spec), nil, nil
}

// bundleScope is what adding the bundle ref may write: the plugin lock and every
// file below the folder a bundle of that name and version lies in.
func bundleScope(ref model.PluginRef) []string {
	return []string{pluginbundle.PluginLockPath, bundleFiles(ref)}
}

// bundleFiles is every file below the folder of the bundle ref, as a scope.
func bundleFiles(ref model.PluginRef) string { return path.Join(pluginbundle.FolderOf(ref), "**") }

// addLines are the plan's lines: each file and the lock entry, and that the add
// approves nothing, each word as say lets it be said.
func addLines(m plugins.AddPlan, ref model.PluginRef, say func(string) string) []string {
	if m.Nothing {
		return []string{"nothing to write: the bundle is locked as these files are"}
	}
	lines := make([]string, 0, len(m.Delta.Changes)+1)
	for _, c := range m.Delta.Changes {
		lines = append(lines, saidEntity(c.Entity, say)+": "+c.After)
	}
	approve, _ := approveLine(ref, say)
	return append(lines, "this approves nothing: "+approve+" shows what an approval covers")
}

// pluginAddPlan reads the lock and the version's folder through the Tree port
// and decides with plugins.PlanAdd. Its refusals are masked.
func pluginAddPlan(p port.Ports, ask PluginAddAsk) (plugins.AddPlan, error) {
	plan, err := readAddPlan(p, ask)
	return plan, maskedRefusal(p.Owned, ask.Ask.NamesFile, err)
}

// readAddPlan is pluginAddPlan, its refusals as they are.
func readAddPlan(p port.Ports, ask PluginAddAsk) (plugins.AddPlan, error) {
	in, err := pluginAddInput(p, ask)
	if err != nil {
		return plugins.AddPlan{}, err
	}
	if in.Held, err = heldKind(p, ask.Ask.Root, in, in.Ref); err != nil {
		return plugins.AddPlan{}, err
	}
	return plugins.PlanAdd(in) //nolint:wrapcheck // the refusal's own words are what the person reads (plugin-add-refused-*, plugin-approve-refused-* and plugin-standin-wrong-contract goldens); a wrap would put its step in front of them
}

// pluginAddInput is what plugins.PlanAdd decides on: ask's bundle, the lock
// read whole within its bound, and the files below the version's folder.
func pluginAddInput(p port.Ports, ask PluginAddAsk) (plugins.AddInput, error) {
	root := ask.Ask.Root
	in := plugins.AddInput{Ref: ask.Ref, Source: ask.Source, Files: ask.Files, Bounds: ask.Bounds.Held()}
	if st, err := p.Tree.Stat(root, pluginbundle.PluginLockPath); err == nil && st.Size > in.Bounds.Lock {
		return in, fmt.Errorf("%s is %d bytes, over the %d it may be, and was not read: %w", pluginbundle.PluginLockPath, st.Size, in.Bounds.Lock, pluginbundle.ErrOverBound)
	}
	lock, err := p.Tree.ReadWithin(root, pluginbundle.PluginLockPath, in.Bounds.Lock, port.SoleName)
	switch {
	case err == nil:
		in.LockFile, in.LockDigest = lock, apply.DigestBytes(lock)
		if in.LockFile == nil {
			in.LockFile = []byte{}
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return in, fmt.Errorf("%s could not be read: %w", pluginbundle.PluginLockPath, err)
	}
	es, err := p.Tree.List(root, pluginbundle.FolderOf(ask.Ref), model.Every)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return in, fmt.Errorf("%s could not be listed: %w", pluginbundle.FolderOf(ask.Ref), err)
	}
	for _, e := range es {
		if !e.Dir {
			in.Present = append(in.Present, e.Path)
		}
	}
	return in, nil
}

// heldKind is the kind of the plugins of the ref's name the lock holds, "tool"
// or "harness", read from their manifests; "" where the lock holds none. Every
// version is read: one that does not read, and two kinds under the name, are
// refusals. A lock that does not decode is plugins.PlanAdd's to refuse, and
// judged is the version whose files the plan itself judges, the ref's own or
// the one an upgrade replaces: where that one does not read it says nothing.
func heldKind(p port.Ports, root model.Root, in plugins.AddInput, judged model.PluginRef) (string, error) {
	entries, err := pluginbundle.DecodePluginLock(in.LockFile)
	if err != nil {
		return "", nil // PlanAdd decodes the same bytes and says why
	}
	held := ""
	for _, e := range entries {
		if e.Ref.Name != in.Ref.Name {
			continue
		}
		at := path.Join(pluginbundle.FolderOf(e.Ref), pluginbundle.ManifestFile)
		data, err := p.Tree.ReadWithin(root, at, pluginbundle.MaxManifest, port.SoleName)
		var m plugin.Manifest
		if err == nil {
			m, err = pluginbundle.ReadManifest(at, data)
		}
		switch {
		case err != nil && (e.Ref == in.Ref || e.Ref == judged):
		case err != nil:
			return "", &pluginbundle.During{Step: "the lock holds %s %s, whose kind cannot be told", Words: []string{e.Ref.Name, e.Ref.Version}, Err: err}
		case held != "" && held != plugins.KindOf(m):
			return "", fmt.Errorf("the lock holds %s as both a tool and a harness plugin; remove one of the two: %w", plugin.Shown(e.Ref.Name), plugins.ErrOtherKind)
		default:
			held = plugins.KindOf(m)
		}
	}
	return held, nil
}

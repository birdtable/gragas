package porttest

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// InstallRecorded installs in root an approved stand-in of the plugin that
// manifest and wasm are: it says of itself what manifest says, and its build
// answers answer, a build response as a plugin's case records it (alone or as
// the member ok), with the files and lines of the folders it is asked for.
func (w *World) InstallRecorded(root model.Root, manifest, wasm, answer []byte) error {
	p := NewStandinPlugin()
	read, err := canon.Decode(manifest)
	if err == nil {
		err = p.Facts.FromCanon(read)
	}
	if err != nil {
		return fmt.Errorf("read the manifest: %w", err)
	}
	recorded, err := recordedBuild(answer)
	if err != nil {
		return fmt.Errorf("read the answer of %s: %w", p.Facts.Name, err)
	}
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		asked := func(folder string) bool {
			return slices.ContainsFunc(in.Packages, func(x plugin.BuildPackage) bool { return x.Folder == folder })
		}
		out := recorded
		out.Files = slices.DeleteFunc(slices.Clone(out.Files), func(f plugin.BuiltFile) bool { return !asked(f.Folder) })
		out.Lines = slices.DeleteFunc(slices.Clone(out.Lines), func(l plugin.AddLine) bool { return !asked(l.Folder) })
		return out, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: p.Facts.Name, Version: p.Facts.Version}, p)
	w.SeedApproval(model.Approval{Ref: p.Facts.Name + "@" + p.Facts.Version, Digest: pluginbundle.BundleOf([]model.File{
		{Path: "plugin.json", Data: manifest}, {Path: "plugin.wasm", Data: wasm},
	}).Read})
	return nil
}

// recordedBuild reads a recorded build response, alone or as the member ok. A
// member a case leaves out is read as empty.
func recordedBuild(answer []byte) (out plugin.BuildResponse, err error) {
	read, err := canon.Decode(answer)
	if err != nil {
		return out, err
	}
	if o, ok := read.(canon.Object); ok {
		if wrapped, there := o["ok"]; there {
			read = wrapped
		}
	}
	members, ok := read.(canon.Object)
	if !ok {
		return out, errors.New("the recorded answer is not an object")
	}
	empty := plugin.BuildResponse{Files: []plugin.BuiltFile{}, Requires: []plugin.Requirement{}, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{}}
	whole, ok := empty.ToCanon().(canon.Object)
	if !ok {
		return out, errors.New("an empty build response is not an object")
	}
	maps.Copy(whole, members)
	return out, out.FromCanon(whole)
}

package coreapi

// The release folder (docs/spec.md S11): every file a release is, written to
// <out>/<version>/ and named by one fingerprint, go-files' treesum of the
// folder. gragas writes the folder and nothing beside it: no fingerprint file,
// no commit, no tag. The plan's fingerprint is taken over the very files the
// apply writes, staged in a scratch folder, so a dry run states the
// fingerprint the written folder will have, and the apply holds the written
// folder to it.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// The files and folders of a release folder that gragas makes.
const (
	// FolderChangelog is every release so far, newest first.
	FolderChangelog = "changelog.json"
	// FolderHealth is the release's health numbers.
	FolderHealth = "health.json"
	// FolderProof is the release's proof grid.
	FolderProof = "proof.json"
	// folderPlugins holds plugins/<tool>/<version>/, a plugin's manifest
	// and module.
	folderPlugins = "plugins"
	// folderLicense is the rulebook's licence, at the folder's root as at
	// the rulebook's.
	folderLicense = "LICENSE"
	// folderCheckers holds the owner's checker code, by its name.
	folderCheckers = "checkers"
	// GoAnalyzers is the name the Go analyzers' source is held under in
	// checkers/.
	GoAnalyzers = "go-analyzers"
)

// RefusalOf is an error of a release's plan or write as the run answers it:
// a refusal with its word (refused when it names none) and hint, or the
// error itself.
func RefusalOf(err error) (*model.Refusal, bool, error) { return refusalOf(err) }

// folderAsk is what folderFiles reads beyond the plan.
type folderAsk struct {
	ask ReleaseAsk
	dir string
	// judged are the records the built checks were judged at
	judged []model.CheckerRecord
	maps   []release.RuleMap
	before model.Changelog
}

// folderFiles are the files of the release plan names, each at its path in
// the folder, sorted by path, with the inputs that were read to make them. Two
// files at one path, or a file at a folder's path, are refused: a package file
// named as a file gragas writes would otherwise replace it.
func folderFiles(ctx context.Context, p port.Ports, plan ReleasePlan, f folderAsk) ([]model.File, []ReleaseInput, error) {
	var files []model.File
	add := func(at string, data []byte, err error) error {
		if err != nil {
			return fmt.Errorf("write %s: %w", at, err)
		}
		files = append(files, model.File{Path: at, Data: data})
		return nil
	}
	b := plan.Bundle
	changelog := model.Changelog{Rulebook: b.Book.Identity.Name, Releases: append([]model.ChangelogRelease{plan.Changelog}, f.before.Releases...)}
	held, err := bookFilesAt(p.Tree, f.ask.Root, f.dir, b.Book, plan.Version)
	if err != nil {
		return nil, nil, err
	}
	files = append(files, held...)
	log, err := contract.EncodeChangelog(changelog)
	if err := add(FolderChangelog, log, err); err != nil {
		return nil, nil, err
	}
	health, err := contract.EncodeHealth(b.Health)
	if err := add(FolderHealth, health, err); err != nil {
		return nil, nil, err
	}
	grid, err := contract.EncodeGrid(b.Grid)
	if err := add(FolderProof, grid, err); err != nil {
		return nil, nil, err
	}
	for _, m := range f.maps {
		data, err := m.Encode()
		if err := add(path.Join(release.RuleMapDir, m.Toward+".json"), data, err); err != nil {
			return nil, nil, err
		}
	}
	presets, plugins, err := presetFolder(ctx, p, f.ask.Root, b.Book, b.Chain)
	if err != nil {
		return nil, nil, err
	}
	files = append(append(files, presets...), plugins...)
	copied, err := copiedFiles(p, f.ask.Root, f.dir)
	if err != nil {
		return nil, nil, err
	}
	files = append(files, copied...)
	owned, inputs, err := ownerFiles(ctx, p, f.ask.Inputs)
	if err != nil {
		return nil, nil, err
	}
	files, rows, err := releasedCheckers(append(files, owned...))
	if err == nil {
		err = heldToReviewed(rows, f.judged)
	}
	if err == nil {
		err = heldToSource(ctx, p, f.ask.Releases, b.Book, rows)
	}
	if err != nil {
		return nil, nil, err
	}
	pkg := release.Package{Name: b.Book.Identity.Name, Version: plan.Version, License: b.Book.Identity.Licences.Rules}
	made, err := pkg.Files()
	if err != nil {
		return nil, nil, installRefusal(err)
	}
	files = append(files, made...)
	slices.SortFunc(files, func(a, b model.File) int { return strings.Compare(a.Path, b.Path) })
	for i := 1; i < len(files); i++ {
		if was, at := files[i-1].Path, files[i].Path; was == at || strings.HasPrefix(at, was+"/") {
			return nil, nil, &release.Refusal{
				Msg:  fmt.Sprintf("two files of the release land at %s", was),
				Hint: "rename the owner's input that is named as a file or folder gragas writes", Advice: true,
			}
		}
	}
	return files, inputs, holdsPackage(pkg, files)
}

// copiedFiles are the files of the rulebook folder dir that the release holds
// as they stand: the proof pairs, the upstream lists and the licence.
func copiedFiles(p port.Ports, root model.Root, dir string) ([]model.File, error) {
	pairs, err := filesBelow(p, root, path.Join(dir, proof.PairsDir), proof.PairsDir)
	if err != nil {
		return nil, err
	}
	lists, err := upstreamFiles(p.Tree, root, dir, p.Schema)
	if err != nil {
		return nil, err
	}
	license, err := licenseOf(p, root, dir)
	if err != nil {
		return nil, err
	}
	return slices.Concat(pairs, lists, license), nil
}

// inputsApart refuses a plugin of served that names an input which is one file
// with another of its preset files or inputs (plugins.InputClash): the folder
// holds both, and a disk that folds case would keep one.
func inputsApart(served map[string]port.Plugin) error {
	for _, tool := range slices.Sorted(maps.Keys(served)) {
		if in, other, ok := plugins.InputClash(served[tool].Manifest()); ok {
			return &release.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s names the input %s and the file %s, which are one name on a disk that folds case, or one is a folder of the other", tool, plugin.Shown(in), plugin.Shown(other)),
				Hint: "install a release of the plugin whose manifest names each preset file and input apart", Advice: true,
			}
		}
	}
	return nil
}

// presetFolder is the preset files of the plugins that write one and each input
// their manifests name, as the rulebook holds it, at presets/<tool>/, and each
// such plugin as the lock holds it, its manifest and module at
// plugins/<tool>/<version>/. A plugin whose files are not the lock's digest is
// refused: the folder holds only what the lock names. So is a plugin that writes
// no preset for a tool whose config gragas has no reader of (unreadPlugins),
// and a rulebook that lacks a named input (presetInputs).
func presetFolder(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain) (presets, plugins []model.File, err error) {
	served, refs, bare, err := presetChoice(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			presets, plugins, err = nil, nil, cerr
		}
	}()
	if err := unreadPlugins(LoadReaders(p.Assets), bare); err != nil {
		return nil, nil, err
	}
	if err := inputsApart(served); err != nil {
		return nil, nil, err
	}
	gen, err := generatePresets(ctx, p, root, book, chain, served)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range gen.Files {
		presets = append(presets, model.File{Path: path.Join(presetsDir, f.Tool, f.File.Path), Data: f.File.Data})
	}
	// an importer's preset is built from the same inputs, so the release carries
	// them, for a tool with no entry to ship too
	for _, tool := range slices.Sorted(maps.Keys(served)) {
		inputs, err := presetInputs(p, root, tool, served[tool].Manifest())
		if err != nil {
			return nil, nil, err
		}
		for _, in := range inputs {
			presets = append(presets, model.File{Path: path.Join(presetsDir, tool, in.Path), Data: []byte(*in.Data.Text)})
		}
	}
	for _, tool := range slices.Sorted(maps.Keys(refs)) {
		ref := refs[tool]
		pb, err := p.Bundles.Read(ctx, string(root), ref)
		if err != nil {
			return nil, nil, fmt.Errorf("read the plugin of %s: %w", tool, err)
		}
		if pb.Read != pb.Locked {
			return nil, nil, &release.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s reads as %s, not the %s the lock holds", tool, pb.Read, pb.Locked),
				Hint: "install the plugin again, so its files are the ones the lock names", Advice: true,
			}
		}
		at := path.Join(folderPlugins, tool, ref.Version)
		plugins = append(plugins, model.File{Path: path.Join(at, pluginbundle.ManifestFile), Data: pb.Manifest},
			model.File{Path: path.Join(at, "plugin.wasm"), Data: pb.Module})
	}
	return presets, plugins, nil
}

// fingerprintOf is the treesum the folder of files has: the files are staged
// in a scratch folder, summed by go-files' treesum through Remote.Sum, and
// the scratch folder removed.
func fingerprintOf(ctx context.Context, p port.Ports, files []model.File) (sum string, err error) {
	sc, err := p.Sandbox.Prepare(ctx, model.Prepare{Level: model.Isolated, Fixtures: files})
	if err != nil {
		return "", fmt.Errorf("stage the release folder: %w", err)
	}
	defer func() {
		if rerr := p.Sandbox.Release(sc); rerr != nil && err == nil {
			sum, err = "", fmt.Errorf("remove the staged release folder: %w", rerr)
		}
	}()
	// The Tree holds what it opens, and Windows removes no folder held open,
	// so the staged folder is summed by the Root the sandbox answers.
	if sum, err = p.Remote.Sum(ctx, sc.Root); err != nil {
		return "", fmt.Errorf("sum the staged release folder: %w", err)
	}
	return sum, nil
}

// writeFolder writes files to <out>/<version>/ and answers the treesum of
// the folder written, which must be want. out must exist; a version folder
// that exists already is refused, for a release folder is written once and
// never over another. The lock of out is held while the folder is written.
func writeFolder(ctx context.Context, p port.Ports, out, version string, files []model.File, want string) error {
	root, err := ReleasesFolder(p, out)
	if err != nil {
		return err
	}
	typed := out
	out, p = shownFolder(typed), typedPorts(p, typed)
	hold, err := waitForRoot(LockWait, nil)(ctx, p.Lock, root)
	if err != nil {
		return fmt.Errorf("the folder %s is busy (%w): %w", out, ErrFolderBusy, err)
	}
	werr := writeLocked(p, root, out, version, files)
	if rerr := p.Lock.Release(hold); rerr != nil && werr == nil {
		werr = fmt.Errorf("the lock on %s could not be put back: %w", out, rerr)
	}
	if werr != nil {
		return werr
	}
	written, err := p.Tree.OpenIn(root, version)
	if err != nil {
		return fmt.Errorf("open the release folder written: %w", err)
	}
	got, err := p.Remote.Sum(ctx, written)
	if err != nil {
		return fmt.Errorf("sum the release folder written: %w", folderCause(typed, err))
	}
	if got != want {
		return fmt.Errorf("the release folder %s written in %s sums to %s, not the %s planned", version, out, got, want)
	}
	return nil
}

// ReleasesFolder opens out, the folder releases are written in; one that is
// not there is refused, by a plan of a release as by its write.
func ReleasesFolder(p port.Ports, out string) (model.Root, error) {
	root, name, err := typedFolder(p.Tree, out)
	if errors.Is(err, fs.ErrNotExist) {
		return "", &release.Refusal{Msg: fmt.Sprintf("the folder %s does not exist", name), Hint: "make the folder the releases are written in, then run this again", Advice: true}
	}
	if err != nil {
		return "", fmt.Errorf("open %s: %w", name, err)
	}
	return root, nil
}

// writeLocked is writeFolder's writes, under the lock of root, which a refusal
// calls out.
func writeLocked(p port.Ports, root model.Root, out, version string, files []model.File) error {
	if _, err := p.Tree.Stat(root, version); err == nil {
		return &release.Refusal{
			Msg:  fmt.Sprintf("the release %s is written already in %s", version, out),
			Hint: "a release folder is written once; make the next release, or write this one to another folder", Advice: true,
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("look for %s in %s: %w", version, out, err)
	}
	for _, f := range files {
		if err := p.Writer.Replace(root, path.Join(version, f.Path), f.Data); err != nil {
			return fmt.Errorf("%s could not be written: %w", f.Path, err)
		}
	}
	return nil
}

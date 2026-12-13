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
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The files and folders of a release folder that gragas makes.
const (
	// FolderBundle is the release's bundle: every rule in every status.
	FolderBundle = "bundle.json"
	// FolderChangelog is every release so far, newest first.
	FolderChangelog = "changelog.json"
	// FolderHealth is the release's health numbers.
	FolderHealth = "health.json"
	// FolderProof is the release's proof grid.
	FolderProof = "proof.json"
	// folderPlugins holds plugins/<tool>/<version>/, a plugin's manifest
	// and module.
	folderPlugins = "plugins"
	// folderCheckers holds the owner's checker code, by its name.
	folderCheckers = "checkers"
	// GoAnalyzers is the name the Go analyzers' source is held under in
	// checkers/.
	GoAnalyzers = "go-analyzers"
)

// OwnerInputs are what the rulebook's owner builds and hands the release,
// which gragas does not make. Each lands in the folder whole, at its place.
type OwnerInputs struct {
	// Package is the package file, written at the folder's root by its name.
	// The zero value is none.
	Package OwnerFile
	// Checkers are the built ESLint code, each folder written under
	// checkers/<name>/.
	Checkers []OwnerFolder
	// GoAnalyzers is the folder of the Go analyzers' source, written under
	// checkers/go-analyzers/; "" is none.
	GoAnalyzers string
}

// OwnerFile is one file of the owner's: the folder it is in and its name.
type OwnerFile struct{ Dir, Name string }

// OwnerFolder is one folder of the owner's, by the name it is held under.
type OwnerFolder struct{ Name, Dir string }

// ReleaseInput is one input of a release as the plan states it.
type ReleaseInput struct {
	// At is where it lands in the folder, a file or a folder ending in "/".
	At string
	// From is where it was read: the folder gragas read, or the rulebook.
	From string
	// Digest is its digest: of a file its bytes, of a folder its treesum.
	Digest string
}

// checkerName says whether name has the form a checker's name takes:
// lowercase letters, digits and hyphens, not starting with a hyphen, so one
// path segment, and a name never places a file outside checkers/<name>/.
func checkerName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// RefusalOf is an error of a release's plan or write as the run answers it:
// a refusal with its word (refused when it names none) and hint, or the
// error itself.
func RefusalOf(err error) (*model.Refusal, bool, error) { return refusalOf(err) }

// folderAsk is what folderFiles reads beyond the plan.
type folderAsk struct {
	ask    ReleaseAsk
	dir    string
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
	body, err := EncodeBundle(p, b, f.ask.Releases.Contracts)
	if err := add(FolderBundle, body, err); err != nil {
		return nil, nil, err
	}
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
	presets, plugins, err := presetFolder(ctx, p, f.ask.Root, b.Book)
	if err != nil {
		return nil, nil, err
	}
	files = append(append(files, presets...), plugins...)
	pairs, err := filesBelow(p, f.ask.Root, path.Join(f.dir, proof.PairsDir), proof.PairsDir)
	if err != nil {
		return nil, nil, err
	}
	files = append(files, pairs...)
	owned, inputs, err := ownerFiles(ctx, p, f.ask.Inputs)
	if err != nil {
		return nil, nil, err
	}
	files = append(files, owned...)
	slices.SortFunc(files, func(a, b model.File) int { return strings.Compare(a.Path, b.Path) })
	for i := 1; i < len(files); i++ {
		if was, at := files[i-1].Path, files[i].Path; was == at || strings.HasPrefix(at, was+"/") {
			return nil, nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("two files of the release land at %s", was),
				Hint: "rename the owner's input that is named as a file or folder gragas writes",
			}
		}
	}
	return files, inputs, nil
}

// presetFolder is the preset files of the plugins that write one, at
// presets/<tool>/, and each such plugin as the lock holds it, its manifest and
// module at plugins/<tool>/<version>/. A plugin whose files are not the lock's
// digest is refused: the folder holds only what the lock names.
func presetFolder(ctx context.Context, p port.Ports, root model.Root, book model.Book) (presets, plugins []model.File, err error) {
	served, refs, err := presetChoice(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			presets, plugins, err = nil, nil, cerr
		}
	}()
	gen, err := generatePresets(ctx, p, root, book, served)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range gen.Files {
		presets = append(presets, model.File{Path: path.Join(presetsDir, f.Tool, f.File.Path), Data: f.File.Data})
	}
	for _, tool := range slices.Sorted(maps.Keys(refs)) {
		ref := refs[tool]
		pb, err := p.Bundles.Read(ctx, string(root), ref)
		if err != nil {
			return nil, nil, fmt.Errorf("read the plugin of %s: %w", tool, err)
		}
		if pb.Read != pb.Locked {
			return nil, nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s reads as %s, not the %s the lock holds", tool, pb.Read, pb.Locked),
				Hint: "install the plugin again, so its files are the ones the lock names",
			}
		}
		at := path.Join(folderPlugins, tool, ref.Version)
		plugins = append(plugins, model.File{Path: path.Join(at, "plugin.yaml"), Data: pb.Manifest},
			model.File{Path: path.Join(at, "plugin.wasm"), Data: pb.Module})
	}
	return presets, plugins, nil
}

// filesBelow is every file below dir in root, each at its path below dir
// placed under at, as the files they are.
func filesBelow(p port.Ports, root model.Root, dir, at string) ([]model.File, error) {
	entries, err := p.Tree.List(root, dir, model.Every)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var out []model.File
	for _, e := range entries {
		if e.Dir {
			continue
		}
		rel := e.Path
		if dir != "" && dir != "." {
			rel = strings.TrimPrefix(e.Path, dir+"/")
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Path, err)
		}
		out = append(out, model.File{Path: path.Join(at, rel), Data: data})
	}
	return out, nil
}

// checkerFolders are the folders of checker code the release holds, each
// named checker in turn and the Go analyzers last. A name that is not one
// path segment, or the Go analyzers' own, or a name given twice is refused.
func checkerFolders(in OwnerInputs) ([]OwnerFolder, error) {
	folders := slices.Clone(in.Checkers)
	for i, c := range folders {
		if !checkerName(c.Name) || c.Name == GoAnalyzers {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the checker name %q is not a name the release can hold", c.Name),
				Hint: "name a checker in lower case letters, digits and hyphens, and not " + GoAnalyzers,
			}
		}
		if slices.ContainsFunc(folders[:i], func(o OwnerFolder) bool { return o.Name == c.Name }) {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the checker %s is named twice", c.Name),
				Hint: "give each checker its own name",
			}
		}
	}
	if in.GoAnalyzers != "" {
		folders = append(folders, OwnerFolder{Name: GoAnalyzers, Dir: in.GoAnalyzers})
	}
	return folders, nil
}

// packageFile is the package file as the folder holds it, at its root under
// its own name, and its input with the digest of its bytes. A name that is
// not one file name is refused before anything is read.
func packageFile(p port.Ports, pkg OwnerFile) (model.File, ReleaseInput, error) {
	if n := pkg.Name; n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
		return model.File{}, ReleaseInput{}, &lifecycle.Refusal{
			Msg:  fmt.Sprintf("the package file %q is not one file name", n),
			Hint: "give the package file's path; the release holds it at its root under its own name",
		}
	}
	root, err := p.Tree.Open(pkg.Dir)
	if err != nil {
		return model.File{}, ReleaseInput{}, fmt.Errorf("open the folder of the package file %s: %w", pkg.Name, err)
	}
	data, err := p.Tree.Read(root, pkg.Name)
	if err != nil {
		return model.File{}, ReleaseInput{}, fmt.Errorf("read the package file %s: %w", pkg.Name, err)
	}
	input := ReleaseInput{At: pkg.Name, From: path.Join(pkg.Dir, pkg.Name), Digest: digest.Prefixed(data)}
	return model.File{Path: pkg.Name, Data: data}, input, nil
}

// ownerFiles are the owner's inputs as the folder holds them, and each input
// with its digest: a file's of its bytes, a folder's its treesum, taken where
// it was read. A checker named in a form that is not one path segment, or
// named twice, is refused before anything is read.
func ownerFiles(ctx context.Context, p port.Ports, in OwnerInputs) ([]model.File, []ReleaseInput, error) {
	folders, err := checkerFolders(in)
	if err != nil {
		return nil, nil, err
	}
	var files []model.File
	var inputs []ReleaseInput
	if in.Package != (OwnerFile{}) {
		f, input, err := packageFile(p, in.Package)
		if err != nil {
			return nil, nil, err
		}
		files, inputs = append(files, f), append(inputs, input)
	}
	for _, c := range folders {
		root, err := p.Tree.Open(c.Dir)
		if err != nil {
			return nil, nil, fmt.Errorf("open the checker folder %s: %w", c.Dir, err)
		}
		at := path.Join(folderCheckers, c.Name)
		got, err := filesBelow(p, root, "", at)
		if err != nil {
			return nil, nil, err
		}
		sum, err := p.Remote.Sum(ctx, root)
		if err != nil {
			return nil, nil, fmt.Errorf("sum the checker folder %s: %w", c.Dir, err)
		}
		files = append(files, got...)
		inputs = append(inputs, ReleaseInput{At: at + "/", From: c.Dir, Digest: sum})
	}
	return files, inputs, nil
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
	root, err := p.Tree.Open(sc.Dir)
	if err != nil {
		return "", fmt.Errorf("open the staged release folder: %w", err)
	}
	if sum, err = p.Remote.Sum(ctx, root); err != nil {
		return "", fmt.Errorf("sum the staged release folder: %w", err)
	}
	return sum, nil
}

// writeFolder writes files to <out>/<version>/ and answers the treesum of
// the folder written, which must be want. out must exist; a version folder
// that exists already is refused, for a release folder is written once and
// never over another. The lock of out is held while the folder is written.
func writeFolder(ctx context.Context, p port.Ports, out, version string, files []model.File, want string) error {
	root, err := p.Tree.Open(out)
	if errors.Is(err, fs.ErrNotExist) {
		return &lifecycle.Refusal{Msg: fmt.Sprintf("the folder %s does not exist", out), Hint: "make the folder the releases are written in, then run this again"}
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", out, err)
	}
	hold, err := p.Lock.Take(ctx, root, model.RootLock)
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
		return fmt.Errorf("sum the release folder written: %w", err)
	}
	if got != want {
		return fmt.Errorf("the release folder written at %s sums to %s, not the %s planned", path.Join(out, version), got, want)
	}
	return nil
}

// writeLocked is writeFolder's writes, under the lock of root.
func writeLocked(p port.Ports, root model.Root, out, version string, files []model.File) error {
	if _, err := p.Tree.Stat(root, version); err == nil {
		return &lifecycle.Refusal{
			Msg:  fmt.Sprintf("the release %s is written already at %s", version, path.Join(out, version)),
			Hint: "a release folder is written once; make the next release, or write this one to another folder",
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

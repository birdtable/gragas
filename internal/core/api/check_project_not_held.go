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
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// A run line with {table} starts a file of the installed release in CI, in the
// step after a check that passed. So where a tool with a rule in play has such
// a line, or a CI file holds the line of one with none or of one of other parts
// than the project's, a check that could not hold the installed copy to the lock
// does not pass. The finding names no rule,
// so nothing that clears a rule clears it. A copy that is not there is no such
// finding: the line then starts nothing.

// installedRead is what a run knew of the installed builds when it held them.
type installedRead struct {
	release releaseAt
	// pin is the release the project's pin names, "" for a folder.
	pin string
	// tried is Loaded.Tried.
	tried string
	// lock is the project's lock, nil where there is none, and at its file.
	lock *model.LockRecord
	at   string
	// locates are the places a build is looked for in, and opened the manifests
	// of the plugins they were read from, by tool.
	locates []installLocate
	opened  map[string]plugin.Tool
	// err is why no place is known, nil where the plugins were read.
	err error
	// further are the same of each rulebook of the pin past the first, whose
	// release is held to its own entry of the lock; rulebook names it.
	further  []installedRead
	rulebook string
}

// readInstalled asks the project's plugins where a build of rulebook lies, and
// where one of each further release of got does.
func readInstalled(ctx context.Context, rulebook releaseAt, l project.Loaded, ask ProjectAsk, tested *model.Tested, got *pinnedRelease) installedRead {
	by := installedRead{release: rulebook, pin: l.Pin.Version, tried: l.Tried, lock: l.Records.Lock, at: path.Join(l.Folder, ask.Files.Lock)}
	by.locates, by.opened, by.err = installLocates(ctx, rulebook, ask.Plugins, tested)
	if got == nil {
		return by
	}
	for i := 1; i < len(got.entries); i++ {
		v := l.Of(i)
		of := installedRead{rulebook: v.Pin.Rulebook, lock: v.Records.Lock}
		of.locates, _, of.err = installLocates(ctx, atRelease(rulebook.tree, v.Rulebook, &got.entries[i]), ask.Plugins, tested)
		by.further = append(by.further, of)
	}
	return by
}

// notHeldRuns is a finding at the lock for each of tools whose run line holds
// {table}, by the manifest the release ships or the one that was opened, where
// the copy the line runs could not be held. A plugin that does not open so hides
// no line. A shipped manifest that cannot be read is one too, for its line is
// not known.
func (by installedRead) notHeldRuns(tools []string) []model.GateFinding {
	var out []model.GateFinding
	add := func(tool, why, fix string) {
		msg := "the installed release was not held to the lock for the CI line of " + tool + ": " + why
		if !slices.ContainsFunc(out, func(f model.GateFinding) bool { return f.Msg == msg }) {
			out = append(out, gateFinding(model.GateReleaseNotHeld, "tool "+tool, by.at, 0, msg, fix))
		}
	}
	for _, tool := range tools {
		manifests, refused := by.release.manifestsOf(tool)
		for _, err := range refused {
			add(tool, "its line is not known: "+err.Error(), "fetch the release again, then run the check again")
		}
		if m, ok := by.opened[tool]; ok {
			manifests = append(manifests, m)
		}
		for _, m := range manifests {
			if !takesTable(m) {
				continue
			}
			if why, fix := by.notHeld(m); why != "" {
				add(tool, why, fix)
			}
		}
	}
	return out
}

// startsFile says the run line of tool starts a file of the installed release, by
// a manifest the release ships or the one that was opened.
func (by installedRead) startsFile(tool string) bool {
	shipped, _ := by.release.manifestsOf(tool)
	return slices.ContainsFunc(shipped, takesTable) || takesTable(by.opened[tool])
}

// toolsInPlay are the tools of inPlay, each once, in order.
func toolsInPlay(inPlay []audit.Binding) []string {
	out := make([]string, 0, len(inPlay))
	for _, b := range inPlay {
		out = append(out, b.Tool)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// notHeld is why the copy that m's run line runs was not held to the lock, and
// what mends it, both "" where it was looked for and the lock holds the file the
// line starts and the table it is given. The pin is asked first: a lock left
// beside the pin of a folder is of no release the project follows.
func (by installedRead) notHeld(m plugin.Tool) (why, fix string) {
	if by.tried != "" {
		return by.tried + " is no release a lock could hold", "run gragas check without --try-rulebook"
	}
	if by.pin == "" {
		return "the pin names a folder, and no release a lock could hold", "pin a release"
	}
	version := by.lock.ReleaseVersion()
	if by.err != nil {
		return by.err.Error(), "run the check where the plugins are installed and approved"
	}
	const approve = "approve the plugin the release ships for it, then run the check again"
	if _, ok := by.opened[m.Tool]; !ok {
		return "no approved plugin of it was opened, so its copy was not looked for", approve
	}
	name, err := by.release.packageName(*m.Locate.Npm)
	if err != nil {
		return err.Error(), "take a release that is published as a package"
	}
	looked := slices.ContainsFunc(by.locates, func(l installLocate) bool { return l.name == name && l.resolveFrom == *m.ResolveFrom })
	if !looked {
		return "no copy was looked for in " + *m.ResolveFrom, approve
	}
	for _, file := range append(startedFiles(m), checkersTable) {
		if !slices.ContainsFunc(by.lock.First().Files, func(f model.LockFile) bool { return f.Path == file }) {
			return "the lock of release " + version + " holds no " + file, "take a release that ships it"
		}
	}
	return "", ""
}

// startedFiles are the files of the release that m's run line names, by their
// paths in it. The manifest is judged: {build} is a folder directly after
// <resolve_from>/ at a word's start.
func startedFiles(m plugin.Tool) []string {
	var out []string
	for w := range strings.FieldsSeq(*m.Wiring.RunLine) {
		if _, file, ok := strings.Cut(w, "{"+plugin.HoleBuild+"}/"); ok {
			out = append(out, file)
		}
	}
	return out
}

// manifestsOf are the manifests of tool that r ships, every version of them, and
// why each other could not be read. A folder with no list of digests is read as
// it lies: what it says can end a check and never pass one.
func (r releaseAt) manifestsOf(tool string) (out []plugin.Tool, refused []error) {
	read := r.folderTool
	var versions []string
	if r.held != nil {
		read = func(name, version string) (*plugin.Tool, error) { return releasedTool(r.tree, *r.held, name, version) }
		for _, ref := range shippedRefs(*r.held) {
			if ref.Name == tool {
				versions = append(versions, ref.Version)
			}
		}
	} else {
		var err error
		if versions, err = r.folderVersions(tool); err != nil {
			return nil, []error{err}
		}
	}
	for _, version := range versions {
		switch m, err := read(tool, version); {
		case err != nil:
			refused = append(refused, err)
		case m != nil:
			out = append(out, *m)
		}
	}
	return out, refused
}

// folderVersions are the folders below plugins/<tool> of a release read as it
// lies, none where it has no such folder.
func (r releaseAt) folderVersions(tool string) ([]string, error) {
	at := path.Join(folderPlugins, tool)
	if !fs.ValidPath(at) {
		return nil, nil // no folder has the name
	}
	files, err := r.tree.FS(r.root)
	if err != nil {
		return nil, fmt.Errorf("open the rulebook's folder: %w", err)
	}
	entries, err := fs.ReadDir(files, at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s of the rulebook: %w", at, err)
	}
	var out []string
	for _, e := range entries {
		if !e.Type().IsRegular() { // a file there is no version's folder
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// folderTool is releasedTool for a release read as it lies: nil where the folder
// holds no manifest, or a harness's.
func (r releaseAt) folderTool(name, version string) (*plugin.Tool, error) {
	at := path.Join(folderPlugins, name, version, pluginbundle.ManifestFile)
	data, err := r.read(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s of the rulebook: %w", at, err)
	}
	m, err := pluginbundle.ReadManifest(name+" "+version, data)
	if err != nil {
		return nil, fmt.Errorf("read %s of the rulebook: %w", at, err)
	}
	if m.Tool == nil {
		return nil, nil
	}
	if m.Tool.Tool != name {
		return nil, fmt.Errorf("%s of the rulebook is the manifest of %s", at, plugin.Shown(m.Tool.Tool))
	}
	if err := plugins.Judge(*m.Tool); err != nil {
		return nil, fmt.Errorf("%s of the rulebook is refused: %w", at, err)
	}
	return m.Tool, nil
}

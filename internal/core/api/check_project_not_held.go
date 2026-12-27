package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A run line with {table} starts a file of the installed release in CI, in the
// step after a check that passed. So where a tool with a rule in play has such
// a line, a check that could not hold the installed copy to the lock does not
// pass. The finding names no rule, so nothing that clears a rule clears it. A
// copy that is not there is no such finding: the line then starts nothing.

// installedRead is what a run knew of the installed builds when it held them.
type installedRead struct {
	// lock is the project's lock, which holds no release where there is none.
	lock *model.LockRecord
	// locates are the places a build was looked for in, and opened the manifests
	// of the plugins they were read from, by tool.
	locates []installLocate
	opened  map[string]plugin.Tool
	// why is why no place was known, "" where the plugins were read.
	why string
}

// notHeldRuns is a finding at the lock for each tool of inPlay whose run line
// holds {table}, by the manifest the release r ships or the one that was opened,
// where by could not hold the copy the line runs. A plugin that does not open so
// hides no line. A shipped manifest that cannot be read is one too, for its line
// is not known.
func notHeldRuns(r releaseAt, inPlay []audit.Binding, by installedRead, at string) []model.GateFinding {
	var out []model.GateFinding
	add := func(tool, why, fix string) {
		msg := "the installed release was not held to the lock for the CI line of " + tool + ": " + why
		if !slices.ContainsFunc(out, func(f model.GateFinding) bool { return f.Msg == msg }) {
			out = append(out, gateFinding(model.GateReleaseNotHeld, "tool "+tool, at, 0, msg, fix))
		}
	}
	for _, tool := range toolsInPlay(inPlay) {
		var manifests []plugin.Tool
		if m, ok := by.opened[tool]; ok {
			manifests = append(manifests, m)
		}
		if r.held != nil {
			for _, ref := range shippedRefs(*r.held) {
				if ref.Name != tool {
					continue
				}
				m, err := releasedTool(r.tree, *r.held, ref.Name, ref.Version)
				switch {
				case err != nil:
					add(tool, "its line is not known: "+err.Error(), "fetch the release again, then run the check again")
				case m != nil:
					manifests = append(manifests, *m)
				}
			}
		}
		for _, m := range manifests {
			if !takesTable(m) {
				continue
			}
			if why, fix := by.notHeld(r, m); why != "" {
				add(tool, why, fix)
			}
		}
	}
	return out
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
// line starts and the table it is given.
func (by installedRead) notHeld(r releaseAt, m plugin.Tool) (why, fix string) {
	version := by.lock.ReleaseVersion()
	if version == "" {
		return "the project has no lock of a release", "take a release with gragas init, which writes the lock"
	}
	if by.why != "" {
		return by.why, "run the check where the plugins are installed and approved"
	}
	if _, ok := by.opened[m.Tool]; !ok {
		return "no approved plugin of it was opened, so its copy was not looked for", "approve the plugin the release ships for it, then run the check again"
	}
	name, err := r.packageName(*m.Locate.Npm)
	if err != nil {
		return err.Error(), "take a release that is published as a package"
	}
	looked := slices.ContainsFunc(by.locates, func(l installLocate) bool { return l.name == name && l.resolveFrom == *m.ResolveFrom })
	if !looked {
		return "no copy was looked for in " + *m.ResolveFrom, "approve the plugin the release ships for it, then run the check again"
	}
	for _, file := range append(startedFiles(m), checkersTable) {
		if !slices.ContainsFunc(by.lock.Files, func(f model.LockFile) bool { return f.Path == file }) {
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
	for _, w := range strings.Fields(*m.Wiring.RunLine) {
		if _, file, ok := strings.Cut(w, "{"+plugin.HoleBuild+"}/"); ok {
			out = append(out, file)
		}
	}
	return out
}

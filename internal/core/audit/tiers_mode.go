package audit

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// The modes git's index holds a file with.
const (
	ModePlain = "100644"
	ModeRuns  = "100755"
	ModeLink  = "120000"
)

// keyHookMode is the key of a finding on a hook file's mode.
const keyHookMode = "hook mode"

// mendHookMode is what such a finding asks for. The mode is staged by itself, since a system with no such bit has no
// other way to set it.
const mendHookMode = "make this file executable and stage it with git add --chmod=+x (for a link, put the hook's own file in its place first)"

// Mode is the mode the index holds file with, "" and why where it is not known.
func (t TrackedFiles) Mode(file string) (mode, why string) {
	switch {
	case !t.Known:
		return "", "git's index could not be listed"
	case !slices.Contains(t.Paths, file):
		return "", "it is not in git's index"
	case slices.Contains(t.Links, file):
		return ModeLink, ""
	case slices.Contains(t.Runs, file):
		return ModeRuns, ""
	}
	return ModePlain, ""
}

// hookModes holds each hook file that is there to the mode ModeRuns in git's index, which is what a clone gets,
// whatever this disk says. The files whose mode is not known are one row by the rule: not judged is no pass.
func (t *tierRun) hookModes() {
	if t.in.IndexMode == nil || t.in.Tiers.Rules.HookMode == "" {
		return
	}
	unknown, why := []string{}, ""
	for _, name := range t.in.Tiers.hookFiles() {
		if info, err := fs.Stat(t.in.Repo, name); errors.Is(err, fs.ErrNotExist) || err == nil && info.IsDir() {
			continue
		}
		switch mode, not := t.in.IndexMode(name); mode {
		case ModeRuns:
		case "":
			unknown, why = append(unknown, name), not
		default:
			if mode == ModeLink {
				mode += " (a link)"
			}
			t.addAt(name, t.in.Tiers.Rules.HookMode, keyHookMode, 0, "the hook "+name+" is "+mode+" in git's index, and a hook file has to be "+ModeRuns+" there")
		}
	}
	if len(unknown) == 0 {
		return
	}
	last := len(unknown) - 1
	said := unknown[last]
	if last > 0 {
		said = strings.Join(unknown[:last], ", ") + " and " + said
	}
	rule := t.in.Tiers.Rules.HookMode
	t.res.NotChecked = append(t.res.NotChecked, NotChecked{Tool: "tiers", Partial: true, Rule: rule, Why: rule + " was not checked for " + said + ": " + why})
}

// hookFiles is the files the table names for a hook that are the hook itself, sorted: one with the hook's own name, in a
// folder a repository can hold. A hook runner's config is no program, and no index holds a file of .git.
func (t Tiers) hookFiles() []string {
	var out []string
	for hook, files := range t.Wired {
		for _, f := range files {
			if path.Base(f) == hook && !strings.HasPrefix(f, ".git/") {
				out = append(out, f)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

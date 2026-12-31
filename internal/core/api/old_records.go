package coreapi

// The record files and manifests an earlier gragas read as YAML. They are known by name
// alone and never read: a project that still has one must not lose what a
// person wrote in it without a word.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unreadRecord is a ledger command refused because an old record file is
// there: msg names it, and wayOn says how to carry it over.
type unreadRecord struct {
	msg string
	wayOn
}

func (e *unreadRecord) Error() string { return e.msg }

// oldRecord is the file an earlier gragas kept in place of the record file
// name of the project l, and whether it is there. A file that cannot be asked
// about counts as there.
func oldRecord(tree port.Tree, l project.Loaded, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	file := path.Join(l.Folder, yamlName(name))
	_, err := tree.Stat(l.Root, file)
	return file, !errors.Is(err, fs.ErrNotExist)
}

// oldManifestChecks adds a finding for each old manifest of the project l, the
// root's and each package's, found as the manifests that are read are.
func oldManifestChecks(ctx context.Context, p port.Ports, repo fs.FS, l project.Loaded, ask ProjectAsk, out model.ProjectCheck) (model.ProjectCheck, error) {
	name := ask.Files.Manifest
	if name == "" {
		return out, nil
	}
	tree := p.Tree
	dirs, _, _, _, err := manifestDirs(ctx, p, repo, l, yamlName(name), ask)
	if err != nil {
		return out, err
	}
	for _, dir := range append([]string{l.Folder}, dirs...) {
		old := path.Join(dir, yamlName(name))
		if _, err := tree.Stat(l.Root, old); errors.Is(err, fs.ErrNotExist) {
			continue // tracked, and gone from the work tree
		}
		out.Findings = append(out.Findings, gateFinding(model.GateUnreadRecord, "manifest", old, 0,
			unread(old)+", so what it declares does not hold", carryOver(old, path.Join(dir, name))))
	}
	return out, nil
}

// oldManifestAbove is the error of the nearest old manifest at rel or above
// it, up to the pin's folder: what applies to rel is not answered without it.
func oldManifestAbove(tree port.Tree, l project.Loaded, name, rel string) error {
	if name == "" {
		return nil
	}
	for dir := rel; ; dir = path.Dir(dir) {
		old := path.Join(dir, yamlName(name))
		if _, err := tree.Stat(l.Root, old); err == nil {
			return projectNotReady(&project.FileError{Path: old,
				Msg: fmt.Sprintf("is not read any more: %s", carryOver(old, path.Join(dir, name)))})
		}
		if dir == "." || dir == l.Folder {
			return nil
		}
	}
}

// yamlName is the name an earlier gragas gave the file now called name.
func yamlName(name string) string { return strings.TrimSuffix(name, path.Ext(name)) + ".yaml" }

// unread says that the file old is passed over, and carryOver how what a
// person wrote in it reaches the file that is read.
func unread(old string) string { return old + " is not read any more" }

func carryOver(old, file string) string {
	if path.Ext(file) == ".jsonl" {
		return "turn each entry of " + old + " into a line of JSON with \"format\":1, its keys sorted and no spaces, as jq -cS writes it, save the lines as " + file + ", and delete " + old
	}
	return "turn " + old + " into one line of JSON with its keys sorted and no spaces, as jq -cS writes it, save it as " + file + ", and delete " + old
}

// waiversUnreadChecks adds a finding for each waivers file the project holds,
// name or an older one. No line of it is read, and gragas leaves it there.
func waiversUnreadChecks(tree port.Tree, l project.Loaded, name string, out model.ProjectCheck) model.ProjectCheck {
	if name == "" {
		return out
	}
	for _, file := range []string{path.Join(l.Folder, name), path.Join(l.Folder, yamlName(name))} {
		if _, err := tree.Stat(l.Root, file); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		out.Findings = append(out.Findings, gateFinding(model.GateUnreadRecord, "waivers", file, 0,
			file+" is not read, so the waivers in it count for nothing",
			"write each as a line of skip in "+l.PinPath+", as gragas waive does, and delete "+file))
	}
	return out
}

// baselinesUnreadChecks adds a finding for each baselines file of an earlier
// gragas the project holds, beside name, the record of old findings. Neither
// is read.
func baselinesUnreadChecks(tree port.Tree, l project.Loaded, name string, out model.ProjectCheck) model.ProjectCheck {
	if name == "" {
		return out
	}
	for _, old := range []string{"baselines.json", "baselines.yaml"} {
		file := path.Join(l.Folder, path.Dir(name), old)
		if _, err := tree.Stat(l.Root, file); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		out.Findings = append(out.Findings, gateFinding(model.GateUnreadRecord, "baselines", file, 0,
			unread(file)+", so the baselines in it count for nothing",
			"delete "+file+" and record the findings with gragas baseline <report> --apply"))
	}
	return out
}

// oldRecordChecks adds what the old record files of l say: a finding for each
// that a person wrote, and a row for the state file, which the next fetch
// writes again.
func oldRecordChecks(tree port.Tree, l project.Loaded, files ProjectNames, out model.ProjectCheck) model.ProjectCheck {
	out = waiversUnreadChecks(tree, l, files.Waivers, out)
	out = baselinesUnreadChecks(tree, l, files.Baselines, out)
	if old, there := oldRecord(tree, l, files.State); there {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: old + " is left over from an earlier gragas and is not read: the next fetch writes " +
			path.Join(l.Folder, files.State) + ", so delete it"})
	}
	return out
}

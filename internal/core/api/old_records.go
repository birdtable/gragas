package coreapi

// The record files an earlier gragas wrote as YAML. They are known by name
// alone and never read: a project that still has one must not lose what a
// person wrote in it without a word.

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unreadRecord is a ledger command refused because an old record file is
// there: msg names it, hint says how to carry it over.
type unreadRecord struct{ msg, hint string }

func (e *unreadRecord) Error() string { return e.msg }

// oldRecord is the file an earlier gragas kept in place of the record file
// name of the project l, and whether it is there. A file that cannot be asked
// about counts as there.
func oldRecord(tree port.Tree, l project.Loaded, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	file := path.Join(l.Folder, strings.TrimSuffix(name, path.Ext(name))+".yaml")
	_, err := tree.Stat(l.Root, file)
	return file, !errors.Is(err, fs.ErrNotExist)
}

// unread says that the file old is passed over, and carryOver how what a
// person wrote in it reaches the file that is read.
func unread(old string) string { return old + " is not read any more" }

func carryOver(old, file string) string {
	return "turn " + old + " into one line of JSON with its keys sorted and no spaces, as jq -cS writes it, save it as " + file + ", and delete " + old
}

// oldRecordChecks adds what the old record files of l say: a finding for each
// that a person wrote, and a row for the state file, which the next fetch
// writes again.
func oldRecordChecks(tree port.Tree, l project.Loaded, files ProjectNames, out model.ProjectCheck) model.ProjectCheck {
	for _, r := range []struct{ what, name string }{{"waivers", files.Waivers}, {"baselines", files.Baselines}} {
		if old, there := oldRecord(tree, l, r.name); there {
			out.Findings = append(out.Findings, gateFinding(model.GateUnreadRecord, r.what, old, 0,
				unread(old)+", so the "+r.what+" in it count for nothing", carryOver(old, path.Join(l.Folder, r.name))))
		}
	}
	if old, there := oldRecord(tree, l, files.State); there {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: old + " is left over from an earlier gragas and is not read: the next fetch writes " +
			path.Join(l.Folder, files.State) + ", so delete it"})
	}
	return out
}

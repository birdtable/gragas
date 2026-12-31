package audit

import (
	"bytes"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// OwnHook is what a project keeps for one hook of git's.
type OwnHook struct {
	Name string
	// Files are the tracked files that are the hook itself, in the tier
	// table's order.
	Files []OwnHookFile
	// Lefthook is the tracked lefthook file that holds the hook, "" for none.
	Lefthook string
}

// OwnHookFile is one of them; Unread is why its bytes are not known.
type OwnHookFile struct {
	File   string
	Bytes  []byte
	Unread string
}

// HookNotRun is a hook of the project's that git does not start in this clone,
// and Mend the line that makes it do so.
type HookNotRun struct{ Hook, File, Mend string }

// HookUnjudged is a hook of which it is not known whether git starts the
// project's own.
type HookUnjudged struct{ Hook, File, Why string }

// JudgeHooks holds each hook the project keeps to what this clone's git would
// start.
func JudgeHooks(own []OwnHook, here model.HooksHere) (notRun []HookNotRun, unjudged []HookUnjudged) {
	for _, o := range own {
		file, mend := o.Lefthook, "lefthook install"
		if len(o.Files) > 0 {
			file = o.Files[0].File
			mend = "git config core.hooksPath " + path.Dir(file)
			if path.Dir(file) == huskyDir {
				mend = "npx husky"
			}
		}
		there, has := here.Files[o.Name]
		switch {
		case file == "" || o.startedBy(there, has, here.Below):
		case !has:
			notRun = append(notRun, HookNotRun{Hook: o.Name, File: file, Mend: mend})
		default:
			unjudged = append(unjudged, HookUnjudged{Hook: o.Name, File: file, Why: o.notCompared(there)})
		}
	}
	return notRun, unjudged
}

// huskyDir is the folder husky keeps a project's hooks in. husky sets git to
// its folder _ below it, whose file of a hook's name runs the one in huskyDir.
const huskyDir = ".husky"

// startedBy says the folder git takes hooks from starts the project's own hook
// of o: there is what it holds under the name, has whether it holds anything,
// and below where it is below the project's root.
func (o OwnHook) startedBy(there model.HookThere, has bool, below string) bool {
	if o.Lefthook != "" && has {
		return true
	}
	return slices.ContainsFunc(o.Files, func(f OwnHookFile) bool {
		if has && below == huskyDir+"/_" && path.Dir(f.File) == huskyDir {
			return true
		}
		return has && there.Unread == "" && f.Unread == "" && bytes.Equal(f.Bytes, there.Bytes)
	})
}

// notCompared is why a file the folder holds is not known to be the project's
// hook.
func (o OwnHook) notCompared(there model.HookThere) string {
	const theirs = "the file of that name in the folder git takes hooks from"
	if there.Unread != "" {
		return theirs + " is not compared: " + there.Unread
	}
	for _, f := range o.Files {
		if f.Unread != "" {
			return "the project's own file is not compared: " + f.Unread
		}
	}
	return theirs + " has other bytes"
}

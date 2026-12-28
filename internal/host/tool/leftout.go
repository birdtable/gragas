package tool

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-proc/proc"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// leftOut is the refusal of a program name that no kept folder of the PATH
// holds and a folder pinnedPath left out does, so that a person who put the
// folder there is told why it was not read and what mends it, never that the
// name is on no folder of the PATH. says is what starts name. nil for an
// unpinned find, which leaves nothing out, and for a name in no such folder.
// The look only asks whether the name is there: nothing in a folder left out
// is followed, judged or started.
func (t *Tool) leftOut(says, name string, in within) error {
	if in.root == "" {
		return nil
	}
	for dir := range strings.SplitSeq(t.cfg.Path, string(filepath.ListSeparator)) {
		slash, ok := pathFolder(dir)
		if !ok {
			continue
		}
		inside, err := t.folderInRoot(slash, in.root, "the folder "+hosttrust.Quote(dir)+" of the PATH a run is given")
		if err == nil && !inside {
			continue
		}
		if at, serr := os.Lstat(filepath.FromSlash(path.Join(slash, proc.LocalFileName(name)))); serr != nil || at.IsDir() {
			continue
		}
		says += ", and " + name + " is in a folder of the PATH a run is given that is left out: "
		if err == nil {
			return refused(says+"the folder "+hosttrust.Quote(dir)+" lies in the project",
				"put "+name+" in a folder outside the project, on the PATH")
		}
		why, fix := err.Error(), []string(nil)
		if r, ok := errors.AsType[*Refused](err); ok {
			why, fix = strings.TrimSuffix(r.Observed(), notRun), r.Steps()
		}
		return refused(says+why, append(fix, "or put "+name+" in a folder only this account and root can write, first on the PATH")...)
	}
	return nil
}

package release

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// restartOfBase is the finding of a history that begins at the restart r in
// place of the merge base's lines: none when r names the merge base's last
// entry, as a restart writes it over the merge base's history,
// and one when it names another, so the lines it replaced are not the merge
// base's.
func restartOfBase(in GateIn, r HistoryEntry) []model.GateFinding {
	last := ReadFile(in.BaseHistory).Last()
	if r.Restarts == last {
		return nil
	}
	base := "the merge base's last entry is " + short(last)
	if last == "" {
		base = "the merge base has no history"
	}
	return []model.GateFinding{gateFinding(model.GateRewritten, in.HistoryFile, r.Line, "history:"+in.HistoryFile,
		fmt.Sprintf("line %d of %s begins the history again at a restart that names the entry %s, and %s: a restart replaces the history of the merge base, and names its last entry",
			r.Line, in.HistoryFile, short(r.Restarts), base),
		"put back the merge base's lines as they are")}
}

// restartedSince is the finding of a branch made before the base ref's
// history began again at a restart: the base's tip begins at a
// restart the merge base does not, and HEAD does not begin at it either. The
// branch's lines hold to a history the base no longer has, so it is made
// again from the restart, with the commands of its own entries. since are
// the branch's own entries.
func restartedSince(in GateIn, now Chain, since []HistoryEntry) (model.GateFinding, bool) {
	tip, ok := ReadFile(in.TipHistory).Restart()
	if !ok || in.TipRef == "" {
		return model.GateFinding{}, false
	}
	for _, c := range []Chain{ReadFile(in.BaseHistory), now} {
		if r, ok := c.Restart(); ok && r.Digest == tip.Digest {
			return model.GateFinding{}, false
		}
	}
	var commands []string
	for _, e := range since {
		if e.Command != "" {
			command := e.Command + " --apply"
			if in.Said != nil {
				command = in.Said(command)
			}
			commands = append(commands, command)
		}
	}
	fix := fmt.Sprintf("make the branch again from %s: git switch --create <branch>-2 %s", in.TipRef, in.TipRef)
	if len(commands) > 0 {
		fix += ", then run there " + strings.Join(commands, "; ")
	}
	return gateFinding(model.GateRestarted, in.HistoryFile, 1, "history:"+in.HistoryFile,
		fmt.Sprintf("%s begins its history again at a restart (%s, %q) since this branch was made: the branch's %s holds lines %s no longer has",
			in.TipRef, short(tip.Digest), tip.Reason, in.HistoryFile, in.TipRef),
		fix), true
}

// short is a digest as a finding names it: its algorithm and first twelve
// hex digits.
func short(d model.Digest) string {
	s := string(d)
	if i := strings.IndexByte(s, ':'); i >= 0 && len(s) > i+13 {
		return s[:i+13]
	}
	return s
}

package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkProject holds the project l was loaded from (project.Load) to the
// bindings of the rulebook its pin names, once projectBook finds it ready. The
// project's units are the pin's folder and each package with a manifest
// (projectUnits), and a manifest that widens the pin is ErrNotReady. The
// bindings are the rung 0 (tool, key) ones of the active and trial rules in
// scope in a unit (project.Scope.Applies), and a rule an exemption lifts in a
// unit is a line of Exempt; each tool's config files are judged against the
// bindings of the units they govern (checkConfigs), then the tier contract,
// the exemptions, the skips (skipChecks), the baselines (baselineChecks),
// the installed files (installedChecks), then the names, the tracked files and the counts
// (repoChecks), the state, the release and the project's own checks
// (heldChecks), then the hook and CI lines init prints (wiringChecks). Of the
// project's files it writes state.json (stateChecks), and CheckProjectAt then
// writes holds.json; outside the project it keeps the explain index, when the
// ask keeps one and the kept index no longer holds (keepIndex). It runs no tool
// but the git behind the ask's History. A tool the check was to ask and could
// not vouch for ends the run in the error it is (the run's Halt).
// It reads nothing of the old engine: not the old Loaded, not .gragas/parts.
//
// The pinned release is read and verified once, by projectBook, and that copy
// is returned: nil where the book was read from source files.
//
// A file of a folder that went away reads as one never written, so an answer
// stands only while the project's folder, as opened before it was judged, and
// the rulebook's, as loaded, are still there; else the run ends on an error.
func checkProject(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, *pinnedRelease, error) {
	folder, err := p.Tree.OpenIn(l.Root, l.Folder)
	if err != nil {
		return model.ProjectCheck{}, nil, maskedRefusal(p.Owned, ask.NamesFile, fmt.Errorf("open the project's folder: %w", err))
	}
	out, got, halt := judgeProject(ctx, p, l, ask)
	for _, at := range []struct {
		whose string
		root  model.Root
	}{{"project", folder}, {"rulebook", l.Rulebook}} {
		if _, err := p.Tree.FS(at.root); err != nil {
			return model.ProjectCheck{}, nil, errors.Join(halt, maskedRefusal(p.Owned, ask.NamesFile,
				fmt.Errorf("the %s's folder went away or was replaced while it was checked: %w", at.whose, err)))
		}
	}
	return out, got, halt
}

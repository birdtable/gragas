package coreapi

// The lock's gragas row as init and upgrade write it: the release of gragas the
// run is, and the sums that release states for its archives, from the file the
// command names.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// checksumsFlag names the file of sums in place of the request for it.
const checksumsFlag = "--gragas-checksums"

// gragasRow is the row the lock is written with and what the plan says of it,
// for a run stamped as stamp over a lock that holds held, its sums read from
// data, the text of the named file, nil for none. A development build keeps held, and so does a run with no
// file. Other sums for the release the lock holds are refused.
func gragasRow(stamp string, data []byte, held model.LockGragas) (model.LockGragas, []string, error) {
	version, released := project.GragasRelease(stamp)
	if !released {
		if held.Version == "" {
			return held, []string{"this is a development build of gragas, so the lock names no gragas release"}, nil
		}
		return held, []string{"this is a development build of gragas, so the lock's gragas row stays at " + held.Version}, nil
	}
	switch {
	case data == nil && held.Version == version:
		return held, sumsLines(held, false), nil
	case data == nil && held.Version == "":
		return held, []string{"the lock names no gragas release: name the checksums.txt of gragas " + version + " with " + checksumsFlag + " to write it"}, nil
	case data == nil:
		return held, []string{"the lock's gragas row stays at " + held.Version + ": name the checksums.txt of gragas " + version + " with " + checksumsFlag + " to move it"}, nil
	}
	sums, err := project.ReadChecksums(version, data)
	if err != nil {
		return model.LockGragas{}, nil, &apply.NotReadyError{Reason: fmt.Sprintf("the sums of gragas %s could not be read: %v", version, err)}
	}
	if held.Version == version && held.Sums != sums {
		return model.LockGragas{}, nil, &apply.RefusedError{Reason: fmt.Sprintf("the lock holds gragas %s to other sums than these, and one release has one set of sums: the lock has linux_amd64 %s, darwin_arm64 %s, linux_arm64 %s, windows_amd64 %s; these are %s, %s, %s, %s",
			version, held.Sums.LinuxAmd64, held.Sums.DarwinArm64, held.Sums.LinuxArm64, held.Sums.WindowsAmd64, sums.LinuxAmd64, sums.DarwinArm64, sums.LinuxArm64, sums.WindowsAmd64)}
	}
	row := model.LockGragas{Version: version, Sums: sums}
	lines := sumsLines(row, true)
	if held.Version != "" && model.CompareVersions(version, held.Version) < 0 {
		lines = append(lines, "this gragas is older than the one the lock names: the row goes down from "+held.Version+" to "+version)
	}
	return row, lines, nil
}

// gragasMoves is the move of the lock's gragas row to version, nil where it
// stays, and with a first row what the plan says of the project's CI.
func (w upgradeWrite) gragasMoves(version string, to pinnedRelease, scopes []project.Scope) (*project.GragasMove, model.ProjectWiring, error) {
	held := w.r.lock.Gragas.Version
	if version == held {
		return nil, model.ProjectWiring{}, nil
	}
	move := &project.GragasMove{From: held, To: version}
	if held != "" {
		return move, model.ProjectWiring{}, nil
	}
	ci, err := w.firstCI(to, scopes)
	return move, ci, err
}

// firstCI is what init says of the project's CI, for a lock that gets its first
// gragas row with the release to, whose rules hold in scopes. The CI files are
// read and are no input of the plan, which writes none of them. Every word of it
// is said through the names list.
func (w upgradeWrite) firstCI(to pinnedRelease, scopes []project.Scope) (model.ProjectWiring, error) {
	p, l := w.r.p, w.r.l
	shipped, err := releasedTools(p.Tree, to.held)
	if err != nil {
		return model.ProjectWiring{}, fmt.Errorf("upgrade: %w", err)
	}
	ask := ProjectWiringAsk{Line: w.r.line, Tools: usedTools(to.book, scopes), Words: LoadCIWords(p.Assets), Tiers: w.r.ask.Tiers, Released: shipped}
	if ask.Line == nil {
		ask.Line = plainWords
	}
	// a root that cannot be opened holds no CI file, as wiredAt has it
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		repo = nil
	}
	files := wired{repo: repo}
	if repo != nil && l.Folder != "" && l.Folder != "." {
		files = wired{repo: projectFolder(repo, l.Folder), above: repo, below: l.Folder}
	}
	ci, err := ciAlone(ask, files)
	if err != nil {
		return model.ProjectWiring{}, fmt.Errorf("upgrade: %w", err)
	}
	return SaidWiring(w.r.say, ci), nil
}

// sumsLines is what a plan says of row, read says from the named file.
func sumsLines(row model.LockGragas, read bool) []string {
	lines := []string{
		"the lock holds gragas " + row.Version + " to these sums",
		"linux_amd64 " + row.Sums.LinuxAmd64,
		"linux_arm64 " + row.Sums.LinuxArm64,
		"darwin_arm64 " + row.Sums.DarwinArm64,
		"windows_amd64 " + row.Sums.WindowsAmd64,
	}
	if read {
		lines = append(lines, "they were read from the file named with "+checksumsFlag)
	}
	return lines
}

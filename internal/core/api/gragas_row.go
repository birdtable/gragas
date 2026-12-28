package coreapi

// The lock's gragas row as init and upgrade write it: the release of gragas the
// run is, and the sums that release states for its archives, from the file the
// command names.

import (
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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

// firstWorkflow is the CI workflow for the project l whose lock gets its first
// gragas row, "" where the lock held one, held, or l is below its repository's
// root.
func firstWorkflow(p port.Ports, l project.Loaded, held string) string {
	if held != "" || l.Folder != "" && l.Folder != "." {
		return ""
	}
	return LoadCIWords(p.Assets).read.Workflow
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

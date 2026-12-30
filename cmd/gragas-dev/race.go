package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

// module is the import path every package of the tree begins with.
const module = "github.com/birdtable/gragas"

// raceLeftOut is each package CI's go test -race leaves out, with why: a path, or a path ending
// "/..." for it and every package below it, as go's own pattern reads. Every package is still
// tested without -race on every leg; this list names only where the race detector finds nothing
// worth its time. A pattern that matches no package is refused, so the list cannot keep an entry
// for a package that moved.
func raceLeftOut() []struct{ pattern, why string } {
	return []struct{ pattern, why string }{
		{module + "/internal", "the repository's own checks: they read the tree and start no goroutine of their own to race, and -race makes them the leg's longest package (Taskfile.yml's NO_RACE_PUSH)"},
		{module + "/internal/repo/...", "the rulebook's and the gate's checks over the tree, read as the root's are (NO_RACE_PUSH)"},
		{module + "/internal/journeys", "the journeys run the built gragas as a child process, which -race on the test does not instrument"},
		{module + "/cmd/...", "the programs' own wiring: the packages each calls are raced where they live"},
	}
}

// raceMatch says whether the go pattern p, a path or a path ending "/...", names pkg.
func raceMatch(p, pkg string) bool {
	if base, ok := strings.CutSuffix(p, "/..."); ok {
		return pkg == base || strings.HasPrefix(pkg, base+"/")
	}
	return pkg == p
}

// racePackages is all without the packages raceLeftOut names, in all's order, and each pattern
// of raceLeftOut that names none of all.
func racePackages(all []string) (keep, stale []string) {
	used := make([]bool, len(raceLeftOut()))
	for _, pkg := range all {
		left := false
		for i, l := range raceLeftOut() {
			if raceMatch(l.pattern, pkg) {
				used[i], left = true, true
			}
		}
		if !left {
			keep = append(keep, pkg)
		}
	}
	for i, l := range raceLeftOut() {
		if !used[i] {
			stale = append(stale, l.pattern)
		}
	}
	return keep, stale
}

// raceFile is the list the nightly's race job reads, from the root: the packages race-packages
// prints, the module prefix taken off. -write makes it and -check compares it.
const raceFile = "gate/race.txt"

// runRacePackages is the race-packages command: the packages of the tree in -C that CI runs
// under go test -race, one a line, from go list ./... less raceLeftOut. With -write it writes
// them to raceFile, and with -check it fails when raceFile differs. It is red, and prints and
// writes nothing, when go list fails, when a pattern of raceLeftOut names no package, or when
// no package is left.
func runRacePackages(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("race-packages", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dir := fl.String("C", ".", "the folder go list runs in")
	write := fl.Bool("write", false, "write "+raceFile+" instead of printing")
	check := fl.Bool("check", false, "write nothing; fail when "+raceFile+" is stale")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || (*write && *check) {
		talk.Text(usage)
		return exitUsage
	}
	out, err := goOver(ctx, environ, *dir, "list", "./...")
	if err != nil {
		talk.Text("gragas-dev race-packages: " + err.Error() + "\n")
		return exitFailed
	}
	keep, stale := racePackages(strings.Fields(string(out)))
	if len(stale) > 0 {
		talk.Text("gragas-dev race-packages: these patterns name no package; take them out of raceLeftOut: " + strings.Join(stale, ", ") + "\n")
		return exitFailed
	}
	if len(keep) == 0 {
		talk.Text("gragas-dev race-packages: no package is left to race\n")
		return exitFailed
	}
	if *write || *check {
		if err := raceFileCommand(*dir, *check, keep, &say.Speaker{W: stdout}); err != nil {
			talk.Text("gragas-dev race-packages: " + err.Error() + "\n")
			return exitFailed
		}
		return exitDone
	}
	(&say.Speaker{W: stdout}).Text(strings.Join(keep, "\n") + "\n")
	talk.Text(fmt.Sprintf("%s%d packages under -race, %d patterns left out\n", reportMark, len(keep), len(raceLeftOut())))
	return exitDone
}

// raceFileCommand writes keep to raceFile in dir, or under check says whether
// the one on disk is current and writes none.
func raceFileCommand(dir string, check bool, keep []string, out *say.Speaker) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var want bytes.Buffer
	for _, pkg := range keep {
		want.WriteString(strings.TrimPrefix(pkg, module+"/") + "\n")
	}
	have, err := root.ReadFile(raceFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("root read file: %w", err)
	}
	current := err == nil && bytes.Equal(have, want.Bytes())
	switch {
	case check && !current:
		out.Text("stale " + raceFile + "\n")
		return errors.Join(errStale, out.Err)
	case current:
		out.Text("the race list is current\n")
		if check {
			out.Text(countLine(1, "files") + "\n")
		}
		return out.Err
	}
	if err := replaceIn(root, raceFile, want.Bytes()); err != nil {
		return err
	}
	out.Text("wrote " + raceFile + "\n")
	return out.Err
}

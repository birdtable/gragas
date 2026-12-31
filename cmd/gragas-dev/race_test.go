package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestRacePackagesLeavesOutWhatTheListNamesAndKeepsTheRest: a path names that package alone, a
// path ending /... names it and every package below it and none beside it that shares its
// prefix, every other package is kept in order, and a pattern that names nothing is stale.
// Planted failure: a pattern for a package the tree does not hold comes back stale. Risk: a
// package raced by no run because a pattern reached past it, or an entry kept for a package
// that moved.
func TestRacePackagesLeavesOutWhatTheListNamesAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	all := []string{
		module + "/cmd/gragas", module + "/cmd/gragas-dev",
		module + "/internal", module + "/internal/core/audit",
		module + "/internal/repo/rulebook", module + "/internal/repo/gatetest",
		module + "/internal/repository", module + "/internal/journeys", module + "/internal/journeys/kit",
	}
	keep, stale := racePackages(all)
	want := []string{module + "/internal/core/audit", module + "/internal/repository", module + "/internal/journeys/kit"}
	if !slices.Equal(keep, want) || len(stale) != 0 {
		t.Errorf("keep %q, stale %q; want %q and none stale", keep, stale, want)
	}
	if _, stale := racePackages(slices.DeleteFunc(slices.Clone(all), func(p string) bool { return p == module+"/internal/journeys" })); !slices.Equal(stale, []string{module + "/internal/journeys"}) {
		t.Errorf("with no journeys package, stale %q; want the journeys pattern alone", stale)
	}
	if !raceMatch(module+"/cmd/...", module+"/cmd") || raceMatch(module+"/cmd/...", module+"/cmdline") {
		t.Errorf("a /... pattern does not read as go's: it must name its own path and not a sibling that shares its prefix")
	}
}

// TestEveryPackageTheRaceRunLeavesOutSaysWhy: each pattern of raceLeftOut is a path of this
// module, written once, with a reason. Planted failure: none needed beyond the loop's own
// checks, each of which names the entry it refuses. Risk: a package left out of -race that no
// one can say why of.
func TestEveryPackageTheRaceRunLeavesOutSaysWhy(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, l := range raceLeftOut() {
		if !strings.HasPrefix(l.pattern+"/", module+"/") || seen[l.pattern] {
			t.Errorf("%q is not a path of %s, or is listed twice", l.pattern, module)
		}
		seen[l.pattern] = true
		if strings.TrimSpace(l.why) == "" {
			t.Errorf("%s is left out of -race with no reason", l.pattern)
		}
	}
}

// TestRacePackagesOverTheTreeNamesEveryPatternAndKeepsMost runs the command over this tree, as
// CI does: every pattern names a package, so none is stale, the root ./internal and the
// journeys are left out, and what is printed is the packages one a line. Risk: CI's race step
// handed an empty list, or one that keeps the root's 18 minutes.
func TestRacePackagesOverTheTreeNamesEveryPatternAndKeepsMost(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	if code := runRacePackages(t.Context(), configtest.Inherited(), []string{"-C", filepath.Join("..", "..")}, &out, &errs); code != exitDone {
		t.Fatalf("race-packages over the tree: exit %d\n%s", code, errs.String())
	}
	keep := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	for _, gone := range []string{module + "/internal", module + "/internal/journeys", module + "/cmd/gragas-dev"} {
		if slices.Contains(keep, gone) {
			t.Errorf("%s is in the race list", gone)
		}
	}
	if !slices.Contains(keep, module+"/internal/host/sandbox") {
		t.Errorf("internal/host/sandbox, which starts goroutines of its own, is not in the race list:\n%s", out.String())
	}
}

// raceFileProblem is what is wrong when the lines of gate/race.txt (comment lines and blanks left out) are not the
// packages the race-packages command prints, with the module prefix taken off, in the same order.
func raceFileProblem(file string, printed []string) string {
	var want, got []string
	for _, p := range printed {
		want = append(want, strings.TrimPrefix(p, module+"/"))
	}
	for line := range strings.SplitSeq(file, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			got = append(got, line)
		}
	}
	if slices.Equal(got, want) {
		return ""
	}
	for i := range max(len(got), len(want)) {
		g, w := "(end)", "(end)"
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			return "gate/race.txt has " + g + " where gragas-dev race-packages has " + w + ", at entry " + strconv.Itoa(i+1)
		}
	}
	return "gate/race.txt differs from gragas-dev race-packages"
}

// TestTheRaceFileIsWhatRacePackagesPrints holds gate/race.txt, the list the shared race job reads, equal to what
// gragas-dev race-packages prints over this tree: a package in one and not the other would run under -race in one
// place only. Planted failure: one line changed, or one dropped. Risk: a race job that skips a package, or races
// one the command leaves out.
func TestTheRaceFileIsWhatRacePackagesPrints(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	if code := runRacePackages(t.Context(), configtest.Inherited(), []string{"-C", filepath.Join("..", "..")}, &out, &errs); code != exitDone {
		t.Fatalf("race-packages over the tree: exit %d\n%s", code, errs.String())
	}
	printed := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	file, err := os.ReadFile(filepath.Join("..", "..", "gate", "race.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if p := raceFileProblem(string(file), printed); p != "" {
		t.Error(p)
	}
	lines := strings.Split(strings.TrimSuffix(string(file), "\n"), "\n")
	first := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "#") })
	if first < 0 {
		t.Fatal("gate/race.txt holds no package")
	}
	changed := slices.Clone(lines)
	changed[first] += "x"
	dropped := slices.Delete(slices.Clone(lines), first, first+1)
	for name, planted := range map[string][]string{"one line differs": changed, "one line dropped": dropped} {
		if raceFileProblem(strings.Join(planted, "\n")+"\n", printed) == "" {
			t.Errorf("%s: gate/race.txt is judged equal to the command's list", name)
		}
	}
	if p := raceFileProblem("# a comment\n\n"+string(file)+"\n# another\n", printed); p != "" {
		t.Errorf("comment lines and blanks are not ignored: %s", p)
	}
}

// TestTheRaceListIsWrittenAndChecked: -write makes gate/race.txt from go list less raceLeftOut,
// and -check is green on it. Planted failure: a line taken out by hand is red and the file is
// left as it is; -write mends it. Risk: a new package that no race run takes, since the list was
// edited by hand or not at all.
func TestTheRaceListIsWrittenAndChecked(t *testing.T) {
	t.Parallel()
	dir := raceTree(t)
	const want = "internal/a\ninternal/b\n"
	wantRace(t, dir, "-write", exitDone, want)
	wantRace(t, dir, "-check", exitDone, want)
	writeRoot(t, dir, map[string]string{raceFile: "internal/a\n"})
	wantRace(t, dir, "-check", exitFailed, "internal/a\n")
	wantRace(t, dir, "-write", exitDone, want)
}

// TestARaceListThatCannotBeMadeLeavesTheOldOne: go list failing, a pattern that names no
// package and no package left each end red, and gate/race.txt keeps its bytes. Planted failure:
// each of the three. Risk: the race job handed an empty or a half list.
func TestARaceListThatCannotBeMadeLeavesTheOldOne(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(*testing.T, string){
		"go list fails": func(t *testing.T, dir string) {
			t.Helper()
			writeRoot(t, dir, map[string]string{"go.mod": "no module\n"})
		},
		"a pattern names nothing": func(t *testing.T, dir string) {
			t.Helper()
			removeRaceFile(t, dir, "internal/journeys/a.go")
		},
		"no package is left": func(t *testing.T, dir string) {
			t.Helper()
			removeRaceFile(t, dir, "internal/a/a.go")
			removeRaceFile(t, dir, "internal/b/a.go")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := raceTree(t)
			writeRoot(t, dir, map[string]string{raceFile: "old\n"})
			spoil(t, dir)
			wantRace(t, dir, "-write", exitFailed, "old\n")
		})
	}
}

// raceTree is a module of this one's path that holds a package for each pattern of raceLeftOut
// and two that are raced.
func raceTree(t *testing.T) string {
	t.Helper()
	dir := testenv.TempDir(t)
	files := map[string]string{"go.mod": "module " + module + "\n\ngo 1.26\n", "gate/keep": ""}
	for _, pkg := range []string{"internal", "internal/repo/x", "internal/journeys", "cmd/x", "internal/a", "internal/b"} {
		files[pkg+"/a.go"] = "package a\n"
	}
	writeRoot(t, dir, files)
	return dir
}

func removeRaceFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

// wantRace runs race-packages with flag over dir and holds its exit and the race file's bytes.
func wantRace(t *testing.T, dir, flag string, exit int, file string) {
	t.Helper()
	var out, errs bytes.Buffer
	if code := runRacePackages(t.Context(), configtest.Inherited(), []string{flag, "-C", dir}, &out, &errs); code != exit {
		t.Fatalf("race-packages %s: exit %d, want %d\n%s%s", flag, code, exit, out.String(), errs.String())
	}
	if got := read(t, dir, raceFile); got != file {
		t.Errorf("after race-packages %s, %s holds %q; want %q", flag, raceFile, got, file)
	}
}

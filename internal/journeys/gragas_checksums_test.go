package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// sourceLine is the line that holds the source's folder, which a run makes anew.
var sourceLine = regexp.MustCompile(`(?m)^ +\S*/parent\.git$`)

// sumsOf is a checksums.txt of gragas version, each sum one letter long.
func sumsOf(version, letter string) string {
	var b strings.Builder
	for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
		b.WriteString(strings.Repeat(letter, 64) + "  gragas_" + version + "_" + system + ".tar.gz\n")
	}
	return b.String()
}

// TestTheChecksumsFileWritesTheLocksGragasRow: init and upgrade, each given the
// file, show its four sums and where they came from, end on a line that names
// the file again, and applied write the row. A file that does not serve ends the
// run with nothing written. Risk: CI fetches a gragas the lock does not hold.
func TestTheChecksumsFileWritesTheLocksGragasRow(t *testing.T) {
	t.Parallel()
	for _, command := range [][]string{{"init", "--kind", "project"}, {"upgrade"}} {
		t.Run(command[0], func(t *testing.T) {
			t.Parallel()
			env := ruleEnv(t)
			shortFolders(t, env)
			env["COLUMNS"] = "80"
			env["GRAGAS_NAMES_FILE"] = ""
			old := parentFiles(t)
			source := upgradeRepo(t, env, map[string]map[string]string{"0.9.0": old, "1.0.0": nextRelease(t, old)})
			// no book beside the pin: a folder that is both says which moves
			dir := projectRepoOf(t, nil, bookPin, "gate")
			if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, env, "init", "-q")
			gittest.SetConfig(t, dir, "gc.auto", "0")
			gittest.SetConfig(t, dir, "maintenance.auto", "false")
			upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
			fetchRelease(t, dir, source, "0.9.0", env)
			if command[0] == "init" {
				if err := os.Remove(filepath.Join(dir, ".gragas", "lock.json")); err != nil {
					t.Fatal(err)
				}
			}
			write(t, dir, "checksums.txt", sumsOf("1.2.3", "a"))
			write(t, dir, "empty.txt", "")
			write(t, dir, "large.txt", sumsOf("1.2.3", "a")+strings.Repeat("#", 64<<10))
			write(t, dir, "other.txt", sumsOf("9.9.9", "a"))
			before := filesBelow(t, dir)
			// init takes a file it cannot read as a fault of the line, as it
			// does the file of --places
			unread := 4
			if command[0] == "init" {
				unread = 2
			}
			for file, code := range map[string]int{"empty.txt": 4, "large.txt": unread, "other.txt": 4, "missing.txt": unread} {
				got := run(t, dir, env, append(command, "--gragas-checksums", file, "--apply")...)
				if got.code != code {
					t.Errorf("%s: exit %d, want %d\n%s%s", file, got.code, code, got.stdout, got.stderr)
				}
				if !maps.Equal(filesBelow(t, dir), before) {
					t.Fatalf("%s: the refused run wrote into the project", file)
				}
			}
			ends(t, "an empty option", run(t, dir, env, append(command, "--gragas-checksums", "")...), 2, "--gragas-checksums is empty")

			args := append(command, "--gragas-checksums", "checksums.txt")
			plan := run(t, dir, env, args...)
			ends(t, "the plan", plan, 6, "linux_amd64 "+strings.Repeat("a", 64), "darwin_arm64", "linux_arm64", "windows_amd64",
				"read from the file named with", "--gragas-checksums checksums.txt")
			goldenShown(t, command[0]+"-checksums-80", sourceLine.ReplaceAllString(scrub(transcript(args, plan), dir), "  <source>"))
			applied := run(t, dir, env, append(args, "--apply")...)
			if applied.code != 0 {
				t.Fatalf("applied: exit %d\n%s%s", applied.code, applied.stdout, applied.stderr)
			}
			lock, err := os.ReadFile(filepath.Join(dir, ".gragas", "lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(lock), `"version":"1.2.3"`) || !strings.Contains(string(lock), strings.Repeat("a", 64)) {
				t.Errorf("the lock holds no row: %s", lock)
			}
		})
	}
}

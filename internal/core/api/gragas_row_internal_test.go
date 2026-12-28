package coreapi

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheGragasRowIsWrittenFromTheNamedFileAlone: what init and upgrade write
// in the lock's gragas row. Risk: a run puts other sums on a release the lock
// holds, or writes a row the run has no sums for.
func TestTheGragasRowIsWrittenFromTheNamedFileAlone(t *testing.T) {
	t.Parallel()
	sum := func(c string) model.GragasSums {
		s := strings.Repeat(c, 64)
		return model.GragasSums{DarwinArm64: s, LinuxAmd64: s, LinuxArm64: s, WindowsAmd64: s}
	}
	text := func(version, c string) string {
		var out strings.Builder
		for _, system := range []string{"darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64"} {
			out.WriteString(strings.Repeat(c, 64) + "  gragas_" + version + "_" + system + ".tar.gz\n")
		}
		return out.String()
	}
	row := func(version, c string) model.LockGragas { return model.LockGragas{Version: version, Sums: sum(c)} }
	for name, c := range map[string]struct {
		stamp, file string
		held, want  model.LockGragas
		says, fails string
	}{
		"a development build":            {stamp: "(devel)", file: text("0.9.0", "a"), says: "names no gragas release"},
		"a development build over a row": {stamp: "v0.0.0", held: row("0.8.0", "a"), want: row("0.8.0", "a"), says: "stays at 0.8.0"},
		"no file":                        {stamp: "v0.9.0", says: checksumsFlag},
		"no file over an older row":      {stamp: "v0.9.0", held: row("0.8.0", "a"), want: row("0.8.0", "a"), says: "stays at 0.8.0"},
		"the release is held already":    {stamp: "v0.9.0", held: row("0.9.0", "a"), want: row("0.9.0", "a"), says: "holds gragas 0.9.0"},
		"a file":                         {stamp: "v0.9.0", file: text("0.9.0", "b"), want: row("0.9.0", "b"), says: "read from the file"},
		"a newer release":                {stamp: "v0.9.0", file: text("0.9.0", "b"), held: row("0.8.0", "a"), want: row("0.9.0", "b")},
		"an older release":               {stamp: "v0.9.0", file: text("0.9.0", "b"), held: row("0.10.0", "a"), want: row("0.9.0", "b"), says: "goes down from 0.10.0"},
		"other sums":                     {stamp: "v0.9.0", file: text("0.9.0", "b"), held: row("0.9.0", "a"), fails: "other sums"},
		"the file of another release":    {stamp: "v0.9.0", file: text("0.8.0", "b"), fails: "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var data []byte
			if c.file != "" {
				data = []byte(c.file)
			}
			got, lines, err := gragasRow(c.stamp, data, c.held)
			if c.fails != "" {
				if err == nil || !strings.Contains(err.Error(), c.fails) {
					t.Errorf("got %v, want an error that says %q", err, c.fails)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got the row %+v, want %+v", got, c.want)
			}
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, c.says) }) {
				t.Errorf("the plan says %q, want %q in a line of it", lines, c.says)
			}
		})
	}
}

// TestTheWorkflowComesWithTheFirstRowOfAProjectAtItsRoot: upgrade gives the CI
// workflow for a project at its repository's root whose lock held no gragas
// row, and for no other. Risk: a workflow that reads the lock at the root is
// given to a project whose lock is in a folder below it.
func TestTheWorkflowComesWithTheFirstRowOfAProjectAtItsRoot(t *testing.T) {
	t.Parallel()
	words, err := os.ReadFile("../../host/assets/" + CIWordsFile)
	if err != nil {
		t.Fatal(err)
	}
	w := porttest.NewWorld(t)
	w.SeedAssets(map[string]string{CIWordsFile: string(words)})
	for name, c := range map[string]struct {
		folder, held string
		given        bool
	}{
		"at the root":              {given: true},
		"at the root, said as .":   {folder: ".", given: true},
		"in a folder below it":     {folder: "web"},
		"a lock that held a row":   {held: "1.2.3"},
		"below, and it held a row": {folder: "web", held: "1.2.3"},
	} {
		got := firstWorkflow(w.Ports(), project.Loaded{Folder: c.folder}, c.held)
		if strings.Contains(got, "run: gragas check --ci") != c.given || !c.given && got != "" {
			t.Errorf("%s: %q, want the workflow: %v", name, got, c.given)
		}
	}
}

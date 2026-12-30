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

// TestTheCIComesWithTheFirstRowOfALock: upgrade says what init says of the CI of
// a project whose lock held no gragas row, and nothing for any other. The whole
// workflow is for a project at its repository's root alone, and a project below it
// is still told of the step that spoils its line. Risk: a workflow that reads the
// lock at the root is given to a project whose lock is in a folder below it.
func TestTheCIComesWithTheFirstRowOfALock(t *testing.T) {
	t.Parallel()
	words, err := os.ReadFile("../../host/assets/" + CIWordsFile)
	if err != nil {
		t.Fatal(err)
	}
	const other = ".github/workflows/test.yml"
	job := func(steps string) map[string]string {
		return map[string]string{other: "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n" + steps, "web/go.mod": "module web\n"}
	}
	plain := job("      - run: make\n")
	spoiled := job("      - run: echo x >> \"$GITHUB_PATH\"\n      - run: gragas check --ci\n        working-directory: web\n")
	for name, c := range map[string]struct {
		files        map[string]string
		folder, held string
		whole, lines bool
		spoiled      string
	}{
		"at the root":              {files: plain, whole: true, lines: true},
		"at the root, said as .":   {files: plain, folder: ".", whole: true, lines: true},
		"in a folder below it":     {files: plain, folder: "web", lines: true},
		"below it, a spoiled step": {files: spoiled, folder: "web", spoiled: "in " + other + ", change step 1 of the job a"},
		"a lock that held a row":   {files: plain, held: "1.2.3"},
		"below, and it held a row": {files: spoiled, folder: "web", held: "1.2.3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedAssets(map[string]string{CIWordsFile: string(words)})
			r := upgradeRead{p: w.Ports(), l: project.Loaded{Root: w.Seed("repo", c.files), Folder: c.folder}, lock: &model.LockRecord{Gragas: model.LockGragas{Version: c.held}}, say: func(s string) string { return s }}
			r.ask.Tiers.table.Wired = map[string][]string{string(model.WiringCI): {workflowsFolder + "/*.yml"}}
			move, got, err := upgradeWrite{r: r}.gragasMoves("9.0.0", pinnedRelease{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if move == nil || *move != (project.GragasMove{From: c.held, To: "9.0.0"}) {
				t.Errorf("the row moves as %+v, want from %q to 9.0.0", move, c.held)
			}
			whole := len(got.Files) == 1 && got.Files[0].File == ownWorkflow && strings.Contains(got.Files[0].Text, "run: gragas check --ci")
			if whole != c.whole || !c.whole && len(got.Files) > 0 {
				t.Errorf("the files %+v, want the workflow: %v", got.Files, c.whole)
			}
			if (len(got.Lines) > 0) != c.lines {
				t.Errorf("the lines %+v, want some: %v", got.Lines, c.lines)
			}
			if !strings.HasPrefix(got.Spoiled, c.spoiled) || (got.Spoiled == "") != (c.spoiled == "") {
				t.Errorf("the step to change = %q, want %q", got.Spoiled, c.spoiled)
			}
		})
	}
}

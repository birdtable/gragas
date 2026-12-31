package internal

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/repo/archivetest"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// printedWorkflow is the whole GitHub workflow init prints.
func printedWorkflow(t *testing.T) string {
	t.Helper()
	var words struct {
		Workflow []string `json:"workflow"`
	}
	ciDocInto(t, read(t, "internal/host/assets/audit/ci_words.json"), &words)
	if len(words.Workflow) == 0 {
		t.Fatal("ci_words.json holds no workflow")
	}
	return strings.Join(words.Workflow, "\n") + "\n"
}

// TestTheHandbooksWorkflowIsThePrintedOne holds the workflow of docs/checks.md
// to the text init prints, word for word. Risk: a person copies an older form
// from the page than the one gragas prints. Planted failure: a line of either
// changed alone.
func TestTheHandbooksWorkflowIsThePrintedOne(t *testing.T) {
	t.Parallel()
	_, section, found := strings.Cut(read(t, "docs/checks.md"), "\n## Plugins on CI and on a new machine\n")
	if !found {
		t.Fatal("docs/checks.md has no section on plugins on CI")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	blocks := strings.Split(section, "```yaml\n")
	if len(blocks) != 2 {
		t.Fatalf("the section holds %d yaml blocks, want the workflow alone", len(blocks)-1)
	}
	got, _, _ := strings.Cut(blocks[1], "```\n")
	if want := printedWorkflow(t); got != want {
		t.Errorf("docs/checks.md shows:\n%s\nwant the workflow init prints:\n%s", got, want)
	}
}

// TestThePrintedJobHoldsItsOwnRights: the printed workflow's job reads and no
// more by its own permissions, beside the workflow's, and starts on push and
// pull_request alone. Risk: a person puts the job in a workflow of theirs, and
// the project's plugins run with that file's rights. Planted failure: the job
// without its permissions.
func TestThePrintedJobHoldsItsOwnRights(t *testing.T) {
	t.Parallel()
	var w struct {
		On          []string          `json:"on"`
		Permissions map[string]string `json:"permissions"`
		Jobs        map[string]struct {
			Permissions map[string]string `json:"permissions"`
		} `json:"jobs"`
	}
	ciDocInto(t, printedWorkflow(t), &w)
	read := map[string]string{"contents": "read"}
	if len(w.Jobs) != 1 || !maps.Equal(w.Jobs["gragas"].Permissions, read) || !maps.Equal(w.Permissions, read) {
		t.Errorf("the workflow's rights are %v and its jobs are %+v, want the job gragas alone, and contents: read on both", w.Permissions, w.Jobs)
	}
	if !slices.Equal(w.On, []string{"push", "pull_request"}) {
		t.Errorf("the workflow starts on %v", w.On)
	}
}

// installStep is the script of the printed workflow's step that downloads gragas.
func installStep(t *testing.T) string {
	t.Helper()
	var w struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string `json:"run"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	ciDocInto(t, printedWorkflow(t), &w)
	var out []string
	for _, s := range w.Jobs["gragas"].Steps {
		if strings.Contains(s.Run, "curl") {
			out = append(out, s.Run)
		}
	}
	if len(out) != 1 {
		t.Fatalf("%d steps of the printed workflow download, want one", len(out))
	}
	return out[0]
}

// TestThePrintedInstallStepUnpacksTheLocksReleaseAlone runs the install step
// init prints over a stand-in curl and uname. The archive with the lock's sum
// is unpacked and put on the job's PATH. Every other case ends the step with an
// error that says why, with nothing unpacked and nothing on PATH.
// Risk: CI runs a gragas that the lock does not name. Planted failure: the sum
// compared with nothing, or a value of the lock taken in any form.
func TestThePrintedInstallStepUnpacksTheLocksReleaseAlone(t *testing.T) {
	t.Parallel()
	script, standins := installStep(t), read(t, "internal/testdata/install-standins.sh")
	const linux, address = "Linux x86_64", "https://github.com/birdtable/gragas/releases/download/v1.2.3/gragas_1.2.3_linux_amd64.tar.gz\n"
	archive := archivetest.TarGz(t, archivetest.Entry{Name: "gragas_1.2.3_linux_amd64/gragas", Mode: int64(fs.FileMode(0o755)), Body: []byte("the program\n")})
	sum := digest.Hex(archive)
	lock := func(version, sum string) string {
		return `{"gragas":{"version":` + strconv.Quote(version) + `,"sums":{"linux_amd64":"` + sum + `"}}}`
	}
	for name, c := range map[string]struct {
		lock, runner string
		noNetwork    string
		noJQ         bool
		asked        string // the address the step downloads
		refused      string // what the error says; empty: gragas is installed
	}{
		"the lock's sum":            {lock: lock("1.2.3", sum), runner: linux, asked: address},
		"another sum":               {lock: lock("1.2.3", strings.Repeat("0", 64)), runner: linux, asked: address, refused: "another sum than .gragas/lock.json holds"},
		"a failed download":         {lock: lock("1.2.3", sum), runner: linux, noNetwork: "1", asked: address, refused: "gragas 1.2.3 could not be downloaded"},
		"a lock with no row":        {lock: `{"release":"1.0.0"}`, runner: linux, refused: "names no gragas release"},
		"no lock":                   {runner: linux, refused: "names no gragas release"},
		"a version that is a path":  {lock: lock("1.2.3/../9", sum), runner: linux, refused: "names no gragas release"},
		"a version and a line more": {lock: lock("1.2.3\n", sum), runner: linux, refused: "names no gragas release"},
		"a sum cut short":           {lock: lock("1.2.3", sum[:63]), runner: linux, refused: "holds no sum of gragas for linux_amd64"},
		"no sum for this runner":    {lock: lock("1.2.3", sum), runner: "Darwin arm64", refused: "holds no sum of gragas for darwin_arm64"},
		"another kind of runner":    {lock: lock("1.2.3", sum), runner: "MINGW64_NT x86_64", refused: "no release for this kind of runner"},
		"no jq":                     {lock: lock("1.2.3", sum), runner: linux, noJQ: true, refused: "has no jq"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, stubs, temp := testenv.TempDir(t), testenv.TempDir(t), testenv.TempDir(t)
			repotest.AppendTo(t, stubs, "archive", string(archive))
			if c.lock != "" {
				repotest.AppendTo(t, dir, ".gragas/lock.json", c.lock)
			}
			path := repotest.InheritedPath(configtest.Inherited())
			if c.noJQ {
				path = stubs
			}
			onPath := filepath.Join(temp, "github-path")
			// The stand-ins are functions said before the script. Both are given on
			// stdin, so no argument of the command is a variable.
			cmd := exec.CommandContext(t.Context(), "bash", "-s")
			cmd.Dir, cmd.Stdin = dir, strings.NewReader(standins+script)
			cmd.Env = append(configtest.Inherited(), "PATH="+path, "STUBS="+stubs, "RUNNER="+c.runner, "NO_NETWORK="+c.noNetwork,
				"RUNNER_TEMP="+filepath.ToSlash(temp), "GITHUB_PATH="+onPath)
			out, err := cmd.CombinedOutput()
			if (err == nil) != (c.refused == "") || !strings.Contains(string(out), c.refused) ||
				c.refused != "" && !strings.Contains(string(out), "::error::") {
				t.Errorf("%v\n%s\nwant it to say %q", err, out, c.refused)
			}
			if asked, _ := os.ReadFile(filepath.Join(stubs, "asked")); string(asked) != c.asked {
				t.Errorf("the step asked for %q, want %q", asked, c.asked)
			}
			program, _ := os.ReadFile(filepath.Join(temp, "gragas-bin", "gragas"))
			added, _ := os.ReadFile(onPath)
			_, unpacked := os.Stat(filepath.Join(temp, "gragas-release"))
			if c.refused == "" {
				if string(program) != "the program\n" || string(added) != filepath.ToSlash(temp)+"/gragas-bin\n" {
					t.Errorf("the program is %q and PATH gains %q", program, added)
				}
			} else if !errors.Is(unpacked, fs.ErrNotExist) || len(program)+len(added) != 0 {
				t.Errorf("a refused step unpacked: %v, program %q, PATH gains %q", unpacked, program, added)
			}
		})
	}
}

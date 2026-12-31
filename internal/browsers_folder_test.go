package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// TestANewBrowsersPinInstallsBesideTheOldFolder runs task tools' own browser lines in a folder that holds an
// older pin's browsers: they install into the pinned version's folder, end green, keep the old one and name
// it. Only the download is a stand-in, which writes where the line's PLAYWRIGHT_BROWSERS_PATH says. Plant:
// the folder with no version in its name, where the install is skipped and the check is red.
func TestANewBrowsersPinInstallsBesideTheOldFolder(t *testing.T) {
	t.Parallel()
	version := strings.TrimPrefix(browsersPathValue, "{{.ROOT_DIR}}/.tools/playwright-")
	folder := ".tools/playwright-" + version
	var lines []string
	quoted := regexp.MustCompile(`(?m)^      - cmd: "(\{\{\.GATE\}\} browsers (?:--platform [^"\\]*--unmeasured-ok|--stale)(?:[^"\\]|\\.)*)"$`)
	for _, m := range quoted.FindAllStringSubmatch(read(t, "Taskfile.yml"), -1) {
		line := strings.ReplaceAll(m[1], `\"`, `"`)
		line = strings.ReplaceAll(line, "{{OS}}/{{ARCH}}", "planted/one")
		lines = append(lines, strings.ReplaceAll(line, "{{.GATE}}", "gate"))
	}
	if len(lines) != 3 {
		t.Fatalf("read %d browser lines from the Taskfile, want the install, the check and the stale folders", len(lines))
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	binary := gateBinary(t, abs)
	try := func(lines []string) (string, bool) {
		dir := testenv.TempDir(t)
		write := func(rel, text string) {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// The pin of the tree the stand-in installs, measured by the gate over the same files.
		yaml := "browsers:\n  playwright: " + version + "\n  platforms:\n"
		write("tools.yaml", yaml)
		write(folder+"/x/browser", "one\n")
		write(folder+"/x/DEPENDENCIES_VALIDATED", "")
		measure := exec.CommandContext(t.Context(), binary, "browsers", "--platform", "planted/one", "--print")
		measure.Dir = dir
		sum, err := measure.Output()
		if err != nil {
			t.Fatal(err)
		}
		write("tools.yaml", yaml+"    planted/one: {tree: "+strings.TrimSpace(string(sum))+"}\n")
		if err := os.Rename(filepath.Join(dir, filepath.FromSlash(folder)), filepath.Join(dir, "measured")); err != nil {
			t.Fatal(err)
		}
		write(".tools/playwright/old/browser", "old\n")
		taskfile := "version: '3'\ntasks:\n  place:\n    cmds:\n"
		stand := `gate() { if [ "$1" = pnpm ]; then for a in "$@"; do case "$a" in PLAYWRIGHT_BROWSERS_PATH=*) d="${a#*=}";; esac; done; ` +
			`mkdir -p "$d/x" && echo one > "$d/x/browser"; else "` + binary + `" "$@"; fi; }`
		for _, line := range lines {
			taskfile += "      - cmd: |\n          " + stand + "\n          " + line + "\n"
		}
		write("Taskfile.yml", taskfile)
		out, ok := repotest.RunTaskFrom(t, root, configtest.Inherited(), filepath.Join(dir, "Taskfile.yml"), "place")
		if _, err := os.Stat(filepath.Join(dir, ".tools", "playwright", "old", "browser")); err != nil {
			t.Errorf("the old pin's folder was touched: %v", err)
		}
		return out, ok
	}
	out, ok := try(lines)
	// Its place in out is not held: stdout and stderr reach it by two pipes, in either order.
	if !ok || !strings.Contains(out, "safe to remove: .tools/playwright") {
		t.Errorf("with an old folder and a new pin = %v, want green and the old folder named:\n%s", ok, out)
	}
	planted := make([]string, len(lines))
	for i, line := range lines {
		planted[i] = strings.ReplaceAll(line, folder, ".tools/playwright")
	}
	if out, ok := try(planted); ok {
		t.Errorf("a folder with no version in its name: judged sound:\n%s", out)
	}
}

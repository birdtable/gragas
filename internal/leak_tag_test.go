package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestThePushHookRefusesPrivateTextInATagMessage pushes annotated tags through hooks/pre-push in a repository of
// the test's own, whose pre-push task is the leak member's hatch leak and nothing else. A tag whose message holds a
// word of the names list is refused, and a tag with a clean message passes. No hook is armed: the script is run by name.
func TestThePushHookRefusesPrivateTextInATagMessage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustGit(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	for _, name := range []string{"hooks/pre-commit", "hooks/pre-push", "go.mod", "go.sum", "tools/go.mod", "tools/go.sum", "tools/gitleaks.mod", "tools/gitleaks.sum", ".gitleaks.toml"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteProgram(t, p, []byte(read(t, name)))
	}
	// The leak member's command as the Taskfile has it, so a change to it is a change here.
	const leak = "{{.TOOLS}}/hatch{{exeExt}} leak --names-list-env GRAGAS_NAMES_FILE"
	if !strings.Contains(taskSection(t, "leak"), leak) {
		t.Fatalf("the leak task no longer runs %q", leak)
	}
	taskfile := "version: '3'\n\ntasks:\n  tools-pnpm:\n    cmds:\n      - 'true'\n  pre-push:\n    cmds:\n      - '" +
		strings.Replace(leak, "{{.TOOLS}}", "{{.ROOT_DIR}}/.tools/bin", 1) + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "Taskfile.yml"), []byte(taskfile), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "update-index", "--chmod=+x", "hooks/pre-commit", "hooks/pre-push")
	mustGit(t, dir, "commit", "-q", "-m", "base")
	mustGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	placeHatch(t, dir)
	body, err := os.ReadFile(pinnedTask(t))
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteProgram(t, filepath.Join(dir, ".tools", "bin", filepath.Base(pinnedTask(t))), body)
	names := filepath.Join(t.TempDir(), "names.txt")
	if err := os.WriteFile(names, []byte("zzdummyword\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	push := func(tag, message string) (string, error) {
		mustGit(t, dir, "tag", "-a", "-m", message, tag)
		sha := strings.TrimSpace(mustGit(t, dir, "rev-parse", tag))
		cmd := exec.CommandContext(t.Context(), "sh", "hooks/pre-push", "origin", "none")
		cmd.Dir = dir
		cmd.Env = append(configtest.Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
			"GOPROXY="+moduleProxy(t), "GRAGAS_NAMES_FILE="+names, "HATCH_HOOK_REFS=", "HATCH_ALLOW_HOOKS=", "HATCH_ALLOW_LEAK_RULES=")
		cmd.Stdin = strings.NewReader("refs/tags/" + tag + " " + sha + " refs/tags/" + tag + " " + strings.Repeat("0", 40) + "\n")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := push("v0.0.0-clean", "a clean message"); err != nil {
		t.Fatalf("a tag with a clean message is refused: %v\n%s", err, out)
	}
	// The word of the names file made above, which stands for private text and names nothing.
	if out, err := push("v0.0.0-plant", "about zzdummyword"); err == nil || !strings.Contains(out, "names refused") {
		t.Errorf("a tag whose message holds a listed word: %v\n%s\nwant names refused", err, out)
	}
}

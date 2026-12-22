package internal

import (
	"os/exec"
	"strings"
	"testing"
)

// TestAFilesChownIsRefusedEverywhere: a file's owner differs by system, so a
// call of (*os.File).Chown is refused by the pinned forbidigo in an ordinary
// package and in the host's own, naming the platform library, as the same call
// of os.Chown is. The control is the green file in the same module, which
// opens a file and closes it, so the lint is running and reading the row.
func TestAFilesChownIsRefusedEverywhere(t *testing.T) {
	t.Parallel()
	tb := table(t)
	const green = "package plant\n\nimport \"os\"\n\n// Close opens a file and closes it.\nfunc Close(name string) error {\n\tf, err := os.Open(name)\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn f.Close()\n}\n"
	const planted = "package plant\n\nimport \"os\"\n\n// Own gives a file away by its handle.\nfunc Own(name string) error {\n\tf, err := os.Open(name)\n\tif err != nil {\n\t\treturn err\n\t}\n\tdefer f.Close()\n\treturn f.Chown(0, 0)\n}\n"
	bin := pinnedLint(t)
	forbidigo := func() *exec.Cmd {
		return exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners", "--enable-only=forbidigo", "./...")
	}
	base := func() map[string]string {
		return map[string]string{
			".golangci.yml":          lintConfig(t),
			"go.mod":                 "module " + tb.Module + "\n\ngo 1.23.0\n",
			"internal/core/ok/ok.go": strings.Replace(green, "package plant", "package ok", 1),
		}
	}
	if out, ok := lint(t, bin, writeModule(t, base()), forbidigo()); !ok {
		t.Fatalf("a file opened and closed is refused:\n%s", out)
	}
	for _, dir := range []string{"internal/core/plant", "internal/host/plant"} {
		files := base()
		files[dir+"/plant.go"] = planted
		out, ok := lint(t, bin, writeModule(t, files), forbidigo())
		if ok || !strings.Contains(out, dir+"/plant.go") || !strings.Contains(out, "a handle's Chown") {
			t.Errorf("a Chown of a file in %s gave ok=%v, want it refused and naming a handle's Chown:\n%s", dir, ok, out)
		}
	}
}

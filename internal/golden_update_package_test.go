package internal

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/ordered"
)

// goldenUpdateInputScript is the script of the step of golden-update.yml that refuses an input
// that is not a branch, a package and a pattern.
func goldenUpdateInputScript(t *testing.T, text string) string {
	t.Helper()
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	var w goldenUpdateWorkflow
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &w); err != nil {
		t.Fatal(err)
	}
	for _, job := range w.Jobs {
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Name, "inputs are") {
				return s.Run
			}
		}
	}
	t.Fatalf("%s has no step that refuses an input", goldenUpdateFile)
	return ""
}

// goldenUpdateTakes runs the input step's script with pkg as the package input and answers whether it ends well.
func goldenUpdateTakes(t *testing.T, script, pkg string) bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(configtest.Inherited(), "BRANCH=main", "PKG="+pkg, "PATTERN=TestX")
	out, err := cmd.CombinedOutput()
	if err != nil && !strings.Contains(string(out), "so nothing runs") {
		t.Fatalf("the input step with package %q failed for another reason: %v\n%s", pkg, err, out)
	}
	return err == nil
}

// TestTheGoldenUpdatePackageInputTakesAllPackagesAndNoOtherDotDot: the package input is a ./ path
// of this module, and exactly ./..., Go's pattern for every package, is taken; every other
// input holding .. is refused, as a path outside the module would be. Risk: ./... refused, so each
// dispatch updates one package alone, or a .. let through, so a dispatch reaches a folder outside
// the module. Planted: the ./... arm taken out is refused, and a ..-taking arm is judged to take
// ./a/../b.
func TestTheGoldenUpdatePackageInputTakesAllPackagesAndNoOtherDotDot(t *testing.T) {
	text := read(t, goldenUpdateFile)
	script := goldenUpdateInputScript(t, text)
	for _, pkg := range []string{"./...", "./internal/journeys", "./cmd/gragas-dev"} {
		if !goldenUpdateTakes(t, script, pkg) {
			t.Errorf("the package %q is refused, want it taken", pkg)
		}
	}
	for _, pkg := range []string{"..", "./../x", "./a/../b", "./...x", "./.../x", "../...", "./....", "x", ".../", "./a b"} {
		if goldenUpdateTakes(t, script, pkg) {
			t.Errorf("the package %q is taken, want it refused", pkg)
		}
	}
	cut := strings.Replace(script, "            ./...) ;;\n", "", 1)
	if cut == script {
		cut = strings.Replace(script, "./...) ;;\n", "", 1)
	}
	if cut == script {
		t.Fatal("plant: the input step has no ./... arm to take out")
	}
	if goldenUpdateTakes(t, cut, "./...") {
		t.Error("plant: with the ./... arm taken out, ./... is still taken: the test reads nothing")
	}
	wide := strings.Replace(script, "./...) ;;", "./*..*) ;;", 1)
	if goldenUpdateTakes(t, wide, "./a/../b") == false {
		t.Error("plant: an arm that takes every ./ path with .. in it still refuses ./a/../b: the test reads nothing")
	}
}

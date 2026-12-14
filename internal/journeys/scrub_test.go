package journeys

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// A run id is go-run's sixteen hex digits, or a prefix of eight or more.
	runIDJSON = regexp.MustCompile(`"run": "[0-9a-f]{8,16}"`)
	runIDText = regexp.MustCompile(`\(run [0-9a-f]{8,16}\)`)
	target    = regexp.MustCompile(`\b(?:darwin|linux|windows|freebsd)/[a-z0-9]+\b`)
)

// scrub puts back as words what depends on the clock or the machine and
// nothing else: the Go release, the target, a run id and the test's folder.
// Every other byte of a golden is kept.
func scrub(s, dir string) string {
	if dir != "" {
		s = strings.ReplaceAll(s, dir, "<repo>")
	}
	s = goVersion.ReplaceAllString(s, "go<version>")
	s = target.ReplaceAllString(s, "<target>")
	s = runIDJSON.ReplaceAllString(s, `"run": "<run>"`)
	return runIDText.ReplaceAllString(s, "(run <run>)")
}

// TestScrubChangesOnlyWhatMovesWithTheMachine: the helper's cases, a planted
// one that must change and the near misses that must not.
func TestScrubChangesOnlyWhatMovesWithTheMachine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, dir, want string }{
		{"a go release", "go  go1.27.3\nand go1.27 too", "", "go  go<version>\nand go<version> too"},
		{"a target", "target    linux/amd64\nand darwin/arm64", "", "target    <target>\nand <target>"},
		{"an os alone stays", "the linux box and darwin/", "", "the linux box and darwin/"},
		{"a json run id", `"run": "fed6b301",`, "", `"run": "<run>",`},
		{"a text run id", "failed  no (run 3d2e0a7b)", "", "failed  no (run <run>)"},
		{"go-run's json run id", `"run": "c9b5f6599e523b20",`, "", `"run": "<run>",`},
		{"go-run's text run id", "failed  no (run c9b5f6599e523b20)", "", "failed  no (run <run>)"},
		{"a longer hex stays", "(run c9b5f6599e523b2011)", "", "(run c9b5f6599e523b2011)"},
		{"the folder", "in /work/x1/rulebook", "/work/x1", "in <repo>/rulebook"},
		{"a short id stays", "(run abc)", "", "(run abc)"},
		{"a count stays", "1,003 entries in 154 files", "", "1,003 entries in 154 files"},
		{"a run word stays", "the run id is 3d2e0a7b", "", "the run id is 3d2e0a7b"},
		{"no folder named", "in /work/x1", "", "in /work/x1"},
	} {
		if got := scrub(tc.in, tc.dir); got != tc.want {
			t.Errorf("%s: scrub(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestNoGateRewritesAGolden: -update is the builder's act, so nothing the gates
// run passes it (tests.generated.5). A planted line must be seen.
func TestNoGateRewritesAGolden(t *testing.T) {
	t.Parallel()
	root := moduleRoot()
	files := []string{"Taskfile.yml", "hooks/pre-commit", "hooks/pre-push"}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		if passesUpdate(string(data)) {
			t.Errorf("%s passes -update", f)
		}
	}
	if !passesUpdate("\tgo test ./... -update\n") {
		t.Error("the guard does not see a planted -update")
	}
	if passesUpdate("go test ./...\n--no-update-notifier\n") {
		t.Error("the guard sees -update in an unrelated word")
	}
}

var updateFlag = regexp.MustCompile(`(^|\s)-{1,2}update(\s|=|$)`)

func passesUpdate(s string) bool {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.Contains(line, "go test") && updateFlag.MatchString(line) {
			return true
		}
	}
	return false
}

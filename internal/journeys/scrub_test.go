package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	// a checkout where somebody ran task explorer-copy embeds that copy;
	// explorer_word_test.go holds which word a build says
	s = strings.ReplaceAll(s, `"explorer": "marked"`, `"explorer": "placeholder"`)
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
		{"a built explorer", `"explorer": "marked"`, "", `"explorer": "placeholder"`},
		{"the word marked alone stays", `"release": "marked"`, "", `"release": "marked"`},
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

// releasePath is a path under the test's folder as a system that joins with
// backslashes shows it; the goldens hold every path with slashes.
var releasePath = regexp.MustCompile(`<repo>(?:\\[\w.-]+)+`)

// quotedWord is a word in single quotes, as a POSIX line writes a path that
// holds a backslash or a tilde.
var quotedWord = regexp.MustCompile(`'[^'\s]*'`)

// shownPaths is s with the test's folder, under each of its names dirs and
// with either slash, put back as <repo> and the path below it slashed. A word
// quoted only because the folder's name is a Windows one loses its quotes, so
// a golden reads the same on every system.
func shownPaths(s string, dirs ...string) string {
	var names []string
	for _, d := range dirs {
		names = append(names, d, strings.ReplaceAll(d, `\`, "/"))
	}
	// The longest first: one name of a folder can end another.
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	s = quotedWord.ReplaceAllStringFunc(s, func(q string) string {
		w := q[1 : len(q)-1]
		if strings.ContainsAny(w, `\~`) && slices.ContainsFunc(names, func(n string) bool { return strings.Contains(w, n) }) {
			return w
		}
		return q
	})
	for _, n := range names {
		s = strings.ReplaceAll(s, n, "<repo>")
	}
	return releasePath.ReplaceAllStringFunc(s, func(p string) string { return strings.ReplaceAll(p, `\`, "/") })
}

// TestAWindowsFolderIsShownAsOneWord: the folder of a Windows run is masked
// under its short and its long name, with either slash, quoted for a POSIX
// shell or not. The forms are testdata, so every system holds them.
// Risk: a golden that only a Windows run can see go red.
func TestAWindowsFolderIsShownAsOneWord(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "shown-windows.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Short, Long string
		Cases       []struct{ Name, In, Want string }
	}
	if err := json.Unmarshal(data, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("read the forms: %d cases, %v", len(table.Cases), err)
	}
	for _, tc := range table.Cases {
		if got := shownPaths(tc.In, table.Short, table.Long); got != tc.Want {
			t.Errorf("%s: shownPaths(%q) = %q, want %q", tc.Name, tc.In, got, tc.Want)
		}
	}
	// A folder whose path needs no quoting is left as the product wrote it.
	if got := shownPaths("'/work/x1/a'", "/work/x1"); got != "'<repo>/a'" {
		t.Errorf("a quoted POSIX path is shown as %q", got)
	}
}

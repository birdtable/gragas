package audit_test

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// firstLine is the first line that testdata/hook-first-lines.txt states for
// name, where a line is a name, a space and the first line.
func firstLine(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "hook-first-lines.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if first, ok := strings.CutPrefix(line, name+" "); ok {
			return first
		}
	}
	t.Fatalf("testdata/hook-first-lines.txt states no %s", name)
	return ""
}

// asHook follows hooks/pre-push holding text, as the gates are read from a tree.
func asHook(text string) audit.Followed {
	read := func(name string) (string, error) {
		if name == "hooks/pre-push" {
			return text, nil
		}
		return "", fs.ErrNotExist
	}
	gates, lost := audit.GateTexts([]string{"hooks/pre-push"}, read, interpreters())
	followed := audit.Follow(audit.FollowInput{Gates: gates, Read: read, Interpreters: interpreters()})
	followed.Lost = append(followed.Lost, lost...)
	return followed
}

// TestTheFirstLinesThatHooksHaveAreReadForTheirShell: a hook, and a script
// started by its path, is followed where its first line names a shell by the
// place of the program or through env, stops at the first failing command with
// -e, and is named as not a shell script where it names another language. Risk:
// every such hook is read as not a shell script, and nothing it runs is judged.
func TestTheFirstLinesThatHooksHaveAreReadForTheirShell(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		steps []string // of the hook itself and of the script alike
		shell bool
	}{
		"sh":       {[]string{"~a", "b"}, true},
		"sh-e":     {[]string{"a", "b"}, true},
		"bash":     {[]string{"~a", "b"}, true},
		"node":     {nil, false},
		"fish":     {nil, false},
		"env-fish": {nil, false},
		"windows":  {nil, false},
		"csh":      {nil, false},
	} {
		text := firstLine(t, name) + "\na\nb\n"
		for way, got := range map[string]struct {
			followed audit.Followed
			file     string
		}{
			"the hook":        {asHook(text), "hooks/pre-push"},
			"started by path": {followed("./tools/gate", map[string]string{"tools/gate": text}, nil), "tools/gate"},
		} {
			var want []string
			if !c.shell {
				want = []string{got.file + " is not a shell script"}
			}
			if steps := said(got.followed); !slices.Equal(steps, c.steps) || !slices.Equal(lost(got.followed), want) {
				t.Errorf("%s, %s: steps %q, not followed %q; want %q and %q", name, way, steps, lost(got.followed), c.steps, want)
			}
		}
	}
}

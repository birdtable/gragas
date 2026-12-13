package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/digest"
)

// publicTextPinProblems holds gate/public-text to the birdtable/ci commit .github/workflows/public-text.yml
// calls: the pin names that commit, and each byte copy of ci's public-text/ files is the file the pin
// holds the digest of. workflow is the text of public-text.yml, pin the text of gate/public-text/pin and
// copies the copies by file name. A ci bump that leaves a copy stale, a hand edit of a copy and a pin that
// names another commit are each red, naming the file.
func publicTextPinProblems(workflow, pin string, copies map[string][]byte) []string {
	var bad []string
	called := regexp.MustCompile(`uses: birdtable/ci/\.github/workflows/public-text\.yml@([0-9a-f]{40})\b`).FindStringSubmatch(workflow)
	if called == nil {
		return []string{"public-text.yml calls no birdtable/ci public-text.yml at a full commit"}
	}
	have := map[string]string{}
	for line := range strings.SplitSeq(pin, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && !strings.HasPrefix(line, "#") {
			have[f[0]] = f[1]
		}
	}
	if have["sha"] != called[1] {
		bad = append(bad, "gate/public-text/pin names a ci commit other than the one public-text.yml calls: run task public-text-patterns")
	}
	for _, name := range []string{"patterns.json", "check.mjs"} {
		b, ok := copies[name]
		switch {
		case !ok:
			bad = append(bad, "gate/public-text/"+name+" is missing: run task public-text-patterns")
		case have[name] != digest.Prefixed(b):
			bad = append(bad, "gate/public-text/"+name+" is not the copy the pin holds the digest of: run task public-text-patterns, and edit no copy by hand")
		}
	}
	return bad
}

// TestPublicTextCopiesHoldToThePin holds the tree's copies to the pin and the pin to the workflow, and plants a
// stale pin, an edited copy and a missing copy, each red.
func TestPublicTextCopiesHoldToThePin(t *testing.T) {
	t.Parallel()
	workflow, pin := read(t, ".github/workflows/public-text.yml"), read(t, "gate/public-text/pin")
	copies := map[string][]byte{}
	for _, name := range []string{"patterns.json", "check.mjs"} {
		b, err := os.ReadFile(root + "/gate/public-text/" + name)
		if err != nil {
			t.Fatal(err)
		}
		copies[name] = b
	}
	for _, p := range publicTextPinProblems(workflow, pin, copies) {
		t.Error(p)
	}
	edited := map[string][]byte{"patterns.json": append([]byte("x"), copies["patterns.json"]...), "check.mjs": copies["check.mjs"]}
	for name, plant := range map[string][3]any{
		"a pin of another commit": {workflow, strings.Replace(pin, "sha 2902", "sha 3902", 1), copies},
		"an edited copy":          {workflow, pin, edited},
		"a missing copy":          {workflow, pin, map[string][]byte{"check.mjs": copies["check.mjs"]}},
		"a bumped workflow":       {strings.Replace(workflow, "@29024427", "@39024427", 1), pin, copies},
	} {
		if len(publicTextPinProblems(plant[0].(string), plant[1].(string), plant[2].(map[string][]byte))) == 0 {
			t.Errorf("%s is not red", name)
		}
	}
}

// TestThePublicTextRefreshLeavesTheCopiesWhenAFetchFails runs gate/public-text-refresh.sh over a throwaway root
// with a gh that is a script of the test's: one that fails after writing part of a file, one that fails for
// check.mjs alone, and one that answers. A failed fetch leaves each copy and the pin as they were, leaves no
// temp file, and is red; a good one replaces both copies and writes a pin the pin test accepts.
func TestThePublicTextRefreshLeavesTheCopiesWhenAFetchFails(t *testing.T) {
	t.Parallel()
	script, err := filepath.Abs(filepath.Join(root, "gate", "public-text-refresh.sh"))
	if err != nil {
		t.Fatal(err)
	}
	workflow := "uses: birdtable/ci/.github/workflows/public-text.yml@" + strings.Repeat("ab", 20) + "\n"
	cases := []struct {
		name, gh string
		green    bool
	}{
		{"a fetch that dies half way", "printf 'half'\nexit 1\n", false},
		{"a fetch of check.mjs that fails", "case \"$2\" in *check.mjs*) exit 1;; esac\nprintf 'new patterns'\n", false},
		{"an empty answer", "exit 0\n", false},
		{"both fetches good", "case \"$2\" in *check.mjs*) printf 'new reader';; *) printf 'new patterns';; esac\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			put := func(rel, body string) {
				p := filepath.Join(dir, rel)
				if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			put(".github/workflows/public-text.yml", workflow)
			put("gate/public-text/patterns.json", "old patterns")
			put("gate/public-text/check.mjs", "old reader")
			put("gate/public-text/pin", "old pin")
			put("bin/gh", c.gh) // no shebang: the shell runs a script without one itself
			if err := os.Chmod(filepath.Join(dir, "bin", "gh"), 0o700); err != nil {
				t.Fatal(err)
			}
			sh, err := exec.LookPath("sh")
			if err != nil {
				t.Fatal(err)
			}
			res, err := proc.Run(t.Context(), proc.Cmd{
				Path: sh, Args: []string{script, dir}, Dir: dir,
				Env:     append(configtest.Inherited(), "PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH")),
				Timeout: time.Minute, MaxOutput: 1 << 20, Drain: 10 * time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			if (res.Code == 0) != c.green {
				t.Fatalf("green is %v, want %v: %s%s", res.Code == 0, c.green, res.Stdout, res.Stderr)
			}
			entries, err := os.ReadDir(filepath.Join(dir, "gate", "public-text"))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 3 {
				t.Errorf("the folder holds %d files, want 3: a temp file was left", len(entries))
			}
			got := map[string][]byte{}
			for _, n := range []string{"patterns.json", "check.mjs", "pin"} {
				b, err := os.ReadFile(filepath.Join(dir, "gate", "public-text", n))
				if err != nil {
					t.Fatal(err)
				}
				got[n] = b
			}
			if !c.green {
				if string(got["patterns.json"]) != "old patterns" || string(got["check.mjs"]) != "old reader" || string(got["pin"]) != "old pin" {
					t.Errorf("a failed fetch changed a file: %q", got)
				}
				return
			}
			if problems := publicTextPinProblems(workflow, string(got["pin"]), got); len(problems) != 0 {
				t.Errorf("the refreshed pin is not held: %v", problems)
			}
		})
	}
}

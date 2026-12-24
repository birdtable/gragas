package internal

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/pinned"
	"github.com/birdtable/gragas/internal/digest"
)

// publicTextPinProblems holds gate/public-text to the birdtable/ci commit gate/public-text-commit.txt
// names: the pin names that commit, and each byte copy of ci's public-text/ files is the file the pin
// holds the digest of. commit is the text of public-text-commit.txt, pin the text of gate/public-text/pin and
// copies the copies by file name. A new commit that leaves a copy stale, a hand edit of a copy and a pin that
// names another commit are each red, naming the file.
func publicTextPinProblems(commit, pin string, copies map[string][]byte) []string {
	var bad []string
	called, ok := pinned.PublicTextCommit([]byte(commit))
	if !ok {
		return []string{pinned.PublicTextCommitFile + " does not name one full commit"}
	}
	have := map[string]string{}
	for line := range strings.SplitSeq(pin, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && !strings.HasPrefix(line, "#") {
			have[f[0]] = f[1]
		}
	}
	if have["sha"] != called {
		bad = append(bad, "gate/public-text/pin names a ci commit other than gate/public-text-commit.txt does: run task public-text-patterns")
	}
	for _, name := range []string{"patterns.json", "check.mjs", "exceptions.json"} {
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

// TestPublicTextCopiesHoldToThePin holds the tree's copies to the pin and the pin to the named commit, and plants a
// stale pin, an edited copy and a missing copy, each red. It reads no network, so it holds the copies to the pin's
// digests and never the digests to birdtable/ci: a change that edits a copy and its digest line together passes it.
// The hosted reader runs ci's own copy, so that run is the guard.
func TestPublicTextCopiesHoldToThePin(t *testing.T) {
	t.Parallel()
	commit, pin := read(t, pinned.PublicTextCommitFile), read(t, "gate/public-text/pin")
	copies := map[string][]byte{}
	for _, name := range []string{"patterns.json", "check.mjs", "exceptions.json"} {
		b, err := os.ReadFile(root + "/gate/public-text/" + name)
		if err != nil {
			t.Fatal(err)
		}
		copies[name] = b
	}
	for _, p := range publicTextPinProblems(commit, pin, copies) {
		t.Error(p)
	}
	sha := strings.Fields(strings.SplitN(strings.SplitN(pin, "sha ", 2)[1], "\n", 2)[0])[0]
	other := "0" + sha[1:]
	if other == sha {
		other = "1" + sha[1:]
	}
	edited := map[string][]byte{"patterns.json": append([]byte("x"), copies["patterns.json"]...), "check.mjs": copies["check.mjs"]}
	for name, plant := range map[string][3]any{
		"a pin of another commit": {commit, strings.Replace(pin, "sha "+sha, "sha "+other, 1), copies},
		"an edited copy":          {commit, pin, edited},
		"a missing copy":          {commit, pin, map[string][]byte{"check.mjs": copies["check.mjs"]}},
		"a new commit":            {strings.Replace(commit, sha, other, 1), pin, copies},
		"no commit":               {"main\n", pin, copies},
	} {
		if len(publicTextPinProblems(plant[0].(string), plant[1].(string), plant[2].(map[string][]byte))) == 0 {
			t.Errorf("%s is not red", name)
		}
	}
}

package internal

import (
	"os"
	"regexp"
	"strings"
	"testing"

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
	for _, line := range strings.Split(pin, "\n") {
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

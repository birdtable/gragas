package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestARefusedFilesWordsAreEscapedInTheDocument: the words a project's file
// gives a refusal, a check's rule and where it is wired, are in the --json
// document with a bidi control escaped.
func TestARefusedFilesWordsAreEscapedInTheDocument(t *testing.T) {
	t.Parallel()
	set := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"}
	for name, c := range map[string]struct{ checks, says string }{
		"a check's rule": {"{\"checks\":[{\"command\":\"\",\"rule\":\"a\u202eb\",\"wired\":{\"file\":\".husky/pre-commit\"}}],\"format\":1}\n", "has no command"},
		"wired.file":     {"{\"checks\":[{\"command\":\"x\",\"rule\":\"std.errors.2\",\"wired\":{\"file\":\"a\u202eb\"}}],\"format\":1}\n", "is not a package.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, set...)
			if code := j.run(); code != exit.Done {
				t.Fatalf("init ends %d\n%s", code, j.told())
			}
			j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"), ".gragas/checks.json": c.checks})
			var out strings.Builder
			j.p.Args, j.p.Stdout = []string{"check", "--json"}, &out
			j.run()
			doc := out.String()
			if !strings.Contains(doc, c.says) || !strings.Contains(doc, "u202eb") {
				t.Fatalf("the file was not refused by %q:\n%q", c.says, doc)
			}
			if strings.ContainsFunc(doc, func(r rune) bool { return r != '\n' && model.Unshowable(r) }) {
				t.Errorf("a character the screen does not show is in the document: %q", doc)
			}
		})
	}
}

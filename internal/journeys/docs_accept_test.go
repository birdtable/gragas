package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// accepted walks the accept form over the export in pages/ of dir, whose
// history is the file history: asked, said yes to, holding, and gone once the
// line or the entry is changed by hand.
func accepted(t *testing.T, dir, history string, do func(args ...string) result) string {
	t.Helper()
	export := []string{"docs", "--profile", "markdown", "--out", "pages"}
	accept := append(slices.Clip(export), "--accept-omissions")
	ends(t, "docs", do(export...), 1, "leaves out")
	before := tree(t, dir)
	shown := do(accept...)
	if shown.code == 0 || !strings.Contains(shown.stdout+shown.stderr, "left out by the profile markdown") {
		t.Errorf("without --apply: exit %d\n%s%s", shown.code, shown.stdout, shown.stderr)
	}
	if after := tree(t, dir); after[history] != before[history] || after["pages/rendering-manifest.json"] != before["pages/rendering-manifest.json"] {
		t.Error("a plan nobody said yes to was written")
	}
	ends(t, "accept", do(append(accept, "--apply")...), 0, "done")
	line := tree(t, dir)[history]
	if !strings.Contains(line, `"entity":"docs:markdown"`) || !strings.Contains(line, `"field":"omissions"`) {
		t.Fatalf("the history holds no line of the yes:\n%s", line)
	}
	ends(t, "docs after the yes", do(export...), 0, "done")
	ends(t, "a second yes", do(append(accept, "--apply")...), 0, "nothing to accept")

	write(t, dir, history, before[history])
	ends(t, "docs with the line gone", do(export...), 1, "has no line in the history")
	write(t, dir, history, line)

	manifest := read(t, dir, "pages/rendering-manifest.json")
	_, entry, _ := strings.Cut(manifest, `"set": "`)
	set, _, _ := strings.Cut(entry, `"`)
	write(t, dir, "pages/rendering-manifest.json", replaced(t, manifest, set, "sha256:"+strings.Repeat("0", 64), 1))
	ends(t, "docs with the entry edited", do(export...), 1, "has no line in the history")
	write(t, dir, "pages/rendering-manifest.json", manifest)

	// A profile that now leaves out more than was accepted.
	narrower := replaced(t, read(t, "", "../host/assets/profiles/markdown.json"),
		`"status": {"place": "body", "column": "rules.status"},`,
		`"status": {"place": "omitted"},`, 1)
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "profiles/markdown.json", narrower)
	ends(t, "docs with another set left out", do(export...), 1, "leaves out status, type")
	if err := os.Remove(filepath.Join(dir, "profiles", "markdown.json")); err != nil {
		t.Fatal(err)
	}
	ends(t, "docs with the set back", do(export...), 0, "done")
	lines := strings.Split(strings.TrimSpace(line), "\n")
	return lines[len(lines)-1]
}

// checkSaysTheEditedYes changes by hand who said yes in pages/ of dir: check
// reports the entry as an edited rendering and ends on findings.
func checkSaysTheEditedYes(t *testing.T, dir string, do func(args ...string) result) {
	t.Helper()
	manifest := read(t, dir, "pages/rendering-manifest.json")
	_, entry, _ := strings.Cut(manifest, `"who": "`)
	who, _, _ := strings.Cut(entry, `"`)
	write(t, dir, "pages/rendering-manifest.json", replaced(t, manifest, `"who": "`+who, `"who": "someone else`, 1))
	r := do("check")
	if r.code != 1 || !strings.Contains(r.stdout, "rendering-edited") || !strings.Contains(r.stdout, "accepts nothing") {
		t.Errorf("check with the entry edited: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// Risk: a yes the release or check of a rulebook cannot read, or one that
// holds with no line of the history behind it.
func TestDocsAcceptsTheOmissionsOfARulebook(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
		t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	line := accepted(t, dir, "history.jsonl", func(args ...string) result { return run(t, dir, env, args...) })
	// A rulebook's reader wants a status on every line.
	if !strings.Contains(line, `"after":{"status":"active"}`) {
		t.Errorf("the line of a rulebook holds no status:\n%s", line)
	}

	outside := filepath.Join(testenv.TempDir(t), "pages")
	ends(t, "docs outside", run(t, dir, env, "docs", "--profile", "markdown", "--out", outside), 1, "leaves out")
	ends(t, "a yes outside the history", run(t, dir, env, "docs", "--profile", "markdown", "--out", outside, "--accept-omissions", "--apply"), 2, "below the folder that holds the history")

	commitAll(t, dir, env)
	ends(t, "check after the yes", run(t, dir, env, "check"), 0, "0 gate findings")
	ends(t, "release after the yes", run(t, dir, env, "release", "--releases", testenv.TempDir(t), "--apply"), 0, "done")
	checkSaysTheEditedYes(t, dir, func(args ...string) result { return run(t, dir, env, args...) })
}

// Risk: a project whose yes is written beside its history, or is lost.
func TestDocsAcceptsTheOmissionsOfAProject(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	line := accepted(t, dir, ".gragas/history.jsonl", func(args ...string) result { return run(t, dir, env, args...) })
	if strings.Contains(line, `"after":{`) {
		t.Errorf("a project's line holds no lifecycle field:\n%s", line)
	}
	commitAll(t, dir, env)
	checkSaysTheEditedYes(t, dir, func(args ...string) result { return run(t, dir, env, args...) })
}

// Risk: a profile named by a listed word, said by the accept form.
func TestDocsAcceptSaysNoListedName(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	ends(t, "docs", docsRun(t, dir, "200", "--profile", "markdown", "--out", "pages"), 1, "leaves out")
	list := filepath.Join(filestest.Private(t), "names.txt")
	filestest.WriteFile(t, list, []byte("markdown\n"))
	env := ruleEnv(t)
	shortFolders(t, env)
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	env["GRAGAS_NAMES_FILE"] = list

	for _, out := range []string{"pages", "nowhere"} {
		r := run(t, dir, env, "docs", "--profile", "markdown", "--out", out, "--accept-omissions")
		said := r.stdout + r.stderr
		if r.code == 0 || strings.Contains(said, "the profile markdown") || strings.Contains(said, "profile:markdown") || !strings.Contains(said, "the profile ") {
			t.Errorf("--out %s: exit %d\n%s", out, r.code, said)
		}
	}
}

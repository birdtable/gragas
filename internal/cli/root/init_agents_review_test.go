package root

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
)

// reviewerManifest is helper as a reviewer: a folder and a file, no field for
// file patterns and no hook.
func reviewerManifest(module []byte) []byte {
	return []byte(`{"contract":4,"harness":{"folder":".reviewer","index":"REVIEW.md"},"kind":"harness","name":"helper",` +
		`"needs":[],"version":"1.0.0","wasm":"` + digest.Prefixed(module) + `"}` + "\n")
}

// reviewPairFiles are the pair files of the two rules only a review holds, the
// good side of go.style.2 reading good.
func reviewPairFiles(good string) map[string]string {
	return map[string]string{
		"pairs/go.style.2/1/good.go": good, "pairs/go.style.2/1/bad.go": "package bad\n",
		"pairs/go.style.3/1/good.go": "package named\n", "pairs/go.style.3/1/bad.go": "package unnamed\n",
	}
}

// TestAReviewerHasItsReviewFileAndKeepsItCurrent: a harness with no file
// pattern and no hook gets the review file alone, from the project's release; a
// person's file of that name is replaced only on a yes; an upgrade renders it
// from the target's rules and pairs; an edited one is named by check and left by
// upgrade; and opting out removes it and nothing else of the folder.
// Risk: a reviewer asking about rules a tool holds now, or a person's file gone.
func TestAReviewerHasItsReviewFileAndKeepsItCurrent(t *testing.T) {
	t.Parallel()
	const file, other = ".reviewer/REVIEW.md", ".reviewer/notes.md"
	j := withHarnessOver(t, reviewerManifest, reviewPairFiles("package good\n"),
		map[string]string{file: "a person's\n", other: "kept\n"}, "--agents", "helper")
	run := func(want int, args ...string) string {
		t.Helper()
		if args != nil {
			j.p.Args = args
		}
		j.sc.out.Shown = nil
		code := j.run()
		said := j.told() + sayOf(j)
		if code != want {
			t.Fatalf("%v: exit %d, want %d\n%s", j.p.Args, code, want, said)
		}
		return said
	}
	if said := run(exit.Declined); j.file(file) != "a person's\n" || !strings.Contains(said, "replace "+file+", which gragas did not write") {
		t.Fatalf("a refused yes: %q\n%s", j.file(file), said)
	}
	run(exit.Done, slices.Concat(j.p.Args, []string{"--apply"})...)
	got := j.file(file)
	for _, want := range []string{"\n## Every change\n", "### go.style.2\n", "Ask: does the error say what failed?\n", "package good\n", "package bad\n", "### go.style.3\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the review file holds no %q:\n%s", want, got)
		}
	}
	if j.has(".reviewer/demo-base.md") || !strings.Contains(j.file(agentLockPath), `"path":"`+file+`","plugin":"helper"`) {
		t.Errorf("want the review file alone, listed: %s", j.file(agentLockPath))
	}

	// the next release holds go.style.3 by a tool, and its pair reads otherwise
	w := j.sc.out
	next := map[string]string{
		rulebookFile: releaseFile(strings.NewReplacer(`"name": "fixture-parent"`, `"name": "demo"`, `"version": "0.9.0"`, `"version": "1.1.0"`).Replace(demoBundle(t))),
		storedAt:     storedRule, "history.jsonl": "",
		"plugins/helper/1.0.0/plugin.json": string(reviewerManifest([]byte("harness module"))), "plugins/helper/1.0.0/plugin.wasm": "harness module",
	}
	maps.Copy(next, reviewPairFiles("package better\n"))
	w.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", next)
	seed := agentStore(t)
	for q, rows := range seed.Selects {
		if len(rows.Columns) == 5 {
			rows.Rows = rows.Rows[:1]
			seed.Selects[q] = rows
		}
	}
	w.SeedStore(seed)
	run(exit.Done, "upgrade", "--apply")
	if now := j.file(file); !strings.Contains(now, "package better\n") || strings.Contains(now, "go.style.3") {
		t.Errorf("after the upgrade:\n%s", now)
	}

	if err := w.Ports().Writer.Replace(j.root, file, []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	// check looks above the project too
	w.Seed(filepath.FromSlash("/"), nil)
	if said := run(exit.Findings, "check"); !strings.Contains(said, file+" was edited since gragas wrote it") {
		t.Errorf("check:\n%s", said)
	}
	run(exit.Done, "init", "--agents", "helper", "--apply")
	if j.file(file) != "mine\n" {
		t.Errorf("an edited file was replaced: %q", j.file(file))
	}
	if err := w.Ports().Writer.Remove(j.root, file); err != nil {
		t.Fatal(err)
	}
	run(exit.Done, "init", "--agents", "helper", "--apply")
	run(exit.Done, "init", "--no-agents", "helper", "--apply", "--confirm", "helper")
	if j.has(file) || j.file(other) != "kept\n" || strings.Contains(j.file(agentLockPath), `"plugin":"helper","`) || strings.Contains(j.file(agentLockPath), file) {
		t.Errorf("after opting out: %v %q %s", j.has(file), j.file(other), j.file(agentLockPath))
	}
}

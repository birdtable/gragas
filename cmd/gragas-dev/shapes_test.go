package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShapesGatherReadsWhatADiffDoesNotCarry holds shapesGather to the entries it makes: each commit's whole
// message, placed by the short hash, each branch name and the title only when it is set. A plan-id commit
// subject, a merge subject made from a plan-id branch, a branch name and a title each land as one entry with its
// place. It checks no pattern.
func TestShapesGatherReadsWhatADiffDoesNotCarry(t *testing.T) {
	t.Parallel()
	plan := "g" + "12.3"
	log := "1a2b3c4d5e\x00Land " + plan + " the thing\n\nbody line\n\x01" + "9f8e7d6c5b\x00Merge branch '" + plan + "-the-thing' into main\n\x01" + "0a0a0a0a0a\x00Silence gosec G204\n\x01"
	got, err := shapesGather(log, []string{plan + "-the-thing", ""}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []shapesText{
		{"commit 1a2b3c4 message", "Land " + plan + " the thing\n\nbody line\n"},
		{"commit 9f8e7d6 message", "Merge branch '" + plan + "-the-thing' into main\n"},
		{"commit 0a0a0a0 message", "Silence gosec G204\n"},
		{"branch name", plan + "-the-thing"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("text %d is %v, want %v", i, got[i], want[i])
		}
	}
	if got, _ := shapesGather("", nil, "A title"); len(got) != 1 || got[0].Place != "pull request title" {
		t.Errorf("a set title is not read alone: %v", got)
	}
	if got, _ := shapesGather("", nil, ""); len(got) != 0 {
		t.Errorf("nothing pushed reads something: %v", got)
	}
	if _, err := shapesGather("short\x00x\x01", nil, ""); err == nil || !strings.Contains(err.Error(), "not a commit") {
		t.Errorf("a malformed log line is not an error: %v", err)
	}
}

// TestShapesJSONIsWhatTheReaderParses holds the hand-written JSON to encoding/json's reading: quotes, backslashes,
// controls, a newline, non-ASCII and an astral rune come back as the text given.
func TestShapesJSONIsWhatTheReaderParses(t *testing.T) {
	t.Parallel()
	in := []shapesText{{"commit 1a2b3c4 message", "a \"q\" \\ \t\n\x01 é 😀"}, {"branch name", "g1.2-x"}}
	var got []shapesText
	if err := json.Unmarshal(shapesJSON(in), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != in[0] || got[1] != in[1] {
		t.Errorf("got %q, want %q", got, in)
	}
}

// TestShapesRunWritesTheEntriesAndPrintsNoText runs the command over a real repository with a base and two
// commits past it, one with a plan-id subject and one a merge subject from a plan-id branch, on a plan-id
// branch, with PR_TITLE set. It asserts the file holds each as an entry with its place, and that the run prints
// nothing, so no text reaches a log. With no commit past the base, no branch and no title it is red.
func TestShapesRunWritesTheEntriesAndPrintsNoText(t *testing.T) {
	t.Parallel()
	plan, dec := "g"+"12.3", "D"+"7"
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Base")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, dir, "switch", "-q", "--create", plan+"-the-thing")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Land "+plan+" the thing")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Merge branch '"+plan+"-other' into main")
	out := filepath.Join(t.TempDir(), "texts.json")
	var stdout, stderr strings.Builder
	env := []string{"PR_TITLE=Title of " + dec}
	if code := runShapes(t.Context(), env, []string{"-C", dir, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if stdout.String() != "" || stderr.String() != "" {
		t.Errorf("the run printed: %q %q", stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got []shapesText
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	places := map[string]string{}
	for _, e := range got {
		places[e.Place] = e.Text
	}
	if len(got) != 4 || places["branch name"] != plan+"-the-thing" || places["pull request title"] != "Title of "+dec {
		t.Errorf("entries: %q", got)
	}
	n := 0
	for place, text := range places {
		if strings.HasPrefix(place, "commit ") && (strings.Contains(text, plan+" the thing") || strings.Contains(text, plan+"-other")) {
			n++
		}
	}
	if n != 2 {
		t.Errorf("the two commit messages are not entries: %q", got)
	}
	empty := t.TempDir()
	git(t, empty, "init", "-q", "-b", "main")
	git(t, empty, "commit", "-q", "--allow-empty", "-m", "Base")
	git(t, empty, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, empty, "switch", "-q", "--detach", "refs/remotes/origin/main")
	if code := runShapes(t.Context(), nil, []string{"-C", empty, "--base", "refs/remotes/origin/main", "--out", out}, &stdout, &stderr); code == 0 {
		t.Errorf("nothing pushed is green")
	}
}

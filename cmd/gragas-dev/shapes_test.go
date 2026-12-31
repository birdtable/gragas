package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/digest"
)

// TestShapesGatherReadsWhatADiffDoesNotCarry holds shapesGather to the entries it makes: each commit's whole
// message, placed by the short hash, and each branch name. A plan-id commit
// subject, a merge subject made from a plan-id branch and a branch name each land as one entry with its
// place. It checks no pattern.
func TestShapesGatherReadsWhatADiffDoesNotCarry(t *testing.T) {
	t.Parallel()
	plan := "g" + "12.3"
	log := "1a2b3c4d5e\x00Land " + plan + " the thing\n\nbody line\n\x01" + "9f8e7d6c5b\x00Merge branch '" + plan + "-the-thing' into main\n\x01" + "0a0a0a0a0a\x00Silence gosec G204\n\x01"
	got, err := shapesGather(log, []string{plan + "-the-thing", ""})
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
	if got, _ := shapesGather("", nil); len(got) != 0 {
		t.Errorf("nothing pushed reads something: %v", got)
	}
	if _, err := shapesGather("short\x00x\x01", nil); err == nil || !strings.Contains(err.Error(), "not a commit") {
		t.Errorf("a malformed log line is not an error: %v", err)
	}
}

// TestShapesJSONIsWhatTheReaderParses holds the hand-written JSON to encoding/json's reading: quotes, backslashes,
// controls, a newline, non-ASCII and an astral rune come back as the text given.
func TestShapesJSONIsWhatTheReaderParses(t *testing.T) {
	t.Parallel()
	in := []shapesText{{"commit 1a2b3c4 message", "a \"q\" \\ \t\n\x01 é 😀"}, {"branch name", "topic-x"}}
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
// branch. It asserts the file holds each as an entry with its place, and that the run prints
// nothing, so no text reaches a log. With no commit past the base, no branch it is red.
func TestShapesRunWritesTheEntriesAndPrintsNoText(t *testing.T) {
	t.Parallel()
	plan := "g" + "12.3"
	dir := testenv.TempDir(t)
	git(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Base")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	shapesRemote(t, dir)
	git(t, dir, "switch", "-q", "--create", plan+"-the-thing")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Land "+plan+" the thing")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Merge branch '"+plan+"-other' into main")
	out := filepath.Join(testenv.TempDir(t), "texts.json")
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--out", out}, &stdout, &stderr); code != 0 {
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
	if len(got) != 3 || places["branch name"] != plan+"-the-thing" {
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
	empty := testenv.TempDir(t)
	git(t, empty, "init", "-q", "-b", "main")
	gittest.SetConfig(t, empty, "gc.auto", "0")
	gittest.SetConfig(t, empty, "maintenance.auto", "false")
	git(t, empty, "commit", "-q", "--allow-empty", "-m", "Base")
	git(t, empty, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, empty, "switch", "-q", "--detach", "refs/remotes/origin/main")
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", empty, "--base", "refs/remotes/origin/main", "--out", out}, &stdout, &stderr); code == 0 {
		t.Errorf("nothing pushed is green")
	}
}

// shapesEnv is the environment a test gives runShapes: the system's own variables (proc.SystemEnv), a throwaway home
// and temp folder (proc.HomeEnv), the PATH the programs run under and the test's own entries, which win. git and node
// are given this and no more: nothing of the person's, and without a PATH node finds no git on every system that has
// no built-in place to look for one. A red test logs the PATH they got.
func shapesEnv(t *testing.T, env []string) []string {
	t.Helper()
	base := proc.SystemEnv()
	root := testenv.TempDir(t)
	for _, kv := range proc.HomeEnv(root) {
		// An entry that is no folder under root is a part of one that another entry names whole.
		if _, dir, _ := strings.Cut(kv, "="); strings.HasPrefix(dir, root) {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		base = append(base, kv)
	}
	path := "PATH=" + os.Getenv("PATH")
	t.Log("the programs' " + path)
	return overVars(append(base, path), env)
}

// shapesCheckRepo is a throwaway repository on a branch named branch, with a base on origin/main and one commit
// past it whose message is msg, holding the tree's own copies of the public-text reader and patterns. tools is a
// folder holding a node: the checkout's pinned one, else the one on PATH (a hosted runner has no .tools).
func shapesCheckRepo(t *testing.T, branch, msg string) (string, string) {
	t.Helper()
	node := filepath.Join("..", "..", ".tools", "bin", "node")
	if _, err := os.Stat(node); err != nil {
		var lerr error
		if node, lerr = exec.LookPath("node"); lerr != nil {
			t.Fatalf("no node to run the reader: run task tools (%v)", lerr)
		}
	}
	tools, err := filepath.Abs(filepath.Dir(node))
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	if err := os.MkdirAll(filepath.Join(dir, "gate", "public-text"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"check.mjs", "patterns.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "gate", "public-text", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "gate", "public-text", n), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Base")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, dir, "switch", "-q", "--create", branch)
	git(t, dir, "commit", "-q", "--allow-empty", "-m", msg)
	return dir, tools
}

// TestShapesRefusesAFuzzTargetWithNoSeeds plants a fuzz target with no checked-in seed in the tree of
// a push that is otherwise clean: shapes is red and names the folder and the target, and green once a
// seed lies beside it. Risk: a push whose full run is red for a file a listing could have shown.
func TestShapesRefusesAFuzzTargetWithNoSeeds(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	check := func() (int, string) {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	write("internal/p/p_test.go", "package p\n\nfunc FuzzPlanted(f *testing.F) {}\n")
	if code, out := check(); code != exitFailed || !strings.Contains(out, "internal/p: FuzzPlanted has no checked-in seeds") {
		t.Errorf("a fuzz target with no seed ends %d: %q", code, out)
	}
	write("internal/p/testdata/fuzz/FuzzPlanted/a-seed", "go test fuzz v1\nstring(\"\")\n")
	if code, out := check(); code != exitDone {
		t.Errorf("with its seed the push is red (%d): %q", code, out)
	}
}

// TestShapesCheckIsRedOnEachClassInEachPlace plants each class the reader holds (a plan id, a milestone, a bare
// decision) in each place a push carries one: a commit subject, a merge subject made from a branch of that name,
// and the branch name. Each is red, names its place and class, and prints none of the
// matched text; a gosec rule id such as G204 and a clean push stay green. The ids are joined from parts here, so
// this file holds none.
func TestShapesCheckIsRedOnEachClassInEachPlace(t *testing.T) {
	t.Parallel()
	ids := map[string]string{"plan": "g" + "12.3", "milestone": "G" + "4", "bare-decision": "D" + "7"}
	for class, id := range ids {
		cases := []struct{ name, branch, msg, place string }{
			{"commit subject", "fine-branch", "Land " + id + " now", "commit"},
			{"merge subject", "fine-branch", "Merge branch '" + id + "-x' into main", "commit"},
			{"branch name", id + "-the-thing", "Fine message", "branch name"},
		}
		for _, c := range cases {
			t.Run(class+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				dir, tools := shapesCheckRepo(t, c.branch, c.msg)
				var stdout, stderr strings.Builder
				code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
				if code == 0 {
					t.Fatalf("a %s in a %s is green", class, c.name)
				}
				out := stdout.String() + stderr.String()
				if !strings.Contains(out, c.place) || !strings.Contains(out, class) {
					t.Errorf("the report does not name the place %q and class %q: %q", c.place, class, out)
				}
				if strings.Contains(out, id) {
					t.Errorf("the report prints the matched text: %q", out)
				}
			})
		}
	}
	t.Run("clean", func(t *testing.T) {
		t.Parallel()
		dir, tools := shapesCheckRepo(t, "fine-branch", "Silence gosec G"+"204 on the call")
		var stdout, stderr strings.Builder
		if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
			t.Errorf("a clean push is red (%d): %s%s", code, stdout.String(), stderr.String())
		}
	})
	t.Run("pushed ref name", func(t *testing.T) {
		t.Parallel()
		for class, id := range ids {
			dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
			ref := hex.EncodeToString([]byte("refs/heads/" + id + "-the-thing"))
			env := []string{"HATCH_HOOK_REFS=" + strings.Repeat("a", 40) + ":" + strings.Repeat("0", 40) + ":" + ref}
			var stdout, stderr strings.Builder
			code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
			out := stdout.String() + stderr.String()
			if code == 0 || !strings.Contains(out, "pushed ref name") || !strings.Contains(out, class) || strings.Contains(out, id) {
				t.Errorf("a %s in a remote ref name, local branch clean: exit %d, %q", class, code, out)
			}
		}
		clean := hex.EncodeToString([]byte("refs/heads/fine-branch"))
		dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
		var stdout, stderr strings.Builder
		if code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + strings.Repeat("a", 40) + ":" + strings.Repeat("0", 40) + ":" + clean}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
			t.Errorf("a clean remote ref is red (%d): %s%s", code, stdout.String(), stderr.String())
		}
		a, z := strings.Repeat("a", 40), strings.Repeat("0", 40)
		bad64 := strings.Repeat("b", 64)
		if code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + bad64 + ":" + z + ":" + clean + "," + a + ":" + strings.Repeat("0", 64) + ":" + clean}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
			t.Errorf("a 64-digit sha or an all-zero remote sha is red (%d): %s%s", code, stdout.String(), stderr.String())
		}
		for _, bad := range []string{
			"aa:00", "aa:00:zz", "aa:00:", a + ":" + z,
			"aa:00:" + clean, // shas too short
			a + ":" + z + ":" + strings.ToUpper(clean),                 // upper-case hex name
			strings.ToUpper(a) + ":" + z + ":" + clean,                 // upper-case local sha
			a + ":" + strings.Repeat("0", 41) + ":" + clean,            // a sha of 41
			a + ":" + strings.Repeat("g", 40) + ":" + clean,            // a sha that is no hex
			a + ":" + z + ":" + hex.EncodeToString([]byte("a\x00b")),   // a NUL in the name
			a + ":" + z + ":" + hex.EncodeToString([]byte{0xff, 0xfe}), // no UTF-8
		} {
			if code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + bad}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code == 0 {
				t.Errorf("an unreadable entry %q is green", bad)
			}
		}
	})
	t.Run("no node", func(t *testing.T) {
		t.Parallel()
		dir, _ := shapesCheckRepo(t, "fine-branch", "Fine")
		var stdout, stderr strings.Builder
		if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", testenv.TempDir(t), "--check"}, &stdout, &stderr); code == 0 {
			t.Errorf("a missing node is green")
		}
	})
}

// TestShapesCheckReadsTheLinesEachCommitAdds plants a plan id, joined from parts, in a line a commit adds to a file
// and a later commit removes, so the head diff holds none: the commit's own patch is public, and the check is red
// on it, naming the commit and the class and printing none of the text. A pushed range whose added lines are
// clean stays green.
func TestShapesCheckReadsTheLinesEachCommitAdds(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Add a note")
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "note.txt")
	git(t, dir, "commit", "-q", "-m", "Add the note")
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code == 0 {
		t.Fatalf("a plan id in an added line is green")
	} else if out := stdout.String() + stderr.String(); !strings.Contains(out, "note.txt") || !strings.Contains(out, "plan") || strings.Contains(out, id) {
		t.Errorf("the report does not name the file and class, or prints the text (%d): %q", code, out)
	}
	git(t, dir, "rm", "-q", "note.txt")
	git(t, dir, "commit", "-q", "-m", "Drop the note")
	stdout.Reset()
	stderr.Reset()
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code == 0 {
		t.Errorf("a plan id a later commit removes is green: the earlier commit's patch is public")
	}
	clean, ctools := shapesCheckRepo(t, "fine-branch", "Add a note")
	if err := os.WriteFile(filepath.Join(clean, "note.txt"), []byte("a plain line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, clean, "add", "note.txt")
	git(t, clean, "commit", "-q", "-m", "Add the note")
	stdout.Reset()
	stderr.Reset()
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", clean, "--tools", ctools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a clean added line is red (%d): %s%s", code, stdout.String(), stderr.String())
	}
}

// TestShapesAppliesARecordedExceptionToItsRepositoryAndBytesAlone plants a file holding a plan id and an
// exceptions list that records it. It is green only where the push url names the recorded repository and the file
// has the recorded bytes: a changed byte, another repository, a push url that names none (whatever
// GITHUB_REPOSITORY the caller has), a second push url and no list are each red. A url holding an @ is written in
// two parts, so this file holds no address shape.
func TestShapesAppliesARecordedExceptionToItsRepositoryAndBytesAlone(t *testing.T) {
	t.Parallel()
	text := "see g" + "12.3 here\n"
	sum := strings.TrimPrefix(digest.Prefixed([]byte(text)), digest.Prefix)
	list := `{"version":1,"exceptions":[{"repo":"owner/repo","path":"note.txt","sha256":"` + sum + `","reason":"a test"}]}`
	named := []string{"GITHUB_REPOSITORY=owner/repo"}
	cases := []struct {
		name, url, body, list string
		env                   []string
		green                 bool
	}{
		{"https", "https://github.com/owner/repo.git", text, list, nil, true},
		{"scp form", "git" + "@github.com:owner/repo", text, list, nil, true},
		{"ssh form", "ssh://git" + "@github.com/owner/repo.git", text, list, nil, true},
		{"a second push url", "https://github.com/owner/repo.git", text, list, named, false},
		{"a changed byte", "https://github.com/owner/repo.git", text + " ", list, nil, false},
		{"another repository", "https://github.com/owner/other.git", text, list, named, false},
		{"another host", "https://example.com/owner/repo.git", text, list, named, false},
		{"a path", "", text, list, named, false},
		{"no list", "https://github.com/owner/repo.git", text, "", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir, tools := shapesCheckRepo(t, "fine-branch", "Add a note")
			shapesRemote(t, dir)
			if c.url != "" {
				// The push url alone: the refs are still listed from the local repository.
				git(t, dir, "remote", "set-url", "--push", "origin", c.url)
			}
			if c.name == "a second push url" {
				git(t, dir, "remote", "set-url", "--add", "--push", "origin", "https://github.com/owner/other.git")
			}
			if c.list != "" {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(shapesExceptions)), []byte(c.list), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte(c.body), 0o600); err != nil {
				t.Fatal(err)
			}
			git(t, dir, "add", "note.txt")
			git(t, dir, "commit", "-q", "-m", "Add the note")
			var stdout, stderr strings.Builder
			code := runShapes(t.Context(), shapesEnv(t, c.env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
			out := stdout.String() + stderr.String()
			if (code == 0) != c.green {
				t.Fatalf("exit %d, want green %t: %q", code, c.green, out)
			}
			if !c.green && (!strings.Contains(out, "note.txt") || !strings.Contains(out, "plan")) {
				t.Errorf("red for another cause than the planted line: %q", out)
			}
		})
	}
}

// TestShapesReadsOnlyWhatAPushNewlyPublishes holds the lower bound of the added lines to the remote sha the hook
// hands on: an old commit with a plan id, already on the remote, does not refuse a push of a clean commit past it
// (an existing branch); a new commit past it that adds one is red; and a push with no entry for the head, or a
// new ref (an all-zero remote sha), reads the whole range from origin/main and is red on the old commit.
func TestShapesReadsOnlyWhatAPushNewlyPublishes(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Base of the branch")
	add := func(file, line, msg string) string {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", file)
		git(t, dir, "commit", "-q", "-m", msg)
		return strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	}
	old := add("old.txt", "see "+id+" here", "Add the old note")
	clean := add("clean.txt", "a plain line", "Add a clean note")
	ref := hex.EncodeToString([]byte("refs/heads/fine-branch"))
	refs := func(local, remote string) []string {
		return []string{"HATCH_HOOK_REFS=" + local + ":" + remote + ":" + ref}
	}
	run := func(env []string) (int, string) {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	if code, out := run(refs(clean, old)); code != 0 {
		t.Errorf("a clean commit past an old hit already on the remote is red (%d): %s", code, out)
	}
	if code, _ := run(refs(clean, strings.Repeat("0", 40))); code == 0 {
		t.Errorf("a new ref reads the whole range, and the old commit's plan id is green")
	}
	if code, out := run(refs(clean, strings.Repeat("b", 40))); code == 0 || !strings.Contains(out, "old.txt") || strings.Contains(out, id) {
		t.Errorf("a remote sha this clone does not hold reads from origin/main, and the old commit's plan id is not red, or the text is printed (%d): %q", code, out)
	}
	if code, _ := run(nil); code == 0 {
		t.Errorf("a push with no refs reads the whole range, and the old commit's plan id is green")
	}
	fresh := add("new.txt", "see "+id+" again", "Add the new note")
	if code, out := run(refs(fresh, old)); code == 0 || !strings.Contains(out, "new.txt") || strings.Contains(out, id) {
		t.Errorf("a new commit adding a plan id is not red, or prints the text (%d): %q", code, out)
	}
}

// TestShapesReaderIgnoresActionsVariables runs the check with the variables a scheduled Actions run holds: the reader
// must not read them (it would end 2 off a pull request, or take another range from the event file).
func TestShapesReaderIgnoresActionsVariables(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	empty := filepath.Join(testenv.TempDir(t), "event.json")
	if err := os.WriteFile(empty, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"GITHUB_ACTIONS=true", "GITHUB_EVENT_NAME=schedule", "GITHUB_EVENT_PATH=" + empty, "GITHUB_TOKEN=placeholder", "PR_BRANCH=other", "BASE_SHA=x", "HEAD_SHA=y"}
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a clean push is red under Actions' variables (%d): %s%s", code, stdout.String(), stderr.String())
	}
}

// TestShapesDoesNotReadTheBaseBranchMergedIn pushes a branch again after it merged origin/main: the commits of main
// (one holds a plan id) are public already and are not the push's, while a new commit of the branch that adds one is red.
func TestShapesDoesNotReadTheBaseBranchMergedIn(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	pushed := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "-q", "main")
	if err := os.WriteFile(filepath.Join(dir, "main.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "main.txt")
	git(t, dir, "commit", "-q", "-m", "Main note")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, dir, "switch", "-q", "fine-branch")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge main", "main")
	ref := hex.EncodeToString([]byte("refs/heads/fine-branch"))
	run := func() (int, string) {
		head := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + head + ":" + pushed + ":" + ref}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	if code, out := run(); code != 0 {
		t.Errorf("a merge of main into a pushed branch reads main's commits (%d): %s", code, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("see "+id+" again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "new.txt")
	git(t, dir, "commit", "-q", "-m", "Add the new note")
	if code, out := run(); code == 0 || !strings.Contains(out, "new.txt") || strings.Contains(out, id) {
		t.Errorf("a new commit after the merge is not red, or prints the text (%d): %q", code, out)
	}
}

// TestShapesDoesNotReadAnOriginBranchMergedIn pushes a branch that merged another branch of the remote: that
// branch's commit holds a plan id and is held by a ref of origin, so it is public already and refuses nothing, whether
// or not the branch was pushed before. A new commit of the branch that adds one is red (the merge whose own
// resolution adds one is TestShapesReadsWhatAMergeOfAnOriginBranchAdds).
func TestShapesDoesNotReadAnOriginBranchMergedIn(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	shapesRemote(t, dir)
	git(t, dir, "switch", "-q", "--create", "other", "main")
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "other.txt")
	git(t, dir, "commit", "-q", "-m", "Other note")
	git(t, dir, "push", "-q", "origin", "other")
	git(t, dir, "switch", "-q", "fine-branch")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge other", "other")
	run := func() (int, string) {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	if code, out := run(); code != 0 {
		t.Errorf("a merge of an origin branch reads that branch's commits (%d): %s", code, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("see "+id+" again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "new.txt")
	git(t, dir, "commit", "-q", "-m", "Add the new note")
	if code, out := run(); code == 0 || !strings.Contains(out, "new.txt") || strings.Contains(out, id) {
		t.Errorf("a new local commit with a hit is not red, or prints the text (%d): %q", code, out)
	}
}

// shapesRemote makes a local bare repository the clone's origin, holding main: the live refs the check asks for.
func shapesRemote(t *testing.T, dir string) string {
	t.Helper()
	bare := testenv.TempDir(t)
	git(t, bare, "init", "-q", "--bare")
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	git(t, dir, "remote", "add", "origin", bare)
	git(t, dir, "push", "-q", "origin", "main")
	return bare
}

// TestShapesGivesGitNoCommandLineWindowsCannotTake runs the check where the remote holds more branches than their
// shas fit on a Windows command line (32,767 characters). git's own trace holds each command's arguments, so the
// length is seen on every system. HEAD stands on one of the held commits, whose message holds a plan id: green
// says the held commits were still left out.
func TestShapesGivesGitNoCommandLineWindowsCannotTake(t *testing.T) {
	t.Parallel()
	const held, windowsLimit = 900, 32767
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	var stream strings.Builder
	for i := range held {
		msg := fmt.Sprintf("Held %s %d", id, i)
		fmt.Fprintf(&stream, "commit refs/heads/held/%d\ncommitter t <t@example.invalid> 0 +0000\ndata %d\n%s\nfrom refs/heads/main^0\n\n", i, len(msg), msg)
	}
	res, err := progRun{name: "git", dir: dir, args: []string{"fast-import", "--quiet"}, env: shapesEnv(t, nil), stdin: strings.NewReader(stream.String()), timeout: 4 * time.Minute}.do(t.Context())
	if err != nil || res.Code != 0 {
		t.Fatalf("fast-import: %v, %d: %s", err, res.Code, res.Stderr)
	}
	shapesRemote(t, dir)
	git(t, dir, "push", "-q", "origin", "refs/heads/held/*:refs/heads/held/*")
	git(t, dir, "switch", "-q", "-C", "fine-branch", "held/0")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fine message")
	head := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	trace := filepath.Join(testenv.TempDir(t), "trace")
	env := shapesEnv(t, []string{
		"GIT_TRACE=" + trace,
		"HATCH_HOOK_REFS=" + head + ":" + strings.Repeat("0", 40) + ":" + hex.EncodeToString([]byte("refs/heads/fine-branch")),
	})
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), env, []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("exit %d: %.2000s%.2000s", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--no-walk", "--topo-order", "--format=%H"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the trace holds no command with %s, so its length was not seen", want)
		}
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if len(line) >= windowsLimit {
			t.Errorf("a command line of %d characters: %.200s", len(line), line)
		}
	}
}

// TestShapesDoesNotTrustAStaleTrackingRef merges a branch that only a remote-tracking ref of the clone holds (the
// remote never held it, or deleted it, and a fetch does not prune): its commit holds a plan id, is not public, and is
// red, naming its file and printing no text.
func TestShapesDoesNotTrustAStaleTrackingRef(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	shapesRemote(t, dir)
	git(t, dir, "switch", "-q", "--create", "gone", "main")
	if err := os.WriteFile(filepath.Join(dir, "gone.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "gone.txt")
	git(t, dir, "commit", "-q", "-m", "Gone note")
	git(t, dir, "update-ref", "refs/remotes/origin/gone", "HEAD")
	git(t, dir, "switch", "-q", "fine-branch")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge gone", "gone")
	var stdout, stderr strings.Builder
	code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
	out := stdout.String() + stderr.String()
	if code == 0 || !strings.Contains(out, "gone.txt") || strings.Contains(out, id) {
		t.Errorf("a commit only a stale tracking ref holds is not red, or prints the text (%d): %q", code, out)
	}
}

// TestShapesFallsBackToTheBaseWhenTheRemoteCannotBeListed points origin at a path that is no repository: the push is
// read from the base, says so on stderr, and a commit past the base with a plan id is red.
func TestShapesFallsBackToTheBaseWhenTheRemoteCannotBeListed(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	git(t, dir, "remote", "add", "origin", filepath.Join(testenv.TempDir(t), "absent"))
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "old.txt")
	git(t, dir, "commit", "-q", "-m", "Old note")
	var stdout, stderr strings.Builder
	code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
	out := stdout.String() + stderr.String()
	if code == 0 || !strings.Contains(out, "old.txt") || strings.Contains(out, id) || !strings.Contains(out, "were not read") {
		t.Errorf("a remote that cannot be listed is not read from the base, red and said (%d): %q", code, out)
	}
}

// TestShapesReadsWhatAMergeOfAnOriginBranchAdds merges a remote branch whose commit holds a plan id (public already),
// and adds a file with one in the merge commit itself: the merge's own line is red, names the file and prints no text,
// and the merged branch's line is not read.
func TestShapesReadsWhatAMergeOfAnOriginBranchAdds(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Branch work")
	shapesRemote(t, dir)
	git(t, dir, "switch", "-q", "--create", "other", "main")
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "other.txt")
	git(t, dir, "commit", "-q", "-m", "Other note")
	git(t, dir, "push", "-q", "origin", "other")
	git(t, dir, "switch", "-q", "fine-branch")
	git(t, dir, "merge", "-q", "--no-ff", "--no-commit", "other")
	if err := os.WriteFile(filepath.Join(dir, "resolved.txt"), []byte("see "+id+" again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "resolved.txt")
	git(t, dir, "commit", "-q", "-m", "Merge other")
	var stdout, stderr strings.Builder
	code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
	out := stdout.String() + stderr.String()
	if code == 0 || !strings.Contains(out, "resolved.txt") || strings.Contains(out, "other.txt") || strings.Contains(out, id) {
		t.Errorf("a merge's own added line is not red, or the merged branch's is read, or the text is printed (%d): %q", code, out)
	}
}

// TestShapesRefusesAPushedCommitThatIsNotHead runs shapes alone on a push of another ref than the checkout: HEAD is
// clean, and the pushed ref ends on HEAD's tree after one commit that adds a plan id and one that removes it. It is
// red in one line that names the commit to check out, prints none of the text, and comes before anything is read (a
// base that is no commit is never reached).
func TestShapesRefusesAPushedCommitThatIsNotHead(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	git(t, dir, "switch", "-q", "--create", "other")
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("see "+id+" here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "note.txt")
	git(t, dir, "commit", "-q", "-m", "Add the note")
	git(t, dir, "rm", "-q", "note.txt")
	git(t, dir, "commit", "-q", "-m", "Drop the note")
	other := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "switch", "-q", "fine-branch")
	env := []string{"HATCH_HOOK_REFS=" + other + ":" + strings.Repeat("0", 40) + ":" + hex.EncodeToString([]byte("refs/heads/other"))}
	for _, base := range []string{"refs/remotes/origin/main", "refs/heads/no-such-base"} {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--base", base, "--tools", tools, "--check"}, &stdout, &stderr)
		out := stdout.String() + stderr.String()
		if code == 0 || strings.Count(out, "\n") != 1 || !strings.Contains(out, "git switch --detach "+other) || strings.Contains(out, id) {
			t.Errorf("base %s: a pushed commit that is not HEAD is not refused in one line that says what to check out, or the text is printed (%d): %q", base, code, out)
		}
	}
}

// TestShapesCountsAPushedTagByItsCommitAndADeletedRefAsNone pushes an annotated tag of HEAD beside a deleted ref,
// which is green, and then an annotated tag of a commit that is not HEAD, which is refused naming that commit.
func TestShapesCountsAPushedTagByItsCommitAndADeletedRefAsNone(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	git(t, dir, "tag", "-a", "-m", "A version", "v1")
	git(t, dir, "tag", "-a", "-m", "An older version", "v0", "main")
	rev := func(name string) string { return strings.TrimSpace(gitIn(t, dir, "rev-parse", name)) }
	zero := strings.Repeat("0", 40)
	entry := func(local, remote, name string) string {
		return local + ":" + remote + ":" + hex.EncodeToString([]byte(name))
	}
	run := func(entries ...string) (int, string) {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + strings.Join(entries, ",")}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	if code, out := run(entry(rev("v1"), zero, "refs/tags/v1"), entry(zero, rev("main"), "refs/heads/gone")); code != 0 {
		t.Errorf("a tag of HEAD beside a deleted ref is red (%d): %q", code, out)
	}
	if code, out := run(entry(rev("v0"), zero, "refs/tags/v0")); code == 0 || !strings.Contains(out, "git switch --detach "+rev("main")) {
		t.Errorf("a tag of another commit than HEAD is not refused by its commit (%d): %q", code, out)
	}
}

// TestShapesPassesOnADetachedHeadAtTheBase is the nightly's checkout: main's head by its sha, no branch, no pushed ref.
// Nothing is published, so it is green; a detached head past the base reads that commit's message as before.
func TestShapesPassesOnADetachedHeadAtTheBase(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	git(t, dir, "switch", "-q", "--detach", "origin/main")
	env := []string{"GITHUB_ACTIONS=true", "GITHUB_EVENT_NAME=schedule"}
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a detached head at the base is red (%d): %s%s", code, stdout.String(), stderr.String())
	}
	git(t, dir, "switch", "-q", "--detach", "fine-branch")
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a detached head past the base, its message clean, is red (%d): %s%s", code, stdout.String(), stderr.String())
	}
}

// TestShapesPassesOnADetachedHeadBehindTheBase is the nightly after a landing: the run's sha is main as it was, and
// the job fetched a main that has moved on, so HEAD is an ancestor of origin/main and holds no commit past it.
func TestShapesPassesOnADetachedHeadBehindTheBase(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	old := strings.TrimSpace(gitIn(t, dir, "rev-parse", "origin/main"))
	git(t, dir, "switch", "-q", "main")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "A landing")
	git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, dir, "switch", "-q", "--detach", old)
	env := []string{"GITHUB_ACTIONS=true", "GITHUB_EVENT_NAME=schedule"}
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a detached head behind the base is red (%d): %s%s", code, stdout.String(), stderr.String())
	}
}

// TestShapesReadsARunsCheckoutOfADispatchedBranch is a run dispatched on a branch: its head by its sha, no branch, no
// pushed ref, and the remote holding the branch. The branch's own commits are read, not left out as held.
func TestShapesReadsARunsCheckoutOfADispatchedBranch(t *testing.T) {
	t.Parallel()
	id := "g" + "12.3"
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	shapesRemote(t, dir)
	git(t, dir, "push", "-q", "origin", "fine-branch")
	git(t, dir, "switch", "-q", "--detach", "fine-branch")
	run := func(mode ...string) (int, string) {
		var stdout, stderr strings.Builder
		code := runShapes(t.Context(), shapesEnv(t, nil), append([]string{"-C", dir, "--tools", tools}, mode...), &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	file := filepath.Join(testenv.TempDir(t), "texts.json")
	code, out := run("--out", file)
	if code != 0 {
		t.Fatalf("a dispatched branch is red (%d): %s", code, out)
	}
	if b, err := os.ReadFile(file); err != nil || !strings.Contains(string(b), "Fine message") {
		t.Errorf("the branch's commit was not read: %v, %s", err, b)
	}
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Note about "+id)
	git(t, dir, "push", "-q", "origin", "HEAD:refs/heads/fine-branch")
	if code, out := run("--check"); code == 0 || !strings.Contains(out, "message") || strings.Contains(out, id) {
		t.Errorf("a dispatched branch's message with a plan id is not red, or the text is printed (%d): %q", code, out)
	}
}

// TestShapesReadsNothingOfMainInARunsCheckout is the nightly on main with a remote to ask: no commit is past the base,
// so the check passes. Where the texts are wanted as a file, the same empty range is red.
func TestShapesReadsNothingOfMainInARunsCheckout(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	shapesRemote(t, dir)
	git(t, dir, "switch", "-q", "--detach", "origin/main")
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("main's checkout is red (%d): %s%s", code, stdout.String(), stderr.String())
	}
	if code := runShapes(t.Context(), shapesEnv(t, nil), []string{"-C", dir, "--out", filepath.Join(testenv.TempDir(t), "texts.json")}, &stdout, &stderr); code == 0 {
		t.Errorf("an empty range written as a file is green")
	}
}

// TestShapesLeavesOutWhatThePushOfADetachedHeadFindsHeld is a push from a detached HEAD: the hook's refs make it a
// push, so a commit the remote holds is not read again.
func TestShapesLeavesOutWhatThePushOfADetachedHeadFindsHeld(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Note about "+"g"+"12.3")
	shapesRemote(t, dir)
	git(t, dir, "push", "-q", "origin", "fine-branch")
	git(t, dir, "switch", "-q", "--detach", "fine-branch")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Fine message")
	head := strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
	env := []string{"HATCH_HOOK_REFS=" + head + ":" + strings.Repeat("0", 40) + ":" + hex.EncodeToString([]byte("refs/heads/next"))}
	var stdout, stderr strings.Builder
	if code := runShapes(t.Context(), shapesEnv(t, env), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr); code != 0 {
		t.Errorf("a push reads a commit the remote holds (%d): %s%s", code, stdout.String(), stderr.String())
	}
}

// TestShapesReadsTheMessageOfAPushedAnnotatedTag pushes an annotated tag whose own message holds a plan id, from a
// checkout whose HEAD and commits are clean: the tag's message is published too, and is red without being printed.
func TestShapesReadsTheMessageOfAPushedAnnotatedTag(t *testing.T) {
	t.Parallel()
	dir, tools := shapesCheckRepo(t, "fine-branch", "Fine message")
	git(t, dir, "tag", "-a", "-m", "Note about "+"g"+"12.3", "v1")
	tag := strings.TrimSpace(gitIn(t, dir, "rev-parse", "v1"))
	ref := hex.EncodeToString([]byte("refs/tags/v1"))
	var stdout, stderr strings.Builder
	code := runShapes(t.Context(), shapesEnv(t, []string{"HATCH_HOOK_REFS=" + tag + ":" + strings.Repeat("0", 40) + ":" + ref}), []string{"-C", dir, "--tools", tools, "--check"}, &stdout, &stderr)
	out := stdout.String() + stderr.String()
	if code == 0 || !strings.Contains(out, "tag") || strings.Contains(out, "g"+"12.3") {
		t.Errorf("the message of a pushed annotated tag is not red, or the text is printed (%d): %q", code, out)
	}
}

// TestShapesReaderEnvDropsANameInAnyCase holds that a variable's name is dropped in whatever case it is set.
func TestShapesReaderEnvDropsANameInAnyCase(t *testing.T) {
	t.Parallel()
	got := shapesReaderEnv([]string{"github_actions=true", "Github_Token=x", "pr_branch=b", "Base_Sha=1", "head_sha=2", "LANG=C"})
	if len(got) != 1 || got[0] != "LANG=C" {
		t.Errorf("a name in another case passes the filter: %q", got)
	}
}

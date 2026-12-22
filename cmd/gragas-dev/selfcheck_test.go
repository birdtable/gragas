package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheSelfCheckIsGreenOnlyOnACheckThatEndedDone: the member's verdict on
// gragas --json check. Exit 0 with an answer that ended done and lists no
// finding is green with the check's sentence; a finding, done or not, an
// answer it cannot read and an exit that is not 0 are red, each saying what
// the check said. Risk: a full tier that passes while gragas's own project
// breaks a rule of its pinned book, as it did with two findings listed.
func TestTheSelfCheckIsGreenOnlyOnACheckThatEndedDone(t *testing.T) {
	t.Parallel()
	for _, miss := range selfCheckMisses(judgeSelfCheck) {
		t.Error(miss)
	}
	t.Run("a judge that takes any ending as green is caught", func(t *testing.T) {
		lenient := func(code int, out, stderr []byte) (string, error) {
			var got selfChecked
			if err := json.Unmarshal(out, &got); err == nil {
				return got.Word, nil
			}
			return judgeSelfCheck(code, out, stderr)
		}
		if len(selfCheckMisses(lenient)) == 0 {
			t.Error("a judge green on any ending passed the table")
		}
	})
}

// TestTheSelfCheckFailsOnEveryKindOfFinding: the check the member runs is
// gragas --json check with --fail-on naming each kind model.ProjectKinds
// lists, once, and nothing else. Risk: a kind left off the list, whose
// findings end the check done and pass the full tier.
func TestTheSelfCheckFailsOnEveryKindOfFinding(t *testing.T) {
	t.Parallel()
	for _, miss := range failOnMisses(selfCheckArgs()) {
		t.Error(miss)
	}
	t.Run("a check that leaves a kind out is caught", func(t *testing.T) {
		short := selfCheckArgs()
		short = short[:len(short)-2]
		if len(failOnMisses(short)) == 0 {
			t.Error("a check with no --fail-on for the last kind passed")
		}
	})
}

// failOnMisses is each way args differs from gragas --json check followed by
// --fail-on <kind> for each kind model.ProjectKinds lists, in its order.
func failOnMisses(args []string) []string {
	want := []string{"--json", "check"}
	for _, k := range model.ProjectKinds() {
		want = append(want, "--fail-on", string(k))
	}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		return []string{fmt.Sprintf("the check runs %q, want %q", args, want)}
	}
	return nil
}

// realDoc is the document gragas --json check writes for a run that ended on
// word: a copy of what coreapi.ProjectDocOf writes (testdata/check, held to it
// by a test in internal/core/api), so the reader is held to the real one.
func realDoc(word model.Word) []byte {
	return testdataDoc(string(word) + ".json")
}

// testdataDoc is one of the documents of testdata/check, by its file name.
func testdataDoc(name string) []byte {
	out, err := os.ReadFile(filepath.Join("testdata", "check", name))
	if err != nil {
		panic(err)
	}
	return out
}

// selfCheckMisses is each way the judge differs from the rule: green only on
// exit 0 with an answer that ended done.
func selfCheckMisses(judge func(int, []byte, []byte) (string, error)) []string {
	var out []string
	said, err := judge(0, realDoc(model.Done), nil)
	if err != nil || said != "done, findings: 0" {
		out = append(out, fmt.Sprintf("a check that ended done: %q, %v; want green with its sentence", said, err))
	}
	for _, c := range []struct {
		name   string
		code   int
		out    string
		stderr string
		want   string
	}{
		{"a finding", 1, string(realDoc(model.Findings)), "", "it ended"},
		{"done with a finding, exit 0", 0, string(testdataDoc("done-finding.json")), "", `"tool-config" "go.cycle.2" ".golangci.yml": "the linter the rule binds is not on"`},
		{"not ready, its answer shown", 3, `{"word":"not ready","findings":[],"not_checked":[{"reason":"no tool"}]}`, "", `"reason":"no tool"`},
		{"done with an exit that is not 0", 1, string(realDoc(model.Done)), "", "exit status 1"},
		{"another word with exit 0", 0, string(realDoc(model.Findings)), "", "it ended"},
		{"an answer it cannot read", 0, `checked`, "", "could not be read"},
		{"no answer, a crash", 2, ``, "panic: boom", "panic: boom"},
	} {
		if _, err := judge(c.code, []byte(c.out), []byte(c.stderr)); err == nil || !strings.Contains(err.Error(), c.want) {
			out = append(out, fmt.Sprintf("%s: %v; want red naming %q", c.name, err, c.want))
		}
	}
	return out
}

// FuzzJudgeSelfCheck: any exit code, answer and stderr gets a verdict and
// never a panic; green is only on exit 0 with an answer that ended done and
// lists no finding.
func FuzzJudgeSelfCheck(f *testing.F) {
	f.Add(0, realDoc(model.Done), []byte(""))
	f.Add(1, realDoc(model.Findings), []byte(""))
	f.Add(0, testdataDoc("done-finding.json"), []byte(""))
	f.Add(2, []byte(``), []byte("panic: boom"))
	f.Fuzz(func(t *testing.T, code int, out, stderr []byte) {
		_, err := judgeSelfCheck(code, out, stderr)
		if err != nil {
			return
		}
		var got selfChecked
		if code != 0 || json.Unmarshal(out, &got) != nil || got.Word != "done" || len(got.Findings) != 0 {
			t.Errorf("exit %d with %q judged green", code, out)
		}
	})
}

// TestARunThatFetchesNamesGitInItsSettings: the settings file of a run that fetches names the git on the
// PATH by its absolute path, as programs.git, and one that does not fetch names none. A fetch whose
// settings name no git ends not ready, which was every leg of the release tier's self-check.
// Risk: the run's own settings file shadowing the account's and leaving the fetch no git.
func TestARunThatFetchesNamesGitInItsSettings(t *testing.T) {
	t.Parallel()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("no git on the PATH: %v", err)
	}
	if git, err = filepath.Abs(git); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		fetches bool
		want    string
	}{
		{"fetches", true, "version: 1\nprograms:\n  git: " + strconv.Quote(git) + "\n"},
		{"does not fetch", false, "version: 1\n"},
	} {
		file := filepath.Join(t.TempDir(), "settings.yaml")
		if err := writeRunSettings(file, c.fetches); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: the settings are %q, want %q", c.name, got, c.want)
		}
	}
}

// The self-check approves every pinned plugin, so off GitHub Actions it runs nothing. The root holds no tools.yaml:
// on GitHub the run goes on and fails there, before it approves anything.
// Risk: a person's machine approving plugins through the full tier.
func TestTheSelfCheckRunsOnGitHubAlone(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, c := range []struct {
		name    string
		environ []string
		want    int
		says    string
	}{
		{"on GitHub it runs", []string{"CI=true", "GITHUB_ACTIONS=true"}, exitFailed, "gragas-dev self-check: "},
		{"off GitHub it is left out", nil, exitDone, "left out"},
		{"CI that is not GitHub is red", []string{"CI=true"}, exitFailed, "nothing held the project"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out, errw strings.Builder
			got := runSelfCheck(t.Context(), c.environ, []string{"-C", root}, &out, &errw)
			if got != c.want || !strings.Contains(errw.String(), c.says) || (c.says != "left out" && strings.Contains(errw.String(), "left out")) {
				t.Errorf("exit %d, stderr %q; want exit %d and %q", got, errw.String(), c.want, c.says)
			}
		})
	}
}

// While plugins/lock.yaml holds the contract 2 bundles and there is no
// plugins/lock.json, the self-check has no plugin this gragas can open: it
// says so on stderr and exits 0, as the preset step does. The change that
// brings the bundles to contract 3 deletes the skip and this test.
func TestTheSelfCheckWaitsForContract3WhenOnlyTheYAMLLockIsHeld(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "lock.yaml"), []byte("version: 1\nplugins: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errw strings.Builder
	if got := runSelfCheck(t.Context(), nil, []string{"-C", root}, &out, &errw); got != exitDone {
		t.Fatalf("exit %d, want %d; stderr %q", got, exitDone, errw.String())
	}
	for _, want := range []string{"plugins/lock.yaml", "contract 2", "plugins/lock.json", "waits for the contract 3 bundles"} {
		if !strings.Contains(errw.String(), want) {
			t.Errorf("stderr %q lacks %q", errw.String(), want)
		}
	}
}

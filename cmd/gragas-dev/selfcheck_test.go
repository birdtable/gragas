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
// gragas --json check. Exit 0 with an answer that ended done is green with the
// check's sentence; a finding, an answer it cannot read and an exit that is
// not 0 are red, each saying what the check said. Risk: a full tier that
// passes while gragas's own project breaks a rule of its pinned book.
func TestTheSelfCheckIsGreenOnlyOnACheckThatEndedDone(t *testing.T) {
	t.Parallel()
	for _, miss := range selfCheckMisses(judgeSelfCheck) {
		t.Error(miss)
	}
	t.Run("a judge that takes any ending as green is caught", func(t *testing.T) {
		lenient := func(code int, out, stderr []byte) (string, error) {
			var got selfChecked
			if err := json.Unmarshal(out, &got); err == nil {
				return got.sentence(), nil
			}
			return judgeSelfCheck(code, out, stderr)
		}
		if len(selfCheckMisses(lenient)) == 0 {
			t.Error("a judge green on any ending passed the table")
		}
	})
}

// realDoc is the document gragas --json check writes for a run that ended on
// word: a copy of what coreapi.ProjectDocOf writes (testdata/check, held to it
// by a test in internal/core/api), so the reader is held to the real one.
func realDoc(word model.Word) []byte {
	out, err := os.ReadFile(filepath.Join("testdata", "check", string(word)+".json"))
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
	if err != nil || said != "done, 0 findings" {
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
// never a panic; green is only on exit 0 with an answer that ended done.
func FuzzJudgeSelfCheck(f *testing.F) {
	f.Add(0, realDoc(model.Done), []byte(""))
	f.Add(1, realDoc(model.Findings), []byte(""))
	f.Add(2, []byte(``), []byte("panic: boom"))
	f.Fuzz(func(t *testing.T, code int, out, stderr []byte) {
		_, err := judgeSelfCheck(code, out, stderr)
		if err == nil && code != 0 {
			t.Errorf("exit %d judged green", code)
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

package project_test

import (
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// ciWords is the words file the product ships, as its reader takes it.
func ciWords(t testing.TB) project.Words {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../host/assets/audit"), "ci_words.json")
	if err != nil {
		t.Fatal(err)
	}
	words, err := project.ParseWords(data)
	if err != nil {
		t.Fatal(err)
	}
	return words
}

// stated is the text testdata/ci-lines.txt states for key, where a line is a
// key, a space and the text as a Go string literal.
func stated(t testing.TB, key string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "ci-lines.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if literal, ok := strings.CutPrefix(line, key+" "); ok {
			text, err := strconv.Unquote(literal)
			if err != nil {
				t.Fatal(err)
			}
			return text
		}
	}
	t.Fatalf("testdata/ci-lines.txt states no %s", key)
	return ""
}

// TestAWordsFileThatCannotBeReadJudgesNothing: with no words, or a file that
// lacks a list, a step that runs its line is not held, and why is said. Risk:
// a CI file read without them is reported to hold nothing, or to hold.
func TestAWordsFileThatCannotBeReadJudgesNothing(t *testing.T) {
	t.Parallel()
	_, err := project.ParseWords([]byte(`{"shell_settings": ["A"]}`))
	if err == nil {
		t.Fatal("a file with one list is read")
	}
	data := workflow("", "", ciTool)
	if got := ciWords(t).ReadCIRun("ci.yml", data, ciTool, "."); !got.Held {
		t.Fatalf("with the words: %+v", got)
	}
	for name, words := range map[string]project.Words{"none": {}, "refused": {Refused: err.Error()}} {
		run := words.ReadCIRun("ci.yml", data, ciTool, ".")
		called := words.ReadCICalls(ciRead(nil), "", "ci.yml", data, ciTool)
		if run.Held || called.Held || !strings.Contains(run.Unread, words.Missing()) || !strings.Contains(called.Why, words.Missing()) || words.Missing() == "" {
			t.Errorf("%s: %+v, %+v", name, run, called)
		}
	}
}

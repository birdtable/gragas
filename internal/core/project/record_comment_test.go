package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestTheRecordHoldsACommentWithNoLineNumber: a comment's line reads back by
// its rule, file and text, two equal ones as two, a tool's comments are marked
// as written apart from its weaker lines, and a comment's line makes neither
// mark by itself.
func TestTheRecordHoldsACommentWithNoLineNumber(t *testing.T) {
	t.Parallel()
	c := project.WeakerLine{Tool: "eslint", Rule: "js.style.1", File: "a.js", Text: "// off"}
	data, err := project.RenderWeakerRecord(project.WeakerRecord{CommentTools: []string{"oxlint", "eslint"}, Comments: []project.WeakerLine{c, c}})
	if err != nil {
		t.Fatal(err)
	}
	line := `{"file":"a.js","format":1,"kind":"comment","rule":"js.style.1","text":"// off","tool":"eslint"}` + "\n"
	want := `{"format":1,"kind":"comment-tool","tool":"eslint"}` + "\n" + `{"format":1,"kind":"comment-tool","tool":"oxlint"}` + "\n" + line + line
	if string(data) != want {
		t.Errorf("written:\n%swant:\n%s", data, want)
	}
	got, err := project.ParseWeakerRecord(recordFile, data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Comments, []project.WeakerLine{c, c}) || !slices.Equal(got.CommentTools, []string{"eslint", "oxlint"}) || len(got.Tools) != 0 || len(got.Lines) != 0 {
		t.Errorf("read back %+v", got)
	}
	bare, err := project.ParseWeakerRecord(recordFile, []byte(line))
	if err != nil || len(bare.CommentTools) != 0 || len(bare.Tools) != 0 || len(bare.Comments) != 1 {
		t.Errorf("a comment with no mark reads as %+v, %v", bare, err)
	}
	for name, raw := range map[string]string{
		"no rule": `{"file":"a.js","format":1,"kind":"comment","rule":"","text":"x","tool":"eslint"}`,
		"no file": `{"file":"","format":1,"kind":"comment","rule":"r","text":"x","tool":"eslint"}`,
		"no text": `{"file":"a.js","format":1,"kind":"comment","rule":"r","text":"","tool":"eslint"}`,
	} {
		if _, err := project.ParseWeakerRecord(recordFile, []byte(raw+"\n")); err == nil {
			t.Errorf("%s is read", name)
		}
	}
}

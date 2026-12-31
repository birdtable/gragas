package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestVerifyHidesCutsAndEscapesWhatOthersWrote: what a tool or the project
// wrote is shown with a listed name hidden, a control as its escape and no
// longer than the bound. Risk: a listed name or a terminal's sequence on the
// screen. Planted failure: verify shows the text as it was written.
func TestVerifyHidesCutsAndEscapesWhatOthersWrote(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	names, err := format.ParseNames([]byte(digest.Hex([]byte(name)) + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("a ", verifyShownMost)
	got := maskedVerify(model.Verify{
		Tools: []model.VerifyTool{{Tool: "lint", Why: long}},
		Rules: []model.VerifyRule{{Rule: model.RuleID(name + ".errors.1"), Why: name, Breaks: []model.VerifyBreak{{Tool: "lint", Files: []string{"first", "x\x1b" + name}, Setting: "s"}}}},
	}, loginsThen(names.Mask))
	if n := len([]rune(got.Tools[0].Why)); n > verifyShownMost+len("...") {
		t.Errorf("the tool's why is %d runes, want %d at most", n, verifyShownMost)
	}
	for what, text := range map[string]string{"the rule's id": string(got.Rules[0].Rule), "the tool's why": got.Tools[0].Why, "the rule's why": got.Rules[0].Why, "the second file": got.Rules[0].Breaks[0].Files[1]} {
		if strings.Contains(text, "zorb") || strings.Contains(text, "\x1b") {
			t.Errorf("%s reads %q", what, text)
		}
	}
}

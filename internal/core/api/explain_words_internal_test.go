package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestExplainKeepsTheRulebooksWordsBeside: the project's words stand where
// the rulebook's did, and what they replace is kept. Planted failures: the
// rulebook's words are lost, or kept for a field the project words not.
func TestExplainKeepsTheRulebooksWordsBeside(t *testing.T) {
	t.Parallel()
	why := &model.Reasoning{Definition: "Because."}
	text := model.RuleText{Statement: "Hold it.", Reasoning: why}
	wordedText(&text, model.PinChange{Sentence: "Keep it."}, strings.ToUpper)
	if text.Statement != "KEEP IT." || text.Rulebook == nil || text.Rulebook.Statement != "Hold it." || text.Reasoning != why || text.Rulebook.Reasoning != nil {
		t.Errorf("a sentence gives %+v, beside %+v", text, text.Rulebook)
	}
	text = model.RuleText{Statement: "Hold it.", Reasoning: why}
	wordedText(&text, model.PinChange{ReasonText: "Ours."}, asIs)
	if text.Statement != "Hold it." || text.Reasoning.Definition != "Ours." || text.Rulebook.Reasoning != why || text.Rulebook.Statement != "" {
		t.Errorf("a reasoning gives %+v, beside %+v", text, text.Rulebook)
	}
	text = model.RuleText{Statement: "Hold it."}
	if wordedText(&text, model.PinChange{}, asIs); text.Rulebook != nil {
		t.Errorf("no words give %+v", text.Rulebook)
	}
}

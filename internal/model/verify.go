package model

import "slices"

// Verify is what a verify of a project came to: the answer for each rule that
// has a binding, and how each tool of those bindings was run.
type Verify struct {
	Tools []VerifyTool `json:"tools"`
	Rules []VerifyRule `json:"rules"`
	// Claims are the answers for the claims that have a command.
	Claims []VerifyClaim `json:"claims,omitempty"`
}

// VerifyTool is one tool of a verify: the version and the level it was run at,
// or why it is not ready.
type VerifyTool struct {
	Tool    string `json:"tool"`
	Version string `json:"version,omitempty"`
	Level   Level  `json:"level,omitempty"`
	Why     string `json:"not_ready,omitempty"`
}

// The three answers a verify gives for a rule.
const (
	VerifyHolds      = "holds"
	VerifyNotHolding = "doesn't hold"
	VerifyNotChecked = "not checked"
)

// VerifyRule is the answer for one rule. Breaks are set on "doesn't hold" and
// Why on "not checked". Unrun is that a tool was to judge it and did not.
type VerifyRule struct {
	Rule   RuleID        `json:"rule"`
	Answer string        `json:"answer"`
	Breaks []VerifyBreak `json:"breaks,omitempty"`
	Why    string        `json:"why,omitempty"`
	Unrun  bool          `json:"-"`
}

// The answers a verify gives for a claim with a command, beside
// VerifyNotChecked.
const (
	ClaimProven    = "proven"
	ClaimNotProven = "claimed"
)

// VerifyClaim is the answer for one claim that has a command: the rule, the
// tool and that tool's rule the claim names, and Why on any answer but
// "proven". Unrun is that the command was to run and did not.
type VerifyClaim struct {
	Rule     RuleID `json:"rule"`
	Tool     string `json:"tool"`
	ToolRule string `json:"tool_rule"`
	Answer   string `json:"answer"`
	Why      string `json:"why,omitempty"`
	Unrun    bool   `json:"-"`
}

// VerifyBreak is a binding whose example pair the project's own config did not
// judge as the rulebook says: the tool, every file of the project's config the
// run gave it, none where the project has none for it, and the setting. Which of
// several files holds the setting is not told.
type VerifyBreak struct {
	Tool    string   `json:"tool"`
	Files   []string `json:"files,omitempty"`
	Setting string   `json:"setting"`
}

// Word is the closing word of the verify: findings where a rule doesn't hold,
// else not ready where a tool that was to judge one could not, else done.
func (v Verify) Word() Word {
	switch {
	case slices.ContainsFunc(v.Rules, func(r VerifyRule) bool { return r.Answer == VerifyNotHolding }),
		slices.ContainsFunc(v.Claims, func(c VerifyClaim) bool { return c.Answer == ClaimNotProven }):
		return Findings
	case slices.ContainsFunc(v.Rules, func(r VerifyRule) bool { return r.Unrun }),
		slices.ContainsFunc(v.Claims, func(c VerifyClaim) bool { return c.Unrun }),
		slices.ContainsFunc(v.Tools, func(t VerifyTool) bool { return t.Why != "" }):
		return NotReady
	}
	return Done
}

// Count is how many rules got answer.
func (v Verify) Count(answer string) int {
	n := 0
	for _, r := range v.Rules {
		if r.Answer == answer {
			n++
		}
	}
	return n
}

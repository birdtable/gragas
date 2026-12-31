package model

// What explain says in a rulebook (docs/spec.md S37): a rule, or a tool entry,
// by the bindings, presets and standing behind it. Types only (A4); the core
// builds them and the command draws them.

// ExplainedBinding is one binding of an explained rule.
type ExplainedBinding struct {
	// Tool, Target and Key name the tool entry. Display only.
	Tool   string     `json:"tool"`
	Target TargetType `json:"target"`
	Key    string     `json:"key"`
	// Value is the value the binding sets, nil for none. Display only.
	Value any `json:"value,omitempty"`
	// Severity, Rung and RunPoint are what the binding says. Display only.
	Severity Severity `json:"severity"`
	Rung     Rung     `json:"rung"`
	RunPoint RunPoint `json:"run_point"`
	// Proof is the truth the proof grid gives the binding across its tool
	// versions. A binding the grid holds nothing of reads not run below
	// rung 6, and reviewed at rung 6 with a pair. Display only.
	Proof Truth `json:"proof"`
	// Cells are the grid's cells of the binding, in the grid's order: what
	// made Proof. None for a binding the grid holds no cell of. Display only.
	Cells []ExplainedCell `json:"cells,omitempty"`
	// Untested are the versions of the binding's tool that the tested set
	// names and no cell of it has, in the tested set's order: each reads as
	// not run (S32). Display only.
	Untested []string `json:"untested,omitempty"`
	// OutsideTested is a tested set that names no version of the binding's
	// tool: the binding reads not run, its tool outside the set, whatever its
	// cells (fail closed). Display only.
	OutsideTested bool `json:"outside_tested,omitempty"`
	// Computed is a binding whose answer gragas computes: no pair of it is
	// run, so it reads not run, whatever the tested set names. Display only.
	Computed bool `json:"computed,omitempty"`
	// Preset is the preset file the entry is written to, "" where the binding
	// is not shipped. Display only.
	Preset string `json:"preset,omitempty"`
}

// ExplainedCell is one cell of the proof grid as explain tells it: the
// result of a binding under one tool version. Display only.
type ExplainedCell struct {
	ToolVersion string   `json:"tool_version"`
	Result      Truth    `json:"result"`
	Rung        int      `json:"rung"`
	Level       RunLevel `json:"level"`
	// Reason is why the cell was not run, or, on any result, why its age was
	// not compared; "" otherwise.
	Reason Reason `json:"reason,omitempty"`
}

// ExplainedRule is one rule as explain tells it.
type ExplainedRule struct {
	// Rule is the rule's id as the rulebook holds it now. Decides.
	Rule RuleID `json:"rule"`
	// Status is the status people typed. Display only.
	Status Status `json:"status"`
	// NoTool is why no tool can judge the rule, "" where it does not say.
	// Display only.
	NoTool string `json:"no_tool,omitempty"`
	// Standing and Marks are the derived standing. Display only.
	Standing Standing `json:"standing"`
	Marks    []Mark   `json:"marks"`
	// Bindings are the rule's bindings, in order. Display only.
	Bindings []ExplainedBinding `json:"bindings"`
	// Page and Explorer are the rule's links where the identity gives a base
	// address, "" otherwise (S72). Display only.
	Page     string `json:"page,omitempty"`
	Explorer string `json:"explorer,omitempty"`
	// Demoted is the reason of the last demote of a proposed rule, as the
	// command of its history line holds it; "" for a rule never demoted, or
	// not proposed now. Display only.
	Demoted string `json:"demoted,omitempty"`
	// Asked is the id or alias this rule was asked by, where several ids were
	// asked in one call; "" otherwise. Display only.
	Asked string `json:"asked,omitempty"`
	// Rulebooks are the rulebooks of the pin that have the rule, in the pin's
	// order, where the pin lists several; nil otherwise. Display only.
	Rulebooks []string `json:"rulebooks,omitempty"`
	// Base are the rulebook the rule comes from, where that is a base, and
	// what each rulebook on the way changed of it. Display only.
	Base []string `json:"base,omitempty"`
}

// Explained is the answer to one explain: the rules that hold what was asked.
type Explained struct {
	// Asked is what was typed: a rule id or alias, or a tool and an entry.
	Asked string `json:"asked"`
	// Alias is the id the rule had when the asked one is an old id of it, "".
	// Display only.
	Alias RuleID `json:"alias,omitempty"`
	// Tool and Entry are set for the entry form. Display only.
	Tool  string `json:"tool,omitempty"`
	Entry string `json:"entry,omitempty"`
	// Rules are the rules asked about, or that hold the entry asked about.
	Rules []ExplainedRule `json:"rules"`
	// Unmapped says the entry asked about is held by no rule.
	Unmapped bool `json:"unmapped"`
	// LeftOut says, for each rule asked that a rulebook on the way left out,
	// which one and why. Display only.
	LeftOut []string `json:"left_out,omitempty"`
}

// ResolveReport is the effective rulebook of a chain as resolve lists it.
type ResolveReport struct {
	// Dir is the folder of the rulebook below the root. Display only.
	Dir string `json:"dir"`
	// Resolved is the chain with provenance. Decides.
	Resolved Resolved `json:"resolved"`
}

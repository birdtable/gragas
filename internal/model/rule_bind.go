package model

// BindStoredRule is the request of bind: one rule and the binding it gets.
type BindStoredRule struct {
	ID      RuleID
	Binding Binding
	// Bad and Good are the paths typed of the examples the pair is made of,
	// both empty for a binding that names a pair the rule has.
	Bad, Good string
}

package model

// The values of gragas fix: what it offers over the findings of a rulebook, and
// what a person picks from it. Each correction is one plan function the book
// has already; fix folds the picked ones into one plan.

// Correction is one way fix mends a finding: the name a pick gives it.
type Correction string

const (
	// CorrectRenumber gives the later of two rules that took one id the next
	// number its concern never held (rule renumber).
	CorrectRenumber Correction = "renumber"
	// CorrectCite cites a source the book holds (rule edit --cite).
	CorrectCite Correction = "cite"
	// CorrectConfirm moves an overdue review-by on (rule confirm).
	CorrectConfirm Correction = "confirm"
	// CorrectOwner names the rule's owner (rule edit --rule-owner).
	CorrectOwner Correction = "owner"
)

// Field is the field of the rule the correction sets: two picks that set one
// field of one rule are one too many.
func (c Correction) Field() string {
	switch c {
	case CorrectRenumber:
		return "id"
	case CorrectCite:
		return "sources"
	case CorrectConfirm:
		return "review_by"
	case CorrectOwner:
		return "owner"
	}
	return string(c)
}

// FixOffer is one correction fix offers for one rule.
type FixOffer struct {
	Rule       RuleID     `json:"rule"`
	Correction Correction `json:"correction"`
	// Why is the finding, in words.
	Why string `json:"why"`
	// Does says what the correction does.
	Does string `json:"does"`
	// Values are what a pick may give it, "" for a correction that takes no
	// value and nil for one that takes any (an owner).
	Values []string `json:"values,omitempty"`
	// Takes names the value the pick gives, "" for none: "<source slug>".
	Takes string `json:"takes,omitempty"`
}

// Pick is the pick that takes the offer, with value as its value.
func (o FixOffer) Pick(value string) string {
	s := string(o.Rule) + ":" + string(o.Correction)
	if value != "" {
		s += "=" + value
	}
	return s
}

// FixUnoffered is a finding fix offers no correction for, with the command
// that mends it by hand.
type FixUnoffered struct {
	What string `json:"what"`
	Fix  string `json:"fix"`
}

// FixMenu is what fix offers over one book, as of one day.
type FixMenu struct {
	Offers    []FixOffer     `json:"offers"`
	Unoffered []FixUnoffered `json:"unoffered"`
}

// FixPick is one correction picked: the rule, the correction and its value.
type FixPick struct {
	Rule       RuleID
	Correction Correction
	Value      string
	// Files are the paths the correction's plan writes to.
	Files PlanFiles
}

// FixRequest is the request of fix: the picks, in the order given, and the
// decision a renumber stands on.
type FixRequest struct {
	Picks []FixPick
	Why   Why
}

package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/birdtable/gragas/internal/model"
)

// The rule line: a rule whole, as one line of
// <layer>/<part>/rules/<concern>.jsonl holds it. A line's keys stand in the
// order of these fields, at every level, and a key with nothing to hold is left
// out. What a person wrote free (a value, the options) is kept as its bytes, so
// a line read and written again is the same bytes.

// ruleLine is one rule's line.
type ruleLine struct {
	ID         model.RuleID    `json:"id"`
	Statement  string          `json:"statement"`
	Strength   model.Strength  `json:"strength"`
	Status     model.Status    `json:"status"`
	ReplacedBy model.RuleID    `json:"replaced_by,omitzero"`
	ReviewBy   string          `json:"review_by,omitzero"`
	ZeroBy     string          `json:"zero_by,omitzero"`
	Origin     model.Origin    `json:"origin,omitzero"`
	Files      []string        `json:"files,omitzero"`
	Scopes     []string        `json:"scopes,omitzero"`
	Tags       []string        `json:"tags,omitzero"`
	Reasoning  *lineReasoning  `json:"reasoning,omitzero"`
	Sources    []lineSource    `json:"sources,omitzero"`
	Relations  json.RawMessage `json:"relations,omitzero"`
	Exemptions []lineExemption `json:"exemptions,omitzero"`
	Pairs      []linePair      `json:"pairs,omitzero"`
	Bindings   []lineBinding   `json:"bindings,omitzero"`
}

// lineReasoning is why a rule is there.
type lineReasoning struct {
	Definition string   `json:"definition,omitzero"`
	Pros       []string `json:"pros,omitzero"`
	Cons       []string `json:"cons,omitzero"`
	Decision   string   `json:"decision,omitzero"`
}

// lineSource is one source a rule cites.
type lineSource struct {
	Ref   string `json:"ref"`
	Where string `json:"where,omitzero"`
	Says  string `json:"says,omitzero"`
	Backs string `json:"backs,omitzero"`
}

// lineExemption is what a rule does not hold over, and why.
type lineExemption struct {
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

// linePair is one example pair of a rule.
type linePair struct {
	Number int    `json:"number"`
	Target string `json:"target,omitzero"`
}

// lineBinding is one tool's entry that holds a rule.
type lineBinding struct {
	Tool     string          `json:"tool"`
	Target   string          `json:"target"`
	Entry    string          `json:"entry"`
	Value    json.RawMessage `json:"value,omitzero"`
	Severity string          `json:"severity"`
	Rung     int             `json:"rung"`
	RunPoint string          `json:"run_point"`
	Pair     int             `json:"pair,omitzero"`
	PairPath string          `json:"pair_path,omitzero"`
	Reason   string          `json:"reason,omitzero"`
	Misses   string          `json:"misses,omitzero"`
	Fills    json.RawMessage `json:"fills,omitzero"`
	Options  json.RawMessage `json:"options,omitzero"`
	Remedy   string          `json:"remedy,omitzero"`
	Tightens string          `json:"tightens,omitzero"`
	Checker  string          `json:"checker,omitzero"`
	Owner    json.RawMessage `json:"owner,omitzero"`
}

// readRuleLine is the rule of one line. A key no field holds is refused, so
// that a line written again never loses one.
func readRuleLine(line []byte) (ruleLine, error) {
	var r ruleLine
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return ruleLine{}, fmt.Errorf("read the rule line: %w", err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return ruleLine{}, errors.New("read the rule line: it holds more than one value")
	}
	return r, nil
}

// writeRuleLine is r's line, its newline with it. The store's other tables are
// written with their keys sorted; a rule line's keys stand in the order of its
// fields.
func writeRuleLine(r ruleLine) ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(r); err != nil {
		return nil, fmt.Errorf("write the rule line: %w", err)
	}
	return out.Bytes(), nil
}

package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The rule line: a rule whole, as one line of
// <layer>/<part>/rules/<concern>.jsonl holds it. A line's keys stand in the
// order of these fields, at every level, and a key with nothing to hold is left
// out. What a person wrote free (a value, the options) is kept as its bytes, so
// a line read and written again is the same bytes.

// ruleLine is one rule's line.
type ruleLine struct {
	ID         model.RuleID    `json:"id"`
	Aliases    []model.RuleID  `json:"aliases,omitzero"`
	Statement  string          `json:"statement"`
	Strength   model.Strength  `json:"strength,omitzero"`
	Status     model.Status    `json:"status,omitzero"`
	ReplacedBy model.RuleID    `json:"replaced_by,omitzero"`
	Replaces   *model.Replaces `json:"replaces,omitzero"`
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
	// From and Level are what a release over a base writes: the rulebook the
	// rule was written in, and the level a rulebook on a base gave it.
	From  string         `json:"from,omitzero"`
	Level model.Loudness `json:"level,omitzero"`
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
	NoTool   string          `json:"no_tool,omitzero"`
	Fills    json.RawMessage `json:"fills,omitzero"`
	ShownBy  json.RawMessage `json:"shown_by,omitzero"`
	Options  json.RawMessage `json:"options,omitzero"`
	Remedy   string          `json:"remedy,omitzero"`
	Tightens string          `json:"tightens,omitzero"`
	Checker  string          `json:"checker,omitzero"`
	Owner    json.RawMessage `json:"owner,omitzero"`
}

// readRuleLine is the rule of one line. A key no field holds, a key named
// twice and a key in another letter case are refused, so that nothing a line
// says is dropped and a line written again never loses a key. With an error
// the rule holds what was read before it, for the caller to name it by.
func readRuleLine(line []byte) (ruleLine, error) {
	var r ruleLine
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("read the rule line: %w", err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return r, errors.New("read the rule line: it holds more than one value")
	}
	v, err := canon.Decode(line)
	if _, ok := v.(canon.Object); err == nil && !ok {
		err = errors.New("it is no JSON object")
	}
	if err == nil {
		err = exactKeys(v)
	}
	if err != nil {
		return r, fmt.Errorf("read the rule line: %w", err)
	}
	return r, nil
}

// exactKeys refuses a key of v in another letter case than its field's, which
// encoding/json takes for the field: every field of a line is named in lower
// case. A field of free text takes any key.
func exactKeys(v canon.Value) error {
	switch x := v.(type) {
	case canon.Array:
		for _, e := range x {
			if err := exactKeys(e); err != nil {
				return err
			}
		}
	case canon.Object:
		for k, e := range x {
			if strings.Trim(k, "abcdefghijklmnopqrstuvwxyz_") != "" {
				return fmt.Errorf("unknown field %q", k)
			}
			switch k {
			case "relations", "value", "fills", "options", "owner", "shown_by":
				continue
			}
			if err := exactKeys(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// readRuleLines holds each line a load hands the store to readRuleLine: the
// store drops a key no column takes and keeps one of two, without a word, and
// takes some lines that are no JSON the same way. Only an empty line is passed
// over. A line is named by its rule file and its number in it, and by its rule
// where the id reads. An old id used twice is refused here by name: the store
// would refuse the row with no word of which it is.
func readRuleLines(files []model.StoreFile) error {
	holder := map[model.RuleID]model.RuleID{}
	for _, f := range files {
		if f.Name != format.RuleLinesFile {
			continue
		}
		n := 0
		for line := range bytes.SplitSeq(f.Data, []byte("\n")) {
			n++
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			r, err := readRuleLine(line)
			if err == nil {
				err = takeOldIDs(holder, r)
			}
			if err != nil {
				named := ""
				if r.ID != "" {
					named = ", rule " + string(r.ID)
				}
				file, at := f.Place(n)
				return fmt.Errorf("%w: rule line %d of %s%s: %w", port.ErrRulebookRefused, at, file, named, err)
			}
		}
	}
	return nil
}

// takeOldIDs adds r's old ids to holder, which gives the rule that holds each.
func takeOldIDs(holder map[model.RuleID]model.RuleID, r ruleLine) error {
	for _, old := range r.Aliases {
		switch first, taken := holder[old]; {
		case taken && first == r.ID:
			return fmt.Errorf("%s is listed twice in the aliases of %s", old, r.ID)
		case taken:
			return fmt.Errorf("%s is an old id of %s and of %s: an id is used once, so leave it on one of them", old, first, r.ID)
		}
		holder[old] = r.ID
	}
	return nil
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

// lineForm says whether line, of the file name under the rulebook's folder,
// stands in another form than gragas writes it in, and gives that form. A rule
// file's line has its keys in the order of its fields, any other table's has
// them sorted. A form that would drop something the line says is not given. A
// rule line the reader refuses is the load's to say, and is left as it is.
func lineForm(name string, line []byte) (form []byte, edited bool) {
	if !format.RuleFile("", name) {
		if !handEdited(line) {
			return nil, false
		}
		written, err := jsonl.Marshal(json.RawMessage(bytes.TrimSuffix(line, []byte("\n"))))
		if err != nil {
			return nil, true
		}
		if changesNumber(line, written) {
			return nil, true
		}
		return written, true
	}
	r, err := readRuleLine(line)
	if err != nil {
		return nil, false
	}
	written, err := writeRuleLine(r)
	if err != nil || bytes.Equal(written, line) {
		return nil, false
	}
	was, err := jsonValue(string(line))
	if err != nil {
		return nil, true
	}
	is, err := jsonValue(string(written))
	if err != nil || !keeps(was, is) {
		return nil, true
	}
	return written, true
}

// keeps is whether is says all that was says. A key with nothing to hold may be
// left out, as writeRuleLine leaves it.
func keeps(was, is any) bool {
	switch w := was.(type) {
	case map[string]any:
		m, ok := is.(map[string]any)
		if !ok && is != nil {
			return false
		}
		for k, v := range w {
			if !keeps(v, m[k]) {
				return false
			}
		}
		return true
	case []any:
		a, ok := is.([]any)
		return (ok || is == nil) && slices.EqualFunc(w, a, keeps)
	}
	if is == nil {
		return was == nil || was == "" || was == false
	}
	return was == is
}

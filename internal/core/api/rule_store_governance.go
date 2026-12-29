package coreapi

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PlanDecisionGovern plans a change of one field of the governance, on a
// decision the rulebook holds: the field in rulebook.json and the entry of
// history.jsonl that the gate takes the change by.
func PlanDecisionGovern(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.GovernRulebook) (*model.RuleStorePlan, error) {
	if err := eachOneLine([]optionWord{{"--decision", req.Decision}, {"--setting", req.Field}}); err != nil {
		return nil, err
	}
	if strings.ContainsAny(req.Value, "\r\n") {
		return nil, &model.RuleRefused{Msg: "the value is on one line", Hint: "give it as --new-value"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	var fields []string
	for _, f := range release.GovernanceFields(model.Governance{}) {
		fields = append(fields, f.Name)
	}
	if !slices.Contains(fields, req.Field) {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("%q is no field of the governance", req.Field)), Hint: "give --setting " + strings.Join(fields, ", ")}
	}
	held, err := b.slugs(decisionsFile, "decision_id")
	if err != nil {
		return nil, err
	}
	if !slices.Contains(held, req.Decision) {
		return nil, &model.RuleRefused{Msg: textSaid(b.names, fmt.Sprintf("the rulebook holds no decision %s", req.Decision)), Hint: "record it first: " + newDecision}
	}
	at := below(b.dir, format.RulebookFile)
	old, err := p.Tree.Read(b.root, at)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", format.RulebookFile, err)
	}
	row, err := rulebookObject(old)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", format.RulebookFile, err)
	}
	was, wasLine, err := governanceValue(row, req.Field)
	if err != nil {
		return nil, err
	}
	if err := setGovernance(row, req.Field, req.Value); err != nil {
		return nil, maskErr(b.names, err)
	}
	is, isLine, err := governanceValue(row, req.Field)
	if err != nil {
		return nil, err
	}
	if was == is {
		return nil, &model.RuleRefused{Msg: "governance." + req.Field + " is that already", Hint: "give another --new-value"}
	}
	fresh, err := canon.Encode(row, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", format.RulebookFile, err)
	}
	return b.plan(ctx, p, ruleChange{
		argv:    []string{"gragas", "decision", "govern", "--decision", req.Decision, "--setting", req.Field, "--new-value", req.Value},
		summary: "change governance." + req.Field,
		entry: model.HistoryEntry{
			Kind: "govern", Entity: release.GovernanceEntity + req.Field, Decision: req.Decision,
			Changed: []model.FieldChange{{Field: req.Field, Before: model.Digest(digest.Prefixed([]byte(was))), After: model.Digest(digest.Prefixed([]byte(is)))}},
		},
		writes: []model.RuleWrite{{Path: at, Data: fresh, Before: digestOrNone(old)}},
		moved:  []movedLine{{file: format.RulebookFile, was: wasLine, is: isLine}},
	})
}

// governanceValue is field of the governance row states, as the gate reads it
// (release.GovernanceFields), and the row on one line.
func governanceValue(row canon.Object, field string) (string, []byte, error) {
	data, err := canon.Encode(row, canon.Document)
	if err != nil {
		return "", nil, fmt.Errorf("write %s: %w", format.RulebookFile, err)
	}
	line := oneRowLine(data)
	var held struct {
		Contribution          model.Contribution `json:"contribution"`
		CheckerSecondReviewer bool               `json:"checker_second_reviewer"`
		CheckerProof          model.ProofLevel   `json:"checker_proof"`
		DecisionRequired      bool               `json:"decision_required"`
		TrialReleases         int                `json:"trial_releases"`
		ReviewDays            int                `json:"review_days"`
		Owners                []struct {
			ID         string `json:"owner_id"`
			Publishers bool   `json:"checker_publishers"`
		} `json:"owners"`
	}
	if err := jsonl.NewReader(bytes.NewReader(line)).Next(&held); err != nil {
		return "", nil, fmt.Errorf("%s: %w", format.RulebookFile, err)
	}
	g := model.Governance{
		Contribution: held.Contribution, CheckerSecondReviewer: held.CheckerSecondReviewer, CheckerProof: held.CheckerProof,
		DecisionRequired: held.DecisionRequired, TrialReleases: held.TrialReleases, ReviewDays: held.ReviewDays,
	}
	for _, o := range held.Owners {
		if o.Publishers {
			g.CheckerPublishers = append(g.CheckerPublishers, o.ID)
		}
	}
	slices.Sort(g.CheckerPublishers)
	for _, f := range release.GovernanceFields(g) {
		if f.Name == field {
			return f.Value, line, nil
		}
	}
	return "", nil, fmt.Errorf("%q is no field of the governance", field)
}

// oneRowLine is the one row of data, a document, on one line. No string of it
// holds a line end, so each one is layout.
func oneRowLine(data []byte) []byte {
	return append(bytes.ReplaceAll(bytes.TrimSpace(data), []byte("\n"), []byte(" ")), '\n')
}

// setGovernance sets field of the governance in row, the one row of
// rulebook.json, to value. The publishers of checker code are the owners
// value names, between commas; each other owner is none.
func setGovernance(row canon.Object, field, value string) error {
	switch field {
	case "checker_publishers":
		if !setPublishers(row, value) {
			return noGovernanceValue(field, value, "give --new-value the owners of "+format.RulebookFile+", between commas")
		}
	case "checker_second_reviewer", "decision_required":
		if value != "true" && value != "false" {
			return noGovernanceValue(field, value, "give --new-value true or false")
		}
		row[field] = canon.Bool(value == "true")
	case "trial_releases", "review_days":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return noGovernanceValue(field, value, "give --new-value a whole number")
		}
		row[field] = canon.Int(n)
	default:
		if value == "" {
			row[field] = canon.Null{}
		} else {
			row[field] = canon.String(value)
		}
	}
	return nil
}

// noGovernanceValue refuses value as a value of field.
func noGovernanceValue(field, value, hint string) error {
	return &model.RuleRefused{Msg: fmt.Sprintf("%q is no value of governance.%s", value, field), Hint: hint}
}

// setPublishers marks in row the owners value names, between commas, as the
// publishers of checker code. It is false for a name that is no owner's.
func setPublishers(row canon.Object, value string) bool {
	var named []string
	if value != "" {
		named = strings.Split(value, ",")
	}
	// governanceValue has read owners as rows, so a row without them has none
	owners, ok := row["owners"].(canon.Array)
	if !ok {
		return value == ""
	}
	var held []string
	for _, v := range owners {
		o, isRow := v.(canon.Object)
		id, isID := o["owner_id"].(canon.String)
		if !isRow || !isID {
			continue
		}
		held = append(held, string(id))
		o["checker_publishers"] = canon.Bool(slices.Contains(named, string(id)))
	}
	return !slices.ContainsFunc(named, func(n string) bool { return !slices.Contains(held, n) })
}

// besideGovernance are the files head holds another way than at does, but for those a
// change of the governance writes in the rulebook at dir: its identity,
// decisions.jsonl and history.jsonl. A submodule is in neither tree.
func besideGovernance(at, head *revTree, dir string, tables bool) []string {
	identity := "rulebook.yaml"
	if tables {
		identity = format.RulebookFile
	}
	own := []string{join(dir, identity), join(dir, decisionsFile), join(dir, format.HistoryFile)}
	var out []string
	for _, p := range slices.Concat(at.paths(), head.paths()) {
		was, held := at.files[p]
		is, holds := head.files[p]
		if (held != holds || was.Object != is.Object || was.Exec != is.Exec || was.Link != is.Link) && !slices.Contains(own, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// withWrite is data as the write w would leave it.
func withWrite(data []byte, w model.RuleWrite) []byte {
	if !w.Append {
		return w.Data
	}
	whole := bytes.Clone(data)
	if len(whole) > 0 && !bytes.HasSuffix(whole, []byte("\n")) {
		whole = append(whole, '\n')
	}
	return append(whole, w.Data...)
}

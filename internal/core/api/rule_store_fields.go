package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// What a rule command's entry records of a rule: the lifecycle fields, the
// owner among them, and the words by their digests.

const (
	ruleStoreRuleTags = "rule_tags.jsonl"
	ruleStoreTags     = "tags.jsonl"
	// ownerDimension is the dimension whose tag says who answers for a rule,
	// and ownerTag what that tag's name starts with.
	ownerDimension = format.OwnerDimension
	ownerTag       = ownerDimension + "."
)

// lifecycleOfRow is the whole lifecycle of a rule as its row and its owner
// give it.
func lifecycleOfRow(r model.StoredRule, owner string) model.Lifecycle {
	l := model.Lifecycle{Status: r.Status, Owner: owner}
	if r.ReviewBy != nil {
		l.ReviewBy = *r.ReviewBy
	}
	if r.ZeroBy != nil {
		l.ZeroBy = *r.ZeroBy
	}
	if r.ReplacedBy != nil {
		l.ReplacedBy = *r.ReplacedBy
	}
	return l
}

// changedWords are the words of a rule that moved, in the order of their names.
func changedWords(was, now model.StoredRule) []model.FieldChange {
	var out []model.FieldChange
	of := func(v string) model.Digest {
		if v == "" {
			return ""
		}
		return model.Digest(digest.Prefixed([]byte(v)))
	}
	for _, f := range []struct{ field, was, now string }{
		{"statement", was.Statement, now.Statement},
		{"strength", string(was.Strength), string(now.Strength)},
	} {
		if f.was != f.now {
			out = append(out, model.FieldChange{Field: f.field, Before: of(f.was), After: of(f.now)})
		}
	}
	return out
}

type ruleTagRow struct {
	RuleID model.RuleID `json:"rule_id"`
	TagID  string       `json:"tag_id"`
}

// ownerTags are the ids of the tags of dimension owner.
func (b *ruleStoreBook) ownerTags() (map[string]bool, error) {
	out := map[string]bool{}
	r := jsonl.NewReader(bytes.NewReader(b.files[ruleStoreTags]))
	for {
		row := map[string]any{}
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ruleStoreTags, err)
		}
		if id, ok := row["tag_id"].(string); ok && row["dimension_id"] == ownerDimension {
			out[id] = true
		}
	}
}

// ownerOf is who answers for the rule: the name in its owner tag, "" when it
// has none, the names joined by commas when it has several.
func (b *ruleStoreBook) ownerOf(id model.RuleID) (string, error) {
	owners, err := b.ownerTags()
	if err != nil {
		return "", err
	}
	var names []string
	r := jsonl.NewReader(bytes.NewReader(b.files[ruleStoreRuleTags]))
	for {
		var row ruleTagRow
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			slices.Sort(names)
			return strings.Join(names, ","), nil
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", ruleStoreRuleTags, err)
		}
		if row.RuleID == id && owners[row.TagID] {
			names = append(names, strings.TrimPrefix(row.TagID, ownerTag))
		}
	}
}

// retag is rule_tags.jsonl with the rule's owner tags replaced by the tag of
// name, or taken away when name is "". The tag itself is a row a person writes.
func (b *ruleStoreBook) retag(id model.RuleID, name string) (model.RuleWrite, error) {
	owners, err := b.ownerTags()
	if err != nil {
		return model.RuleWrite{}, err
	}
	if name != "" && !owners[ownerTag+name] {
		return model.RuleWrite{}, &model.RuleRefused{Msg: fmt.Sprintf("there is no owner tag %s%s", ownerTag, name), Hint: "add it to tags.jsonl with dimension_id owner, then run this again"}
	}
	var fresh []byte
	if name != "" {
		if fresh, err = jsonl.Marshal(ruleTagRow{id, ownerTag + name}); err != nil {
			return model.RuleWrite{}, fmt.Errorf("write the owner's line: %w", err)
		}
	}
	was := b.files[ruleStoreRuleTags]
	var out []byte
	for i, line := range bytes.SplitAfter(was, []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			var row ruleTagRow
			if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
				return model.RuleWrite{}, fmt.Errorf("%s line %d: %w", ruleStoreRuleTags, i+1, err)
			}
			if row.RuleID == id && owners[row.TagID] {
				out, fresh = append(out, fresh...), nil // the new tag takes the old one's place
				continue
			}
		}
		out = append(out, line...)
	}
	if len(fresh) > 0 && len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	return model.RuleWrite{Path: below(b.dir, ruleStoreRuleTags), Data: append(out, fresh...), Before: digestOrNone(was)}, nil
}

// editRow puts the words and dates an edit asks for on the rule's row, and
// adds each flag to the command's words. The owner is not a field of the row.
func editRow(r *model.StoredRule, req *model.EditStoredRule, cmd *string) error {
	if req.Statement != nil {
		if strings.TrimSpace(*req.Statement) == "" || strings.ContainsAny(*req.Statement, "\r\n") {
			return &model.RuleRefused{Msg: "the statement is one sentence on one line", Hint: "give it as --statement"}
		}
		r.Statement = *req.Statement
		*cmd += " --statement " + strconv.Quote(*req.Statement)
	}
	if req.Strength != nil {
		if !validStrength(*req.Strength) {
			return &model.RuleRefused{Msg: fmt.Sprintf("the strength %q is not must, should or may", *req.Strength), Hint: "give --strength must, should or may"}
		}
		r.Strength = *req.Strength
		*cmd += " --strength " + string(*req.Strength)
	}
	if req.Owner != nil {
		*cmd += " --rule-owner " + commandWord(*req.Owner)
	}
	return editDates(r, req, cmd)
}

// editDates puts the two dates an edit asks for on the rule's row.
func editDates(r *model.StoredRule, req *model.EditStoredRule, cmd *string) error {
	for _, d := range []struct {
		flag     string
		give, to **string
	}{{"--review-by", &req.ReviewBy, &r.ReviewBy}, {"--zero-by", &req.ZeroBy, &r.ZeroBy}} {
		if *d.give == nil {
			continue
		}
		v := **d.give
		*cmd += " " + d.flag + " " + commandWord(v)
		if v == "" {
			*d.to = nil
			continue
		}
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return &model.RuleRefused{Msg: fmt.Sprintf("%q is not a day", v), Hint: "give " + d.flag + " as YYYY-MM-DD, or empty to take the date away"}
		}
		*d.to = &v
	}
	return nil
}
